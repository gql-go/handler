// Tests update.mjs without the network:
//
//   node --test .github/scripts/graphiql/update.test.mjs
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';

import { cdnURLs, fetchBytes, importMap, integrityOf, packagesOf, unpinnedModules } from './modules.mjs';
import { newer, resolve, updatePage, versionsOfExample, versionsOfWorkers } from './update.mjs';

const current = readFileSync('graphiql.go', 'utf8').match(/defaultGraphiQLVersion = "([^"]+)"/)[1];
const page = readFileSync(`graphiql/${current}.html`, 'utf8');

const exampleWith = imports => `<script type="importmap">\n${JSON.stringify({ imports })}\n</script>`;
const example = {
  react: 'https://esm.sh/react@20.0.0',
  'react/': 'https://esm.sh/react@20.0.0/',
  'react-dom': 'https://esm.sh/react-dom@20.0.1',
  graphiql: 'https://esm.sh/graphiql@9.1.0?standalone&external=react,react-dom,@graphiql/react,graphql',
  'graphiql/setup-workers/esm.sh': 'https://esm.sh/graphiql@9.1.0/setup-workers/esm.sh?deps=@graphiql/react@8.2.0',
  '@graphiql/react': 'https://esm.sh/@graphiql/react@8.2.0?standalone&external=react,@graphiql/toolkit',
  '@graphiql/toolkit': 'https://esm.sh/@graphiql/toolkit@7.0.0?standalone&external=graphql',
  graphql: 'https://esm.sh/graphql@18.0.0',
  '@emotion/is-prop-valid': 'data:text/javascript,',
};
const versions = {
  react: '20.0.0', 'react-dom': '20.0.1', graphiql: '9.1.0', '@graphiql/react': '8.2.0', '@graphiql/toolkit': '7.0.0', graphql: '18.0.0',
};

test('tells the packages in a URL', () => {
  assert.deepEqual(packagesOf('https://esm.sh/@graphiql/react@1.2.0?deps=graphql@17.1.0,monaco-editor@0.57.0&external=react'),
    [['@graphiql/react', '1.2.0'], ['graphql', '17.1.0'], ['monaco-editor', '0.57.0']]);
  assert.deepEqual(packagesOf('https://esm.sh/prettier@%5E2.8.0%20||%20%5E3.0.0/standalone'), [['prettier', '^2.8.0 || ^3.0.0']]);
});

test('compares versions by number', () => {
  assert.equal(newer('6.10.0', '6.9.1'), true);
  assert.equal(newer('6.9.1', '6.10.0'), false);
  assert.equal(newer('6.1.1', '6.1.1'), false);
  assert.equal(newer('6.9.9', '7.0.0'), false);
});

test('reads the versions of the example', () => {
  assert.deepEqual(versionsOfExample(exampleWith(example)), versions);
  assert.throws(() => versionsOfExample(exampleWith({ ...example, react: 'https://esm.sh/react@^20' })), /react@\^20/);
  assert.throws(() => versionsOfExample(exampleWith({ ...example, react: 'https://esm.sh/react@19.0.0' })), /react@20\.0\.0/);
  assert.throws(() => versionsOfExample(exampleWith({ react: example.react })), /does not name graphiql/);
  assert.throws(() => versionsOfExample('<html></html>'), /no import map/);
});

