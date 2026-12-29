// Tests the GraphiQL page in Chrome, against a server that runs the handler. Run
// them from the root of the repository, with Node 22 or later:
//
//   node --test .github/scripts/graphiql/page.test.mjs
//
// The page loads its scripts from a CDN, so the tests need the network. Set
// GRAPHIQL_VERSION to test another page than the default one.
import assert from 'node:assert/strict';
import { execFileSync, spawn } from 'node:child_process';
import { mkdtempSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { createInterface } from 'node:readline';
import { after, before, test } from 'node:test';

import { launch, waitFor } from './browser.mjs';
import { cdnURLs, unpinnedModules } from './modules.mjs';

let browser;
let server;
let serverExit;
let base;
const bin = mkdtempSync(join(tmpdir(), 'graphiql-server-'));

before(async () => {
  // Built first: killing "go run" would leave the server running.
  const path = join(bin, 'server.exe');
  execFileSync('go', ['build', '-o', path, './.github/scripts/graphiql/server'], { stdio: 'inherit' });
  server = spawn(path, { stdio: ['ignore', 'pipe', 'inherit'] });
  serverExit = new Promise(resolve => server.once('exit', resolve));
  base = await Promise.race([
    new Promise(resolve => createInterface(server.stdout).once('line', resolve)),
    serverExit.then(code => { throw new Error(`the server exited with ${code}`); }),
  ]);
  browser = await launch();
});

after(async () => {
  try {
    await browser?.close();
  } finally {
    server?.kill();
    await serverExit;
  }
  rmSync(bin, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 });
});

const url = (path, params = {}) => {
  const search = new URLSearchParams(params).toString();
  return base + path + (search && `?${search}`);
};

// open loads the page at path, once its editors and the schema are there.
async function open(page, path, params) {
  await page.goto(url(path, params));
  await waitFor('GraphiQL to have the schema', () => page.evaluate(
    () => document.body.textContent.includes('Connected') &&
      Boolean(document.querySelector('.graphiql-query-editor .view-line'))), 60_000);
}

// openWith loads the page with query in its editor, as one that was typed there
// before, which the server does not run.
async function openWith(page, query, path = '/graphql', params = {}) {
  await page.goto(url('/blank'));
  await page.evaluate(value => localStorage.setItem('graphiql:query', value), query);
  await open(page, path, params);
}

const editor = (page, name) => page.evaluate(
  selector => [...document.querySelectorAll(`${selector} .view-line`)]
    .map(line => line.textContent.replaceAll('\u00a0', ' ')).join('\n'),
  name === 'query' ? '.graphiql-query-editor' : '.graphiql-response');

// run clicks Run, which is another button while an operation runs.
const run = page => waitFor('the Run button', () => page.evaluate(() => {
  const button = document.querySelector('button[aria-label="Run operation"]');
  button?.click();
  return Boolean(button);
}));

const responseWith = (page, text) => waitFor(`a response with ${text}`,
  async () => (await editor(page, 'response')).includes(text));

const locationOf = page => page.evaluate(() => {
  const { pathname, search, hash } = location;
  return { pathname, hash, params: Object.fromEntries(new URLSearchParams(search)) };
});

const requests = async () => (await (await fetch(`${base}/requests`)).json() ?? [])
  .filter(({ query }) => !query.includes('__schema'));

function pageTest(name, fn) {
  test(name, { timeout: 120_000 }, async () => {
    const page = await browser.newPage();
    await requests();
    try {
      await fn(page);
      assert.deepEqual(page.problems, [], 'errors in the page');
    } finally {
      await page.close();
    }
  });
}

pageTest('shows the result of the operation in the URL without running it again', async page => {
  await open(page, '/graphql', { query: 'query H($n: String!) { header(name: $n) }', variables: '{"n":"X-Test"}' });
  await responseWith(page, 'got:');
  assert.equal(await editor(page, 'query'), 'query H($n: String!) { header(name: $n) }');
  assert.deepEqual(await requests(), []);
});

pageTest('sends the headers of the editor and keeps them out of the URL', async page => {
  await open(page, '/graphql', { query: '{ header(name: "X-Test") }' });
  const center = selector => page.evaluate(({ css, text }) => {
    const element = [...document.querySelectorAll(css)].find(
      e => e.offsetParent && (!text || e.textContent.trim() === text && !e.children.length));
    if (!element) {
      return null;
    }
    const { x, y, width, height } = element.getBoundingClientRect();
    return { x: x + width / 2, y: y + height / 2 };
  }, selector);
  await page.click(await waitFor('the tab of the headers', () => center({ css: '.graphiql-container *', text: 'Headers' })));
  // By its name, since the editor of the variables is in its place until the tab
  // changes.
  const headers = '.monaco-editor[data-uri$="-request-headers.json"]';
  // Again until it has the focus, since it may move as it is laid out.
  await waitFor('the editor of the headers to have the focus', async () => {
    const at = await center({ css: headers });
    if (at) {
      await page.click(at);
    }
    return page.evaluate(css => Boolean(document.querySelector(css)?.contains(document.activeElement)), headers);
  });
  await page.type('{"X-Test":"secret-1"}');
  await waitFor('the headers to be typed', () => page.evaluate(
    css => document.querySelector(css).textContent.includes('secret-1'), headers));
  await waitFor('the headers to be taken', async () => {
    await run(page);
    return (await editor(page, 'response')).includes('got:secret-1');
  });
  assert.doesNotMatch(JSON.stringify(await locationOf(page)), /secret/);
});

