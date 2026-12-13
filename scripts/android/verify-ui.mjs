#!/usr/bin/env node
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';

const ADB = process.env.ADB;
const SERIAL = process.env.ANDROID_SERIAL;
const OUT = process.env.OUT;
const DEVICE_MEDIA = process.env.DEVICE_MEDIA;
const PACKAGE = process.env.PACKAGE || 'dev.csviewer.android';
const CDP_PORT = Number(process.env.CDP_PORT || 9223);
const PAGE_PREFIX = process.env.PAGE_PREFIX || 'http://127.0.0.1:';

if (!ADB || !SERIAL || !OUT || !DEVICE_MEDIA) {
  console.error('FAIL: ADB, ANDROID_SERIAL, OUT and DEVICE_MEDIA are required');
  process.exit(2);
}

const screenshotDir = path.join(OUT, 'screenshots');
fs.mkdirSync(screenshotDir, { recursive: true });

function adb(...args) {
  return execFileSync(ADB, ['-s', SERIAL, ...args], { encoding: 'utf8' }).trim();
}

function log(line) {
  console.log(line);
}

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

function capture(name) {
  const remote = `/sdcard/Download/csviewer-${name}`;
  adb('shell', 'screencap', '-p', remote);
  const host = path.join(screenshotDir, name);
  adb('pull', remote, host);
  adb('shell', 'rm', '-f', remote);
  const bytes = fs.statSync(host).size;
  if (bytes < 10_000) {
    throw new Error(`screenshot ${name} is unexpectedly small (${bytes} bytes)`);
  }
  log(`- screenshot: ${host} (${bytes} bytes)`);
  return host;
}

async function findDevtoolsSocket(pid) {
  const deadline = Date.now() + 20_000;
  while (Date.now() < deadline) {
    const table = adb('shell', 'cat', '/proc/net/unix');
    const names = [...new Set([...table.matchAll(/webview_devtools_remote(?:_\d+)?/g)].map((m) => m[0]))];
    const match = names.find((name) => pid && name.endsWith(`_${pid}`)) ?? names[names.length - 1];
    if (match) {
      return match;
    }
    await sleep(500);
  }
  throw new Error('WebView devtools socket not found; is the app in the foreground?');
}

async function waitForTarget() {
  const deadline = Date.now() + 30_000;
  let last = '';
  while (Date.now() < deadline) {
    try {
      const response = await fetch(`http://127.0.0.1:${CDP_PORT}/json/list`);
      const targets = await response.json();
      const page = targets.find(
        (target) => target.type === 'page' && String(target.url).startsWith(PAGE_PREFIX),
      );
      if (page?.webSocketDebuggerUrl) {
        return page;
      }
      last = JSON.stringify(targets.map((target) => `${target.type}:${target.url}`));
    } catch (error) {
      last = error instanceof Error ? error.message : String(error);
    }
    await sleep(500);
  }
  throw new Error(`WebView page target not found (${last})`);
}

async function connectCdp(url) {
  const socket = new WebSocket(url);
  await new Promise((resolve, reject) => {
    socket.addEventListener('open', resolve, { once: true });
    socket.addEventListener('error', () => reject(new Error('CDP websocket failed')), {
      once: true,
    });
  });

  let nextId = 0;
  const pending = new Map();
  socket.addEventListener('message', (event) => {
    const message = JSON.parse(event.data);
    if (!message.id || !pending.has(message.id)) {
      return;
    }
    const { resolve, reject } = pending.get(message.id);
    pending.delete(message.id);
    if (message.error) {
      reject(new Error(`${message.error.message} (${message.error.code})`));
    } else {
      resolve(message.result);
    }
  });

  const send = (method, params = {}) => {
    const id = ++nextId;
    return new Promise((resolve, reject) => {
      pending.set(id, { resolve, reject });
      socket.send(JSON.stringify({ id, method, params }));
    });
  };

  async function evaluate(expression) {
    const response = await send('Runtime.evaluate', {
      expression,
      returnByValue: true,
      awaitPromise: true,
      userGesture: true,
    });
    if (response.exceptionDetails) {
      const detail = response.exceptionDetails.exception?.description ?? response.exceptionDetails.text;
      throw new Error(`page evaluation failed: ${detail}`);
    }
    return response.result?.value;
  }

  return { evaluate, send, close: () => socket.close() };
}

const METRICS = `(() => {
  const root = document.documentElement;
  const scroller = document.querySelector('[data-testid="sheet-scroll-area"]');
  const sheet = document.querySelector('[data-testid="sheet-scroll"]');
  const image = sheet ? sheet.querySelector('img') : null;
  const input = document.querySelector('[data-testid="cols-input"]');
  const submit = document.querySelector('form button[type="submit"]');
  return {
    ready: document.readyState,
    tiles: document.querySelectorAll('[data-testid="tile"]').length,
    imageReady: Boolean(image && image.complete && image.naturalWidth > 0),
    cols: input ? Number(input.value) : 0,
    submitDisabled: submit ? submit.disabled : null,
    docOverflow: root.scrollWidth - root.clientWidth,
    sheetMinWidth: sheet ? getComputedStyle(sheet).minWidth : null,
    scrollerOverflow: scroller ? scroller.scrollWidth - scroller.clientWidth : null,
    scrollLeft: scroller ? Math.round(scroller.scrollLeft) : null,
  };
})()`;

