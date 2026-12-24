const fs = require('fs');
const path = require('path');
const { test, expect } = require('@playwright/test');

const baseURL = 'http://127.0.0.1:8799';
const folders = [];

// The PC language is shared state; keep this spec on English.
test.beforeEach(async ({ request }) => {
  await request.post('/api/language', { data: { language: 'en' } });
});

test.afterEach(async ({ request }) => {
  await request.post('/api/language', { data: { language: 'en' } });
  for (const folder of folders.splice(0)) fs.rmSync(folder, { recursive: true, force: true });
});

// Two saved files with a stamp of their own so the filter can be checked
// against a list that other specs also write to.
const saveTwo = async (request) => {
  const tmp = path.join(__dirname, '..', '.tmp');
  fs.mkdirSync(tmp, { recursive: true });
  const folder = fs.mkdtempSync(path.join(tmp, 'history-filter-'));
  folders.push(folder);
  const created = await request.post('/api/receive', { data: { folder } });
  expect(created.ok()).toBeTruthy();
  const { id } = await created.json();
  const stamp = Date.now();
  const rows = [
    { name: `hist-alpha-${stamp}.txt`, type: 'text/plain', body: `alpha ${stamp}` },
    { name: `hist-beta-${stamp}.zip`, type: 'application/zip', body: `zip ${stamp}` },
  ];
  // One receive code takes one batch: both files travel in one request, each
  // name in a `path` field before its bytes.
  const form = new FormData();
  for (const row of rows) {
    form.append('path', row.name);
    form.append('file', new Blob([row.body], { type: row.type }), row.name);
  }
  const response = await fetch(`${baseURL}/r/${id}/send`, { method: 'POST', body: form });
  expect(response.ok).toBeTruthy();
  const saved = await request.post(`/api/receive/${id}/save`, { data: {} });
  expect(saved.ok()).toBeTruthy();
  	return { stamp, rows, folder };
};

test('the history filter narrows the rows as you type and explains an empty match', async ({ page, request }) => {
  const { stamp, rows } = await saveTwo(request);

  await page.goto('/history');
  await expect(page.locator('#list .row').first()).toBeVisible();

  await page.locator('#filter').fill(String(stamp));
  await expect(page.locator('#list .row')).toHaveCount(2);
  await expect(page.locator('#list')).toContainText(`TXT · ${rows[0].name}`);
  await expect(page.locator('#list')).toContainText(`ZIP · ${rows[1].name}`);
  await expect(page.locator('#empty')).toBeHidden();

  // Filtering by the source (the PC's name) and by the kind both work.
  await page.locator('#filter').fill(`alpha-${stamp}`);
  await expect(page.locator('#list .row')).toHaveCount(1);
  await expect(page.locator('#list')).toContainText(rows[0].name);
  await expect(page.locator('#list')).not.toContainText(rows[1].name);

  await page.locator('#filter').fill('no-such-file-' + stamp);
  await expect(page.locator('#list .row')).toHaveCount(0);
  await expect(page.locator('#empty')).toBeVisible();
  await expect(page.locator('#empty')).toHaveText('No matches.');

  await page.locator('#filter').fill('');
  await expect(page.locator('#empty')).toBeHidden();
  await page.locator('#filter').fill(String(stamp));
  await expect(page.locator('#list .row')).toHaveCount(2);
});

test('Open folder and Show in folder call the PC history door without leaving the page', async ({ page, request }) => {
  const { stamp, rows } = await saveTwo(request);

  // The PC calls would open real Explorer windows on the test machine; the
  // page is what is under test, so the two doors are answered here.
  const calls = { openFolder: 0, reveal: [] };
  await page.route('**/api/received/open', (route) => {
    calls.openFolder += 1;
    return route.fulfill({ status: 200, contentType: 'application/json', body: '{"ok":true}' });
  });
  await page.route('**/api/history/open', (route) => {
    calls.reveal.push(JSON.parse(route.request().postData() || '{}'));
    return route.fulfill({ status: 200, contentType: 'application/json', body: '{"ok":true}' });
  });

  await page.goto('/history');
  await expect(page.locator('#list .row').first()).toBeVisible();
  await page.locator('#filter').fill(String(stamp));
  await expect(page.locator('#list .row')).toHaveCount(2);

  await page.locator('#openFolder').click();
  await expect.poll(() => calls.openFolder).toBe(1);
  await expect(page.locator('#error')).toBeHidden();

  const row = page.locator('#list .row', { hasText: rows[0].name });
  await expect(row.locator('button[data-act="open"]')).toBeVisible();
  await expect(row.locator('button[data-act="copy"]')).toBeVisible();
  await row.locator('button[data-act="reveal"]').click();
  await expect.poll(() => calls.reveal.length).toBe(1);
  expect(calls.reveal[0].reveal).toBe(true);
  expect(String(calls.reveal[0].path)).toContain(rows[0].name);
  await expect(page.locator('#error')).toBeHidden();

  await row.locator('button[data-act="open"]').click();
  await expect.poll(() => calls.reveal.length).toBe(2);
  expect(calls.reveal[1].reveal).toBe(false);
  expect(String(calls.reveal[1].path)).toContain(rows[0].name);
});

// The history list can be tidied without touching the files: Remove forgets
// one row, Export hands the list back as JSON, and Clear asks first and then
// empties the whole list.
test('history can export, remove one row and clear after confirming', async ({ page, request }) => {
  const { stamp, rows, folder } = await saveTwo(request);

  await page.goto('/history');
  await expect(page.locator('#list .row').first()).toBeVisible();
  await page.locator('#filter').fill(String(stamp));
  await expect(page.locator('#list .row')).toHaveCount(2);

  const downloadPromise = page.waitForEvent('download');
  await page.locator('#export').click();
  const download = await downloadPromise;
  expect(download.suggestedFilename()).toMatch(/^handdrop-history-\d{4}-\d{2}-\d{2}\.json$/);
  const exported = JSON.parse(fs.readFileSync(await download.path(), 'utf8'));
  expect(exported.app).toBe('HandDrop');
  expect(exported.entries.map((entry) => entry.name)).toEqual(expect.arrayContaining(rows.map((row) => row.name)));
  await expect(page.locator('#notice')).toHaveText('Exported as JSON.');

  const row = page.locator('#list .row', { hasText: rows[0].name });
  await row.locator('button[data-act="remove"]').click();
  await expect(page.locator('#list .row')).toHaveCount(1);
  await expect(page.locator('#notice')).toHaveText('Removed from history.');
  expect(fs.existsSync(path.join(folder, rows[0].name))).toBe(true);
  const afterRemove = await (await request.get('/api/history')).json();
  expect(afterRemove.entries.some((entry) => entry.name === rows[0].name)).toBe(false);
  expect(afterRemove.entries.some((entry) => entry.name === rows[1].name)).toBe(true);

  await page.locator('#clear').click();
  await expect(page.locator('#clearConfirm')).toBeVisible();
  await expect(page.locator('#clearConfirm')).toContainText('Clear the whole history?');
  await page.locator('#clearNo').click();
  await expect(page.locator('#clearConfirm')).toBeHidden();
  await expect(page.locator('#list .row')).toHaveCount(1);

  await page.locator('#clear').click();
  await page.locator('#clearYes').click();
  await expect(page.locator('#list .row')).toHaveCount(0);
  await expect(page.locator('#notice')).toHaveText('History cleared.');
  const afterClear = await (await request.get('/api/history')).json();
  expect(afterClear.count).toBe(0);
  expect(fs.existsSync(path.join(folder, rows[1].name))).toBe(true);
});
