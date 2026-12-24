const fs = require('fs');
const path = require('path');
const { test, expect } = require('@playwright/test');

const baseURL = 'http://127.0.0.1:8799';
const folders = [];

test.beforeEach(async ({ request }) => {
  await request.post('/api/language', { data: { language: 'en' } });
});
test.afterEach(async ({ request }) => {
  await request.post('/api/language', { data: { language: 'en' } });
  for (const folder of folders.splice(0)) fs.rmSync(folder, { recursive: true, force: true });
});

const receiveFolder = async (request) => {
  const tmp = path.join(__dirname, '..', '.tmp');
  fs.mkdirSync(tmp, { recursive: true });
  const folder = fs.mkdtempSync(path.join(tmp, 'note-'));
  folders.push(folder);
  const created = await request.post('/api/receive', { data: { folder } });
  expect(created.ok()).toBeTruthy();
  return { folder, id: (await created.json()).id };
};

test('the receive page turns a note into a .txt file with a live count', async ({ page, request }) => {
  const { id } = await receiveFolder(request);
  await page.goto(`/r/${id}`);
  await expect(page.locator('#pick')).toBeVisible();

  // The composer sits in a closed disclosure on the picker card.
  await page.locator('details.textBox summary').click();
  const text = 'https://example.com/hello?from=handdrop';
  await page.locator('#textInput').fill(text);
  await expect(page.locator('#textCount')).toHaveText(`${text.length} / 32,000`);

  await page.locator('#textSend').click();
  await expect(page.locator('#confirm')).toBeVisible();
  await expect(page.locator('#confirmTitle')).toHaveText('1 document');
  // A text note shows a TXT badge tile whose title is the note's own name.
  await expect(page.locator('#thumbs .fileBadge')).toHaveText('TXT');
  await expect(page.locator('#thumbs figure.file')).toHaveAttribute('title', /^note-[\d-]+\.txt$/);
  await expect(page.locator('#textCount')).toHaveText('0 / 32,000');

  await page.locator('#send').click();
  await expect(page.locator('#done')).toBeVisible({ timeout: 20_000 });

  const state = await (await request.get(`/api/receive/${id}`)).json();
  expect(state.files).toHaveLength(1);
  const name = state.files[0].name;
  expect(name).toMatch(/^note-[\d-]+\.txt$/);

  const saved = await request.post(`/api/receive/${id}/save`, { data: {} });
  expect(saved.ok()).toBeTruthy();
  const history = await (await request.get('/api/history')).json();
  const entry = history.entries.find((item) => item.name === name);
  expect(entry).toBeTruthy();
  expect(fs.readFileSync(entry.path, 'utf8')).toBe(text);
});

test('Ctrl+Enter sends the note too, and an empty note sends nothing', async ({ page, request }) => {
  const { id } = await receiveFolder(request);
  await page.goto(`/r/${id}`);
  await expect(page.locator('#pick')).toBeVisible();

  await page.locator('details.textBox summary').click();
  // An empty box does nothing, not even a confirm card.
  await page.locator('#textSend').click();
  await expect(page.locator('#confirm')).toBeHidden();
  await expect(page.locator('#pick')).toBeVisible();

  const note = 'A note from the keyboard';
  await page.locator('#textInput').fill(note);
  await expect(page.locator('#textCount')).toHaveText(`${note.length} / 32,000`);
  await page.locator('#textInput').press('Control+Enter');
  await expect(page.locator('#confirm')).toBeVisible();
  await expect(page.locator('#thumbs figure.file')).toHaveAttribute('title', /^note-[\d-]+\.txt$/);
});

test('a share from the phone lands in the note box of the linked page', async ({ page, context, request }) => {
  // The share target only exists behind a linked phone: finish a receive code
  // first, the same way the PC barcode links the phone.
  const { id } = await receiveFolder(request);
  await page.goto(`/r/${id}`);
  await expect(page.locator('#pick')).toBeVisible();
  await page.setInputFiles('#picker', {
    name: 'link-photo.png',
    mimeType: 'image/png',
    buffer: Buffer.from(
      'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
      'base64'
    ),
  });
  await expect(page.locator('#confirm')).toBeVisible();
  await page.locator('#send').click();
  await expect(page.locator('#done')).toBeVisible({ timeout: 20_000 });

  // Every engine and every local run sends its own note: the server keeps a
  // permanent duplicate check, so the same bytes twice would be folded into
  // the first copy and never appear as a new arrival.
  const shared = `Read this: https://example.com/article?run=${Date.now()}`;
  const response = await page.goto(`/phone/share?title=HandDrop+share&text=${encodeURIComponent(shared)}`);
  expect(response.ok()).toBeTruthy();
  await expect(page).toHaveURL(/\/phone(\?|$)/);
  const prefilled = `HandDrop share\n${shared}`;
  await expect(page.locator('#textInput')).toHaveValue(prefilled);
  await expect(page.locator('#textCount')).toHaveText(`${prefilled.length} / 32,000`);
  // The composer opens by itself when a share filled it.
  await expect(page.locator('#textInput')).toBeVisible();

  // The share text is taken out of the address, so a reload does not prefill
  // the box a second time.
  expect(page.url()).not.toContain('handdrop_share_text');
  expect(page.url()).not.toContain('HandDrop+share');

  // One tap sends the shared text as a note to the PC. The linked page saves
  // straight into the PC folder, so the new file lands in the arrivals list.
  const before = await (await request.get('/api/received')).json();
  const known = new Set((before.received || []).map((file) => file.id));
  await page.locator('#textSend').click();
  await expect(page.locator('#confirm')).toBeVisible();
  await page.locator('#send').click();
  const deadline = Date.now() + 20_000;
  let entry;
  while (Date.now() < deadline && !entry) {
    const after = await (await request.get('/api/received')).json();
    entry = (after.received || []).find((file) => !known.has(file.id) && (String(file.type || '').startsWith('text/') || /\.txt$/i.test(file.name || '')));
    if (!entry) await page.waitForTimeout(250);
  }
  expect(entry, 'the shared note did not reach the PC').toBeTruthy();
  const body = await (await request.get(`/received/${encodeURIComponent(entry.id)}`)).text();
  expect(body).toBe(prefilled);
});
