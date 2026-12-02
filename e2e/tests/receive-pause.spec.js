const fs = require('fs');
const path = require('path');
const { test, expect } = require('@playwright/test');

const png = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
  'base64'
);
const photo = { name: 'photo.png', mimeType: 'image/png', buffer: png };
const folders = [];

// The real page and its real receive.js run in Chromium. Only the upload
// transport is driven by this harness: every state read is a real request to
// the running HandDrop handler, including its ETag and pause payload.
const fakeUploader = () => {
  class XHR extends EventTarget {
    constructor() {
      super();
      this.upload = new EventTarget();
      this.status = 0;
      this.responseText = '';
      window.__xhr = this;
    }

    open(method, url) {
      this.method = method;
      this.url = url;
    }

    setRequestHeader() {}

    send() {
      this.sent = true;
      this.upload.dispatchEvent(new Event('loadstart'));
    }

    emit(type, props = {}) {
      const event = new Event(type);
      for (const [key, value] of Object.entries(props)) {
        Object.defineProperty(event, key, { value });
      }
      this.dispatchEvent(event);
    }
  }
  window.XMLHttpRequest = XHR;
};

const receiveCode = async (request) => {
  const tmp = path.join(__dirname, '..', '.tmp');
  fs.mkdirSync(tmp, { recursive: true });
  const folder = fs.mkdtempSync(path.join(tmp, 'receive-pause-'));
  folders.push(folder);
  const created = await request.post('/api/receive', { data: { folder } });
  expect(created.ok()).toBeTruthy();
  return (await created.json()).id;
};

const setPaused = async (request, paused) => {
  const response = await request.post('/api/settings', { data: { paused } });
  expect(response.ok()).toBeTruthy();
};

const publish = async (request, seq, { percent, drains, episode, line, draining = true }) => {
  const response = await request.post('/api/pause-report', {
    data: { paused: true, draining, percent, drains, episode, line, seq },
  });
  expect(response.ok()).toBeTruthy();
};

const openPage = async (page, id) => {
  await page.addInitScript(fakeUploader);
  await page.goto(`/r/${id}`);
  await expect(page.locator('#pick')).toBeVisible();
};

const chooseAndSend = async (page) => {
  await page.setInputFiles('#picker', photo);
  await expect(page.locator('#confirm')).toBeVisible();
  await page.locator('#send').click();
  await expect(page.locator('#sending')).toBeVisible();
};

const emitProgress = async (page, loaded, total) => {
  await page.evaluate(({ loaded, total }) => {
    const event = new Event('progress');
    Object.defineProperty(event, 'lengthComputable', { value: true });
    Object.defineProperty(event, 'loaded', { value: loaded });
    Object.defineProperty(event, 'total', { value: total });
    window.__xhr.upload.dispatchEvent(event);
  }, { loaded, total });
};

const pauseText = (page) => page.locator('#pauseLine').textContent();

test.afterEach(async ({ request }) => {
  await setPaused(request, false);
  for (const folder of folders.splice(0)) {
    fs.rmSync(folder, { recursive: true, force: true });
  }
});

