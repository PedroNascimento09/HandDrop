const { test, expect } = require('@playwright/test');
const path = require('path');
const fs = require('fs');

const baseURL = 'http://127.0.0.1:8799';
const received = path.join(__dirname, '..', '.tmp', 'received');

// The PC language is server state shared by every spec. Reset it after each
// test so a Spanish hand-off cannot make the next spec expect Spanish.
test.afterEach(async ({ request }) => {
  await request.post('/api/language', { data: { language: 'en' } });
});

test('the pages switch language in place, with no reload', async ({ page, context, request }) => {
  await context.addCookies([
    { name: 'hd_lang', value: 'pt', url: baseURL },
    { name: 'handdrop.lang', value: 'pt', url: baseURL },
  ]);
  const created = await request.post('/api/receive', { data: { folder: received } });
  expect(created.ok()).toBeTruthy();
  const { id } = await created.json();

  await page.goto(`/r/${id}`);
  await expect(page.locator('#pick h1')).toHaveText('Enviar ficheiros');
  await expect(page.locator('.brand .name')).toHaveText('HandDrop');
  await expect(page.locator('#choose')).toHaveText('Escolher ficheiros');
  await expect(page.locator('#limits')).toContainText('Até 32 GB por envio');

  await page.setInputFiles('#picker', {
    name: 'nota.txt',
    mimeType: 'text/plain',
    buffer: Buffer.from('olá'),
  });
  await expect(page.locator('#confirm h1')).toHaveText('1 documento');
  await expect(page.locator('#autoNote')).toContainText('A enviar em 4');

  // A marker that survives only if the page did not reload.
  await page.evaluate(() => { window.__handdropStay = 1; });
  await page.selectOption('.langSelect', 'en');
  await expect(page.locator('#pick h1')).toHaveText('Send files');
  await expect(page.locator('#choose')).toHaveText('Choose files');
  expect(await page.evaluate(() => window.__handdropStay)).toBe(1);

  await page.selectOption('.langSelect', 'de');
  await expect(page.locator('#pick h1')).toHaveText('Dateien senden');
  expect(await page.evaluate(() => window.__handdropStay)).toBe(1);

  await page.selectOption('.langSelect', 'pt');
  await expect(page.locator('#pick h1')).toHaveText('Enviar ficheiros');
  await expect(page.locator('#choose')).toHaveText('Escolher ficheiros');
});

test('the language chosen on the PC is the one a scanned phone opens in', async ({ page, browser, request }) => {
  const reset = await request.post('/api/language', { data: { language: 'en' } });
  expect(reset.ok()).toBeTruthy();

  await page.goto('/history');
  await expect(page.locator('h1')).toHaveText('Received files');
  await page.evaluate(() => { window.__handdropStay = 1; });
  const stored = page.waitForResponse((response) => response.url().includes('/api/language'));
  await page.selectOption('.langSelect', 'es');
  await expect(page.locator('h1')).toHaveText('Archivos recibidos');
  await expect(page.locator('.brand .name')).toHaveText('HandDrop');
  expect((await stored).ok()).toBeTruthy();
  expect(await page.evaluate(() => window.__handdropStay)).toBe(1);

  // A phone that never visited HandDrop has no language cookie of its own.
  const phoneContext = await browser.newContext();
  const phone = await phoneContext.newPage();
  const created = await request.post('/api/receive', { data: { folder: received } });
  const { id } = await created.json();
  await phone.goto(`/r/${id}`);
  await expect(phone.locator('html')).toHaveAttribute('lang', 'es');
  await expect(phone.locator('#pick h1')).toHaveText('Enviar archivos');
  await phoneContext.close();
});

test('a folder upload keeps its tree and reaches the on-disk history', async ({ request }) => {
  const stamp = Date.now();
  const folder = path.join(received, `e2e-${stamp}`);
  const created = await request.post('/api/receive', { data: { folder } });
  expect(created.ok()).toBeTruthy();
  const { id } = await created.json();

  const form = new FormData();
  form.set('path', `Pasta ${stamp}/sub/nota.txt`);
  form.set('file', new Blob(['conteudo'], { type: 'text/plain' }), 'nota.txt');
  const sent = await fetch(`${baseURL}/r/${id}/send`, { method: 'POST', body: form });
  expect(sent.ok).toBeTruthy();

  const saved = await request.post(`/api/receive/${id}/save`);
  expect(saved.ok()).toBeTruthy();

  const onDisk = path.join(folder, `Pasta ${stamp}`, 'sub', 'nota.txt');
  expect(fs.readFileSync(onDisk, 'utf8')).toBe('conteudo');

  const history = await (await request.get('/api/history')).json();
  const entry = history.entries.find((item) => item.path === onDisk);
  expect(entry).toBeTruthy();
  expect(entry.rel).toBe(`Pasta ${stamp}/sub/nota.txt`);
  expect(entry.exists).toBe(true);
});

test('Arabic fits a phone screen and switching back restores LTR', async ({ browser, request }) => {
  const context = await browser.newContext({ viewport: { width: 390, height: 844 } });
  await context.addCookies([{ name: 'hd_lang', value: 'ar', url: baseURL }]);
  const page = await context.newPage();
  const created = await request.post('/api/receive', { data: { folder: received } });
  const { id } = await created.json();
  await page.goto(`/r/${id}`);
  await expect(page.locator('html')).toHaveAttribute('dir', 'rtl');
  await expect(page.locator('#pick h1')).toHaveText('إرسال الملفات');
  await expect(page.locator('.brand .name')).toHaveText('HandDrop');
  await expect(page.locator('.langSelect')).toBeVisible();
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth);
  expect(overflow).toBeLessThanOrEqual(1);
  await page.selectOption('.langSelect', 'en');
  await expect(page.locator('html')).toHaveAttribute('dir', 'ltr');
  await expect(page.locator('#pick h1')).toHaveText('Send files');
  await context.close();
});
