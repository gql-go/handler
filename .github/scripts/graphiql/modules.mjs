// What the scripts of this directory know about the modules of a page.
import { createHash } from 'node:crypto';

const mapPattern = /(<script type="importmap">\s*)([\s\S]*?)(\s*<\/script>)/;

// fetchBytes returns the body of url, which must be there. It tries again, since
// a CDN may fail for a moment.
export async function fetchBytes(url, attempts = 3) {
  for (let i = 1; ; i++) {
    try {
      const response = await fetch(url, { signal: AbortSignal.timeout(30_000) });
      if (!response.ok) {
        throw new Error(`status ${response.status}`);
      }
      return Buffer.from(await response.arrayBuffer());
    } catch (error) {
      if (i === attempts) {
        throw new Error(`${url}: ${error.message}`);
      }
    }
  }
}

export const fetchText = async url => new TextDecoder().decode(await fetchBytes(url));

// integrityOf returns the hash of a body, of its bytes as the browser checks it.
export const integrityOf = body => `sha384-${createHash('sha384').update(body).digest('base64')}`;

// importMap returns the import map of a page.
export function importMap(html) {
  const match = html.match(mapPattern);
  if (!match) {
    throw new Error('the page has no import map');
  }
  return JSON.parse(match[2]);
}

// withImportMap returns the page with another import map.
export function withImportMap(html, map) {
  const json = JSON.stringify(map, null, 2).replaceAll('\n', '\n    ');
  return html.replace(mapPattern, (_, start, __, end) => start + json + end);
}

// packagePattern matches a package and what follows its @ in a URL of the CDN.
const packagePattern = /(?<=^|[/,=])((?:@[\w.-]+\/)?[\w.-]+)@([^/?&,]+)/g;

// packagesOf returns the [name, version] pairs in a URL of the CDN.
export const packagesOf = url => [...decodeURIComponent(url).matchAll(packagePattern)].map(([, name, version]) => [name, version]);

// replaceVersions returns url with the versions of versions, by package. A
// package that is not there is an error, since its version would stay behind.
export const replaceVersions = (url, versions) => url.replace(packagePattern, (_, name) => {
  if (!versions[name]) {
    throw new Error(`no version for ${name} in ${url}`);
  }
  return `${name}@${versions[name]}`;
});

// neverLoaded are modules that a bundle imports only for a feature the page does
// not use: a WebSocket client that createTransport makes for no one.
const neverLoaded = new Set(['graphql-ws']);

// importPattern matches what a module imports: from a path or a URL of the CDN, or
// from a file next to it. Its bundles have code that writes other imports.
const importPattern = /(?:\bfrom|\bimport)\s*\(?\s*["']((?:https:\/\/esm\.sh)?\/[^"'\s]+|\.\.?\/[^"'\s]+\.m?js)["']/g;

// modulePattern matches the package that a URL of the CDN is of, and its version.
const modulePattern = /^https:\/\/esm\.sh\/((?:@[\w.-]+\/)?[\w.-]+)(?:@([^/?&]+))?/;

const exact = /^\d+\.\d+\.\d+(-[\w.]+)?$/;

// isPinned reports whether the package of url and those it names have an exact
// version. The modules under /node are of the CDN itself, which has no versions.
const isPinned = url => {
  const [, name, version] = decodeURIComponent(url).match(modulePattern) ?? [];
  return name === 'node' || exact.test(version) && packagesOf(url).every(([, other]) => exact.test(other));
};

// cdnURLs returns the URLs of the CDN in a page, wherever they are.
export const cdnURLs = html => [...new Set(html.match(/https:\/\/esm\.sh\/[^"'\s]+/g) ?? [])];

// unpinnedModules follows what the modules at urls load, and returns the URLs with
// a package whose version is not exact.
export async function unpinnedModules(urls) {
  const seen = new Set();
  const unpinned = [];
  let level = urls;
  while (level.length) {
    const fresh = [...new Set(level)].filter(url => !seen.has(url));
    fresh.forEach(url => seen.add(url));
    const found = await Promise.all(fresh.map(async url => {
      if (neverLoaded.has(decodeURIComponent(url).match(modulePattern)?.[1])) {
        return [];
      }
      if (!isPinned(url)) {
        unpinned.push(url);
      }
      const text = await fetchText(url);
      return [...text.matchAll(importPattern)].map(([, target]) => new URL(target, url).href);
    }));
    level = found.flat();
  }
  return unpinned;
}