pageTest('runs the operation that the URL names', async page => {
  const query = 'query A { a: header(name: "X") }\nquery B { b: header(name: "X") }';
  await open(page, '/graphql', { query, operationName: 'B' });
  await responseWith(page, '"b"');
  // The page selects it once GraphiQL has parsed the document.
  await waitFor('operation B to be selected', () => page.evaluate(
    () => [...document.querySelectorAll('.graphiql-top-bar *')].some(e => !e.children.length && e.textContent.trim() === 'B')));
  await run(page);
  const ran = await waitFor('an operation to run', async () => {
    const made = await requests();
    return made.length > 0 && made;
  });
  assert.deepEqual(ran.map(({ operation }) => operation), ['B']);
  assert.equal((await locationOf(page)).params.operationName, 'B');
});

for (const [name, query, shared] of [
  ['a query', 'query Q { header(name: "X") }', true],
  ['a query with a field named mutation', 'query Q { mutation: header(name: "mutation") }', true],
  ['a mutation', 'mutation M { header(name: "X") }', false],
  ['a mutation being written', 'mutation M { header(name: "X")', false],
]) {
  pageTest(`${shared ? 'keeps' : 'does not keep'} ${name} in the URL`, async page => {
    await openWith(page, query, '/graphql', { tenant: 'a' });
    await page.evaluate(() => { location.hash = 'part'; });
    await run(page);
    await waitFor('a response', async () => (await editor(page, 'response')).trim() !== '');
    const { params, hash } = await locationOf(page);
    assert.deepEqual(params, shared ? { tenant: 'a', query, operationName: 'Q' } : { tenant: 'a' });
    assert.equal(hash, '#part');
  });
}

pageTest('drops the variables from the URL with the query', async page => {
  await open(page, '/graphql', { tenant: 'a', query: 'query H($n: String!) { header(name: $n) }', variables: '{"n":"X"}' });
  const at = await page.evaluate(() => {
    const { x, y } = document.querySelector('.graphiql-query-editor .view-line').getBoundingClientRect();
    return { x: x + 20, y: y + 5 };
  });
  await page.click(at);
  await page.press('a', 'KeyA', 65, process.platform === 'darwin' ? 4 : 2);
  await page.press('Delete', 'Delete', 46);
  await waitFor('the URL to change', async () => !('query' in (await locationOf(page)).params));
  assert.deepEqual((await locationOf(page)).params, { tenant: 'a' });
});

pageTest('opens one tab however often it is loaded', async page => {
  for (const params of [{ query: '{ header(name: "X") }' }, { query: 'query H($n: String!) { header(name: $n) }', variables: '{"n":"X"}' }]) {
    await page.goto(url('/blank'));
    await page.evaluate(() => localStorage.clear());
    for (let i = 0; i < 3; i++) {
      await open(page, '/graphql', params);
      const tabs = await waitFor('the tabs to be stored', () => page.evaluate(
        () => JSON.parse(localStorage.getItem('graphiql:tabState'))?.tabs.length));
      assert.equal(tabs, 1);
    }
  }
});

pageTest('sends operations to a separate endpoint', async page => {
  await openWith(page, '{ header(name: "X") }', '/ide');
  await run(page);
  await responseWith(page, 'got:');
  assert.deepEqual(await requests(), [{ path: '/graphql', query: '{ header(name: "X") }', operation: '' }]);
});

pageTest('sends operations to its own host from a path that starts with //', async page => {
  await openWith(page, '{ header(name: "X") }', '//other.example/graphql');
  await run(page);
  await responseWith(page, 'got:');
  assert.deepEqual(await requests(), [{ path: '//other.example/graphql', query: '{ header(name: "X") }', operation: '' }]);
});

pageTest('works under the content security policy of the guide', async page => {
  await openWith(page, '{header(name:"X")}', '/csp');
  await run(page);
  await responseWith(page, 'got:');
  await page.evaluate(() => document.querySelector('button[aria-label="Prettify editors"]').click());
  await waitFor('the query to be formatted', async () => (await editor(page, 'query')).split('\n').length > 1);
  // The image under an error is one that the policy has to allow.
  await page.goto(url('/blank'));
  await page.evaluate(() => localStorage.clear());
  await openWith(page, '{ unknown }', '/csp');
  await waitFor('the error to be underlined', () => page.evaluate(() => Boolean(document.querySelector('.squiggly-error'))));
});

test('loads no module by a range of versions', { timeout: 120_000 }, async () => {
  const html = await (await fetch(url('/graphql'), { headers: { accept: 'text/html' } })).text();
  const urls = cdnURLs(html);
  assert.ok(urls.length > 10, `the page names ${urls.length} modules`);
  assert.deepEqual(await unpinnedModules(urls), []);
});