test('resolves what the example leaves to ranges', async () => {
  const responses = {
    'https://registry.npmjs.org/react-dom/20.0.1': '{"dependencies":{"scheduler":"^0.30.0"}}',
    'https://registry.npmjs.org/monaco-graphql/3.1.0': '{"peerDependencies":{"prettier":"^2.8.0 || ^3.0.0"}}',
    'https://esm.sh/@graphiql/react@8.2.0/es2022/setup-workers/esm.sh.mjs':
      'import o from"https://esm.sh/monaco-editor@0.60.0/a.js?worker";import e from"https://esm.sh/monaco-graphql@3/b.js?worker&deps=monaco-editor@0.60.0";',
    'https://esm.sh/scheduler@%5E0.30.0?target=es2022': '/* esm.sh - scheduler@0.30.2 */\n',
    'https://esm.sh/monaco-editor@0.60.0?target=es2022': '/* esm.sh - monaco-editor@0.60.0 */\n',
    'https://esm.sh/monaco-graphql@3?target=es2022': '/* esm.sh - monaco-graphql@3.1.0 */\n',
    'https://esm.sh/prettier@%5E2.8.0%20%7C%7C%20%5E3.0.0?target=es2022': '/* esm.sh - prettier@3.11.0 */\n',
  };
  const get = async url => responses[url] ?? assert.fail(`unexpected ${url}`);
  assert.deepEqual(await versionsOfWorkers(versions, get),
    { scheduler: '0.30.2', 'monaco-editor': '0.60.0', 'monaco-graphql': '3.1.0', prettier: '3.11.0' });
  await assert.rejects(resolve('scheduler', '1', async () => 'export default 1;'), /cannot tell the version/);
});

test('updates the versions and the hashes of the page, and nothing else', async () => {
  const all = { ...versions, scheduler: '0.30.2', 'monaco-editor': '0.60.0', 'monaco-graphql': '3.1.0', prettier: '3.11.0' };
  const updated = await updatePage(page, all, async url => `module ${url}`);
  const { imports, integrity } = importMap(updated);
  const urls = Object.values(imports).filter(url => url.startsWith('https:'));
  assert.deepEqual(Object.keys(imports), Object.keys(importMap(page).imports));
  assert.deepEqual(integrity, Object.fromEntries(urls.map(url => [url, integrityOf(`module ${url}`)])));
  for (const [name, version] of urls.flatMap(packagesOf)) {
    assert.equal(version, all[name], name);
  }
  const style = 'https://esm.sh/graphiql@9.1.0/dist/style.css';
  assert.ok(updated.includes(`href="${style}"\n    integrity="${integrityOf(`module ${style}`)}"`));

  const lines = html => html.split('\n').filter(line => !line.includes('https://esm.sh/') && !line.includes('integrity="sha384-'));
  assert.deepEqual(lines(updated), lines(page));
  await assert.rejects(updatePage(page, versions, async () => ''), /no version for/);
});

test('hashes the bytes of a body, with its byte order mark', async () => {
  const { fetch } = globalThis;
  const body = Buffer.from('\ufeffbody{}');
  globalThis.fetch = async () => new Response(body);
  try {
    assert.equal(integrityOf(await fetchBytes('https://esm.sh/a.css')), integrityOf(body));
  } finally {
    globalThis.fetch = fetch;
  }
});

test('finds the modules loaded by a range', async () => {
  const modules = {
    '/a@1.0.0': 'import "/b@^2.0.0";export * from "/c@3.0.0/c.mjs";',
    '/b@^2.0.0': '',
    '/c@3.0.0/c.mjs': 'const later=()=>import("/graphql-ws@>=4");import"./d.mjs";',
    '/c@3.0.0/d.mjs': 'import{e}from"/e@5/e.mjs";import"../c@3.0.0/h.js";',
    '/c@3.0.0/h.js': 'import"/i@1";',
    '/i@1': '',
    '/e@5/e.mjs': 'import"/f";import"/g@1.0.0?deps=graphql-ws@5";import"/node/process.mjs";',
    '/f': '',
    '/g@1.0.0': '',
    '/node/process.mjs': '',
  };
  const { fetch } = globalThis;
  globalThis.fetch = async url => new Response(modules[decodeURIComponent(new URL(url).pathname)]);
  try {
    const unpinned = await unpinnedModules(cdnURLs('<script type="module">import "https://esm.sh/a@1.0.0";</script>'));
    assert.deepEqual(unpinned.sort(),
      ['https://esm.sh/b@^2.0.0', 'https://esm.sh/e@5/e.mjs', 'https://esm.sh/f', 'https://esm.sh/g@1.0.0?deps=graphql-ws@5', 'https://esm.sh/i@1']);
  } finally {
    globalThis.fetch = fetch;
  }
});
