// Adds the page of the GraphiQL version that the CDN example of the GraphiQL
// repository uses, and makes it the default one. Run it from the root of the
// repository, with Node 22 or later:
//
//   node .github/scripts/graphiql/update.mjs
//
// The example lists versions that work together. The page is the current default
// one with those versions and new hashes, so a change that the new version needs
// in the page itself is up to who reviews it, and to page.test.mjs. It prints the
// new version, or nothing when there is none.
import { existsSync, readFileSync, writeFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

import { fetchBytes, fetchText, importMap, integrityOf, packagesOf, replaceVersions, withImportMap } from './modules.mjs';

const example = 'https://raw.githubusercontent.com/graphql/graphiql/main/examples/graphiql-cdn/index.html';
const source = 'graphiql.go';
const defaultPattern = /(const defaultGraphiQLVersion = ")([^"]+)(")/;
const exactVersion = /^\d+\.\d+\.\d+$/;

// newer reports whether version a comes after b.
export function newer(a, b) {
  const [left, right] = [a, b].map(version => version.split('.').map(Number));
  const i = left.findIndex((part, index) => part !== right[index]);
  return i >= 0 && left[i] > right[i];
}

// versionsOfExample returns the version of each package that the import map of
// the example names.
export function versionsOfExample(html) {
  const versions = {};
  for (const url of Object.values(importMap(html).imports)) {
    for (const [name, version] of packagesOf(url)) {
      if (!exactVersion.test(version) || versions[name] && versions[name] !== version) {
        throw new Error(`the example has ${name}@${version}, and ${versions[name] ?? 'no other version'}`);
      }
      versions[name] = version;
    }
  }
  if (!versions.graphiql || !versions['@graphiql/react'] || !versions['react-dom']) {
    throw new Error('the example does not name graphiql, @graphiql/react and react-dom');
  }
  return versions;
}

// resolve returns the version that the CDN serves for a range of a package, from
// the comment that each of its modules starts with.
export async function resolve(name, range, get = fetchText) {
  const text = await get(`https://esm.sh/${name}@${encodeURIComponent(range)}?target=es2022`);
  const found = packagesOf(text.match(/^\/\* esm\.sh - (\S+)/)?.[1] ?? '').find(([found_]) => found_ === name);
  if (!found || !exactVersion.test(found[1])) {
    throw new Error(`cannot tell the version of ${name}@${range}`);
  }
  return found[1];
}

// versionsOfWorkers returns the versions of what the example leaves to ranges: the
// scheduler of React, and the workers of the editor with what they load.
export async function versionsOfWorkers(versions, get = fetchText) {
  const dependency = async (name, version, kind, of) => {
    const range = JSON.parse(await get(`https://registry.npmjs.org/${name}/${version}`))[kind]?.[of];
    if (!range) {
      throw new Error(`${name}@${version} has no ${of} in its ${kind}`);
    }
    return resolve(of, range, get);
  };
  const setup = await get(`https://esm.sh/@graphiql/react@${versions['@graphiql/react']}/es2022/setup-workers/esm.sh.mjs`);
  const workers = Object.fromEntries([...setup.matchAll(/https:\/\/esm\.sh\/[^"']+/g)].flatMap(([url]) => packagesOf(url)));
  if (!workers['monaco-editor'] || !workers['monaco-graphql']) {
    throw new Error('the workers of @graphiql/react do not name monaco-editor and monaco-graphql');
  }
  const [scheduler, editor, graphql] = await Promise.all([
    dependency('react-dom', versions['react-dom'], 'dependencies', 'scheduler'),
    resolve('monaco-editor', workers['monaco-editor'], get),
    resolve('monaco-graphql', workers['monaco-graphql'], get),
  ]);
  return {
    scheduler,
    'monaco-editor': editor,
    'monaco-graphql': graphql,
    prettier: await dependency('monaco-graphql', graphql, 'peerDependencies', 'prettier'),
  };
}

// updatePage returns page with other versions, and the hashes of its modules.
export async function updatePage(page, versions, get = fetchBytes) {
  const map = importMap(page);
  const imports = Object.fromEntries(Object.entries(map.imports).map(
    ([name, url]) => [name, url.startsWith('https:') ? replaceVersions(url, versions) : url]));
  const urls = Object.values(imports).filter(url => url.startsWith('https:'));
  const integrity = Object.fromEntries(await Promise.all(urls.map(async url => [url, integrityOf(await get(url))])));
  const updated = withImportMap(page, { imports, integrity });

  const stylesheet = /(href=")(https:\/\/esm\.sh\/graphiql@[^"]+\.css)("\s+integrity=")([^"]+)/;
  const [, , old] = updated.match(stylesheet) ?? [];
  if (!old) {
    throw new Error('the page has no stylesheet of graphiql');
  }
  const style = replaceVersions(old, versions);
  const hash = integrityOf(await get(style));
  return updated.replace(stylesheet, (_, href, __, separator) => href + style + separator + hash);
}

async function main() {
  const versions = versionsOfExample(await fetchText(example));
  const go = readFileSync(source, 'utf8');
  const current = go.match(defaultPattern)?.[2];
  if (!current) {
    throw new Error(`${source} has no default version`);
  }
  const path = `graphiql/${versions.graphiql}.html`;
  if (!newer(versions.graphiql, current) || existsSync(path)) {
    console.error(`the example has ${versions.graphiql}, and the default is ${current}`);
    return;
  }
  const page = await updatePage(
    readFileSync(`graphiql/${current}.html`, 'utf8'), { ...versions, ...await versionsOfWorkers(versions) });
  writeFileSync(path, page);
  writeFileSync(source, go.replace(defaultPattern, `$1${versions.graphiql}$3`));
  console.log(versions.graphiql);
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  await main();
}
