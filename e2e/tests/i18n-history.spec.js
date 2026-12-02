const { test, expect } = require('@playwright/test');
const path = require('path');
const fs = require('fs');

const baseURL = 'http://127.0.0.1:8799';
const received = path.join(__dirname, '..', '.tmp', 'received');

test('the phone and PC pages speak Portuguese, and the toggle goes back to English', async ({ page, context, request }) => {
  await context.addCookies([{ name: 'hd_lang', value: 'pt', url: baseURL }]);
  const created = await request.post('/api/receive', { data: { folder: received } });
  expect(created.ok()).toBeTruthy();
  const { id } = await created.json();

  await page.goto(`/r/${id}`);
  await expect(page.locator('#pick h1')).toHaveText('Enviar ficheiros');
  await expect(page.locator('#choose')).toHaveText('Escolher ficheiros');
  await expect(page.locator('#limits')).toContainText('Até 2 GB por envio');

  // Choosing a file is translated too, including the countdown sentence.
  await page.setInputFiles('#picker', {
    name: 'nota.txt',
    mimeType: 'text/plain',
    buffer: Buffer.from('olá'),
  });
  await expect(page.locator('#confirm h1')).toHaveText('1 documento');
  await expect(page.locator('#autoNote')).toContainText('A enviar em 4');

  // The switch stores the choice and reloads in English.
  await page.locator('.langToggle').click();
  await expect(page.locator('#pick h1')).toHaveText('Send files');
  await expect(page.locator('#choose')).toHaveText('Choose files');

  await page.goto('/history');
  await expect(page.locator('h1')).toHaveText('Received files');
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
