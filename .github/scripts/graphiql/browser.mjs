// A small client of the Chrome DevTools Protocol, so that the tests of the page
// need nothing but Node and Chrome.
import { spawn } from 'node:child_process';
import { existsSync } from 'node:fs';
import { mkdtemp, readFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { setTimeout as sleep } from 'node:timers/promises';

const candidates = [
  process.env.CHROME,
  '/usr/bin/google-chrome',
  '/usr/bin/chromium',
  '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
  'C:/Program Files/Google/Chrome/Application/chrome.exe',
];

// waitFor calls check until it returns something other than false, null or
// undefined, and returns that.
export async function waitFor(what, check, timeout = 30_000) {
  const end = Date.now() + timeout;
  for (;;) {
    const value = await check();
    if (value !== false && value != null) {
      return value;
    }
    if (Date.now() > end) {
      throw new Error(`timed out waiting for ${what}`);
    }
    await sleep(50);
  }
}

export async function launch() {
  const path = candidates.find(candidate => candidate && existsSync(candidate));
  if (!path) {
    throw new Error('Chrome was not found; set CHROME to its path');
  }
  const profile = await mkdtemp(join(tmpdir(), 'graphiql-page-'));
  const process_ = spawn(path, [
    '--headless=new', '--remote-debugging-port=0', `--user-data-dir=${profile}`,
    '--no-first-run', '--window-size=1400,900', 'about:blank',
  ], { stdio: 'ignore' });
  const exited = new Promise(resolve => process_.once('exit', resolve));
  const [port, address] = await waitFor('Chrome to start', async () => {
    const lines = await readFile(join(profile, 'DevToolsActivePort'), 'utf8').catch(() => '');
    return lines.includes('/') && lines.trim().split('\n');
  });

  const socket = new WebSocket(`ws://127.0.0.1:${port}${address}`);
  await new Promise((resolve, reject) => {
    socket.onopen = resolve;
    socket.onerror = () => reject(new Error('cannot connect to Chrome'));
  });
  let last = 0;
  const pending = new Map();
  const pages = new Map();
  socket.onmessage = ({ data }) => {
    const message = JSON.parse(data);
    if (message.id) {
      const { resolve, reject } = pending.get(message.id);
      pending.delete(message.id);
      message.error ? reject(new Error(message.error.message)) : resolve(message.result);
    } else {
      pages.get(message.sessionId)?.onEvent(message);
    }
  };
  const send = (method, params = {}, sessionId) => new Promise((resolve, reject) => {
    pending.set(++last, { resolve, reject });
    socket.send(JSON.stringify({ id: last, method, params, sessionId }));
  });

  return {
    // newPage opens a page with a storage of its own.
    async newPage() {
      const { browserContextId } = await send('Target.createBrowserContext');
      const { targetId } = await send('Target.createTarget', { url: 'about:blank', browserContextId });
      const { sessionId } = await send('Target.attachToTarget', { targetId, flatten: true });
      const page = new Page((method, params) => send(method, params, sessionId));
      pages.set(sessionId, page);
      page.close = () => send('Target.disposeBrowserContext', { browserContextId });
      for (const domain of ['Page', 'Runtime', 'Log']) {
        await page.send(`${domain}.enable`);
      }
      return page;
    },
    async close() {
      await send('Browser.close').catch(() => {});
      await exited;
      await rm(profile, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 });
    },
  };
}

class Page {
  // problems are the errors that the page logged or threw.
  problems = [];

  constructor(send) {
    this.send = send;
  }

  onEvent({ method, params }) {
    if (method === 'Runtime.exceptionThrown') {
      const { exception, text } = params.exceptionDetails;
      this.problems.push(exception?.description ?? text);
    } else if (method === 'Runtime.consoleAPICalled' && params.type === 'error') {
      this.problems.push(params.args.map(arg => arg.value ?? arg.description).join(' '));
    } else if (method === 'Log.entryAdded' && params.entry.level === 'error') {
      this.problems.push(`${params.entry.text} ${params.entry.url ?? ''}`);
    }
  }

  // evaluate runs fn, which must not use variables of its scope, in the page.
  async evaluate(fn, ...args) {
    const { result, exceptionDetails } = await this.send('Runtime.evaluate', {
      expression: `(${fn})(...${JSON.stringify(args)})`,
      awaitPromise: true,
      returnByValue: true,
    });
    if (exceptionDetails) {
      throw new Error(exceptionDetails.exception?.description ?? exceptionDetails.text);
    }
    return result.value;
  }

  async goto(url) {
    const { errorText } = await this.send('Page.navigate', { url });
    if (errorText) {
      throw new Error(`${url}: ${errorText}`);
    }
    await waitFor(`${url} to load`, () => this.evaluate(
      want => location.href.startsWith(want) && document.readyState === 'complete', url).catch(() => false));
  }

  async click({ x, y }) {
    for (const type of ['mousePressed', 'mouseReleased']) {
      await this.send('Input.dispatchMouseEvent', { type, x, y, button: 'left', clickCount: 1 });
    }
  }

  async type(text) {
    await this.send('Input.insertText', { text });
  }

  async press(key, code, windowsVirtualKeyCode, modifiers = 0) {
    for (const type of ['keyDown', 'keyUp']) {
      await this.send('Input.dispatchKeyEvent', { type, key, code, windowsVirtualKeyCode, modifiers });
    }
  }
}