test('the phone paints the desktop pause line at upload start and every advance', async ({ page, request }) => {
  const id = await receiveCode(request);
  await setPaused(request, true);
  // The e2e server can be reused between local runs; sequence values must be
  // newer than any report left by the previous run.
  let seq = Date.now();
  await publish(request, seq++, {
    percent: 10, drains: 2, episode: 2, line: 'Paused · finishing 2 hand-offs · 10%',
  });

  await openPage(page, id);
  // The page loaded the old 10% line. Change the published state before Send;
  // only the loadstart read can bring the new line in, because the fake
  // uploader emits no progress event before that assertion.
  await publish(request, seq++, {
    percent: 28, drains: 2, episode: 2, line: 'Paused · finishing 2 hand-offs · 28%',
  });
  const statuses = [];
  page.on('response', (response) => {
    if (response.url().endsWith(`/r/${id}/state`)) statuses.push(response.status());
  });
  await chooseAndSend(page);

  // loadstart, not progress, is the first state read. The fake uploader emits
  // loadstart from send(), so this is before any progress event.
  await expect.poll(() => pauseText(page)).toBe('Paused · finishing 2 hand-offs · 28%');

  // An unchanged publish must be a 304 and keep exactly the same text.
  await publish(request, seq++, {
    percent: 28, drains: 2, episode: 2, line: 'Paused · finishing 2 hand-offs · 28%',
  });
  await page.waitForTimeout(650);
  await emitProgress(page, 20, 100);
  await expect.poll(() => pauseText(page)).toBe('Paused · finishing 2 hand-offs · 28%');
  await expect.poll(() => statuses.includes(304)).toBe(true);

  await publish(request, seq++, {
    percent: 43, drains: 2, episode: 2, line: 'Paused · finishing 2 hand-offs · 43%',
  });
  await page.waitForTimeout(650);
  await emitProgress(page, 35, 100);
  await expect.poll(() => pauseText(page)).toBe('Paused · finishing 2 hand-offs · 43%');

  // Send finishes first; its completed work stays in the denominator. The
  // remaining receive drain advances the aggregate, so the text must rise.
  await publish(request, seq++, {
    percent: 50, drains: 1, episode: 2, line: 'Paused · finishing 1 hand-off · 50%',
  });
  await page.waitForTimeout(650);
  await emitProgress(page, 50, 100);
  await expect.poll(() => pauseText(page)).toBe('Paused · finishing 1 hand-off · 50%');

  await publish(request, seq++, {
    percent: 63, drains: 1, episode: 2, line: 'Paused · finishing 1 hand-off · 63%',
  });
  await page.waitForTimeout(650);
  await emitProgress(page, 75, 100);
  await expect.poll(() => pauseText(page)).toBe('Paused · finishing 1 hand-off · 63%');

  await publish(request, seq++, {
    percent: 0, drains: 0, episode: 0, line: 'Paused · new transfers refused', draining: false,
  });
  await page.waitForTimeout(650);
  await emitProgress(page, 100, 100);
  await expect.poll(() => pauseText(page)).toBe('Paused · new transfers refused');
  const pure = await pauseText(page);
  expect(pure).not.toContain('%');
  expect(pure).not.toContain('Finishing');

  await setPaused(request, false);
  await page.waitForTimeout(650);
  await emitProgress(page, 100, 100);
  await expect.poll(() => page.locator('#pauseLine').isHidden()).toBe(true);
  expect(await pauseText(page)).toBe('');

  await page.evaluate(() => {
    window.__xhr.status = 200;
    window.__xhr.responseText = '{"count":1}';
    window.__xhr.emit('load');
  });
  await expect(page.locator('#done')).toBeVisible();
});

test('a canceled upload removes the pause line', async ({ page, request }) => {
  const id = await receiveCode(request);
  await setPaused(request, true);
  await publish(request, Date.now(), {
    percent: 40, drains: 1, episode: 1, line: 'Paused · finishing hand-off · 40%',
  });

  await openPage(page, id);
  await chooseAndSend(page);
  await expect.poll(() => pauseText(page)).toBe('Paused · finishing hand-off · 40%');

  await page.evaluate(() => window.__xhr.emit('abort'));
  await expect(page.locator('#confirm')).toBeVisible();
  await expect.poll(() => page.locator('#pauseLine').isHidden()).toBe(true);
  expect(await pauseText(page)).toBe('');
});

test('an out-of-order older state response cannot bring back an older percentage', async ({ page, request }) => {
  const id = await receiveCode(request);
  await setPaused(request, true);
  await publish(request, Date.now(), {
    percent: 28, drains: 2, episode: 2, line: 'Paused · finishing 2 hand-offs · 28%',
  });

  await openPage(page, id);
  let delayFirst = true;
  await page.route(`**/r/${id}/state`, async (route) => {
    const response = await route.fetch();
    if (delayFirst) {
      delayFirst = false;
      await new Promise((resolve) => setTimeout(resolve, 1200));
    }
    await route.fulfill({ response });
  });

  await chooseAndSend(page);
  await page.waitForTimeout(700);
  await publish(request, Date.now() + 1, {
    percent: 43, drains: 2, episode: 2, line: 'Paused · finishing 2 hand-offs · 43%',
  });
  await page.waitForTimeout(100);
  await emitProgress(page, 35, 100);
  await expect.poll(() => pauseText(page)).toBe('Paused · finishing 2 hand-offs · 43%');

  // The old 28% response lands now. Its request started first, so it must be
  // discarded rather than overwriting the 43% response.
  await page.waitForTimeout(1500);
  expect(await pauseText(page)).toBe('Paused · finishing 2 hand-offs · 43%');
  await page.unroute(`**/r/${id}/state`);
});

test('without a pause, the phone reads state once at loadstart and then sleeps', async ({ page, request }) => {
  const id = await receiveCode(request);
  await setPaused(request, false);
  await openPage(page, id);

  let reads = 0;
  page.on('request', (request) => {
    if (request.url().endsWith(`/r/${id}/state`)) reads++;
  });
  reads = 0;

  await chooseAndSend(page);
  await page.waitForTimeout(1000);
  expect(reads).toBe(1);
  await expect.poll(() => page.locator('#pauseLine').isHidden()).toBe(true);
});
