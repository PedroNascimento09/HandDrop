const fs = require('fs');
const path = require('path');
const { test, expect } = require('@playwright/test');

// Enough of an MP4 header for the server to class the file as a video. The
// viewer test is about the page, not about decoding frames.
const mp4 = Buffer.from([
  0x00, 0x00, 0x00, 0x18, 0x66, 0x74, 0x79, 0x70, 0x69, 0x73, 0x6f, 0x6d,
  0x00, 0x00, 0x00, 0x01, 0x69, 0x73, 0x6f, 0x6d, 0x6d, 0x70, 0x34, 0x31,
  0x00, 0x00, 0x00, 0x08, 0x66, 0x72, 0x65, 0x65, 0x00, 0x00, 0x00, 0x00,
]);

const folders = [];

test.afterEach(() => {
  for (const folder of folders.splice(0)) {
    fs.rmSync(folder, { recursive: true, force: true });
  }
});

test('a received video opens in the loopback viewer with its original offer', async ({ page, request }) => {
  const tmp = path.join(__dirname, '..', '.tmp');
  fs.mkdirSync(tmp, { recursive: true });
  const folder = fs.mkdtempSync(path.join(tmp, 'viewer-'));
  folders.push(folder);

  const created = await request.post('/api/receive', { data: { folder } });
  expect(created.ok()).toBeTruthy();
  const { id } = await created.json();

  const name = `viewer-clip-${Date.now()}.mp4`;
  await page.goto(`/r/${id}`);
  await expect(page.locator('#pick')).toBeVisible();
  await page.setInputFiles('#picker', { name, mimeType: 'video/mp4', buffer: mp4 });
  await expect(page.locator('#confirm')).toBeVisible();
  await page.locator('#send').click();
  await expect(page.locator('#done')).toBeVisible({ timeout: 20_000 });

  const before = await request.get('/api/received');
  expect(before.ok()).toBeTruthy();
  const known = new Set(((await before.json()).received || []).map((file) => file.id));

  const saved = await request.post(`/api/receive/${id}/save`, { data: {} });
  expect(saved.ok()).toBeTruthy();

  const list = await request.get('/api/received');
  expect(list.ok()).toBeTruthy();
  const received = (await list.json()).received || [];
  const entry = received.find((file) => !known.has(file.id) && file.size === mp4.length);
  expect(entry, 'saved video missing from: ' + JSON.stringify(received.map((file) => file.name))).toBeTruthy();
  // The tiny fixture is not a decodable film; the server keeps its .mp4 name.
  expect(entry.name.endsWith('.mp4') || String(entry.type).startsWith('video/'), 'saved entry: ' + JSON.stringify(entry)).toBeTruthy();

  await page.goto(`/view?id=${encodeURIComponent(entry.id)}`);
  await expect(page.locator('#viewer')).toBeVisible();
  await expect(page.locator('#empty')).toBeHidden();
  await expect(page.locator('#title')).toHaveText(entry.name);
  await expect(page.locator('#meta')).toContainText('Original quality');
  // One video means no arrows; a second saved video (another spec) turns the
  // video carousel on with this clip still on stage.
  const listed = (await (await request.get('/api/received')).json()).received || [];
  const videos = listed.filter((file) => String(file.type || '').startsWith('video/'));
  if (videos.length > 1) {
    await expect(page.locator('#prevBtn')).toBeVisible();
    await expect(page.locator('#nextBtn')).toBeVisible();
    await expect(page.locator('#counter')).toHaveText(new RegExp(`/ ${videos.length} videos$`));
    await expect(page.locator('#title')).toHaveText(entry.name);
  } else {
    await expect(page.locator('#prevBtn')).toBeHidden();
    await expect(page.locator('#nextBtn')).toBeHidden();
  }

  const download = page.locator('#download');
  await expect(download).toHaveAttribute('download', entry.name);
  const wanted = '/received/' + encodeURIComponent(entry.id);
  await expect(download).toHaveAttribute('href', wanted);

  const src = await page.locator('#video').evaluate((video) => video.getAttribute('src'));
  expect(src).toContain(wanted);

  const response = await request.get(`/received/${encodeURIComponent(entry.id)}`);
  expect(response.ok()).toBeTruthy();
  expect((await response.body()).equals(mp4)).toBeTruthy();
});