async function waitFor(cdp, label, expression, predicate, timeoutMs = 90_000) {
  const deadline = Date.now() + timeoutMs;
  let last;
  while (Date.now() < deadline) {
    last = await cdp.evaluate(expression);
    if (predicate(last)) {
      return last;
    }
    await sleep(250);
  }
  throw new Error(`timeout waiting for ${label}: ${JSON.stringify(last)}`);
}

function setPathExpression(value) {
  return `(() => {
    const input = document.querySelector('#media-path');
    const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
    setter.call(input, ${JSON.stringify(value)});
    input.dispatchEvent(new Event('input', { bubbles: true }));
    return input.value;
  })()`;
}

const SET_COLS_12 = `(() => {
  const input = document.querySelector('[data-testid="cols-input"]');
  const setter = Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value').set;
  input.focus();
  setter.call(input, '12');
  input.dispatchEvent(new Event('input', { bubbles: true }));
  return input.value;
})()`;

const COMMIT_COLS = `(() => {
  const input = document.querySelector('[data-testid="cols-input"]');
  input.dispatchEvent(new KeyboardEvent('keyup', { bubbles: true, key: 'End' }));
  return input.value;
})()`;

async function main() {
  adb('shell', 'input', 'keyevent', 'KEYCODE_WAKEUP');
  adb('shell', 'wm', 'dismiss-keyguard');

  const pid = adb('shell', 'pidof', PACKAGE).split(/\s+/)[0];
  if (!pid) {
    throw new Error(`${PACKAGE} is not running`);
  }
  log(`- app pid: ${pid}`);

  const socket = await findDevtoolsSocket(pid);
  log(`- devtools socket: ${socket}`);
  adb('forward', `tcp:${CDP_PORT}`, `localabstract:${socket}`);

  let cdp;
  try {
    const target = await waitForTarget();
    log(`- WebView target: ${target.url}`);
    cdp = await connectCdp(target.webSocketDebuggerUrl);
    await cdp.send('Runtime.enable');

    await waitFor(
      cdp,
      'app shell',
      METRICS,
      (metrics) => metrics.ready === 'complete' && metrics.submitDisabled !== null,
    );

    await cdp.evaluate(setPathExpression(DEVICE_MEDIA));
    await waitFor(cdp, 'open button enabled', METRICS, (metrics) => metrics.submitDisabled === false);
    await cdp.evaluate(`document.querySelector('form button[type="submit"]').click()`);
    log(`- opened device media: ${DEVICE_MEDIA}`);

    const sixCols = await waitFor(
      cdp,
      '6-column sheet',
      METRICS,
      (metrics) => metrics.tiles >= 12 && metrics.imageReady && metrics.cols === 6,
    );
    if (sixCols.docOverflow > 1) {
      throw new Error(`default 6 columns overflow the page by ${sixCols.docOverflow}px`);
    }
    log(`- 6 columns: tiles=${sixCols.tiles} docOverflow=${sixCols.docOverflow}px`);
    capture('sheet-6cols.png');

    await cdp.evaluate(SET_COLS_12);
    await sleep(150);
    await cdp.evaluate(COMMIT_COLS);
    const twelveCols = await waitFor(
      cdp,
      '12-column sheet',
      METRICS,
      (metrics) =>
        metrics.sheetMinWidth === '672px' &&
        metrics.imageReady &&
        metrics.scrollerOverflow > 0,
    );
    if (twelveCols.docOverflow > 1) {
      throw new Error(`12 columns overflow the page by ${twelveCols.docOverflow}px`);
    }
    if (!(twelveCols.scrollerOverflow > 0)) {
      throw new Error('12 columns did not produce an internal horizontal scroller');
    }
    log(
      `- 12 columns: docOverflow=${twelveCols.docOverflow}px scrollerOverflow=${twelveCols.scrollerOverflow}px`,
    );
    capture('sheet-12cols.png');

    const scrolled = await waitFor(
      cdp,
      'sheet scrolled to the right edge',
      `(() => {
        const scroller = document.querySelector('[data-testid="sheet-scroll-area"]');
        scroller.scrollLeft = scroller.scrollWidth;
        return {
          scrollLeft: Math.round(scroller.scrollLeft),
          max: scroller.scrollWidth - scroller.clientWidth,
        };
      })()`,
      (value) => value.scrollLeft > 0 && value.scrollLeft >= value.max - 1,
      10_000,
    );
    log(`- scrolled: scrollLeft=${scrolled.scrollLeft}px of ${scrolled.max}px`);
    capture('sheet-12cols-scrolled.png');

    log('PASS: WebView UI regression completed');
  } finally {
    if (cdp) {
      cdp.close();
    }
    try {
      adb('forward', '--remove', `tcp:${CDP_PORT}`);
    } catch {
      // the forward may already be gone
    }
  }
}

main().catch((error) => {
  console.error(`FAIL: ${error instanceof Error ? error.message : String(error)}`);
  process.exit(1);
});
