const fs = require('fs');
const path = require('path');
const zlib = require('zlib');
const { test, expect } = require('@playwright/test');

const baseURL = 'http://127.0.0.1:8799';

// A real 2x2 PNG per call: a tEXt chunk with the stamp keeps every photo's
// bytes its own, so the server's permanent duplicate check never folds two
// test photos into one.
const crcTable = (() => {
  const table = new Uint32Array(256);
  for (let n = 0; n < 256; n++) {
    let c = n;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    table[n] = c >>> 0;
  }
  return table;
})();
const crc32 = (buffer) => {
  let c = 0xffffffff;
  for (const byte of buffer) c = crcTable[(c ^ byte) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
};
const chunk = (type, data) => {
  const length = Buffer.alloc(4);
  length.writeUInt32BE(data.length, 0);
  const body = Buffer.concat([Buffer.from(type, 'ascii'), data]);
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(body), 0);
  return Buffer.concat([length, body, crc]);
};
const pngOf = (r, g, b, stamp) => {
  const header = Buffer.from([0, 0, 0, 2, 0, 0, 0, 2, 8, 2, 0, 0, 0]);
  const row = Buffer.from([0, r, g, b, r, g, b]);
  const pixels = Buffer.concat([row, row]);
  const text = Buffer.concat([Buffer.from('stamp\0', 'latin1'), Buffer.from(String(stamp), 'latin1')]);
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', header),
    chunk('tEXt', text),
    chunk('IDAT', zlib.deflateSync(pixels)),
    chunk('IEND', Buffer.alloc(0)),
  ]);
};

// Enough of an MP4 header for the server to class the file as a video.
const mp4 = Buffer.from([
  0x00, 0x00, 0x00, 0x18, 0x66, 0x74, 0x79, 0x70, 0x69, 0x73, 0x6f, 0x6d,
  0x00, 0x00, 0x00, 0x01, 0x69, 0x73, 0x6f, 0x6d, 0x6d, 0x70, 0x34, 0x31,
  0x00, 0x00, 0x00, 0x08, 0x66, 0x72, 0x65, 0x65, 0x00, 0x00, 0x00, 0x00,
]);

const folders = [];
test.afterEach(() => {
  for (const folder of folders.splice(0)) fs.rmSync(folder, { recursive: true, force: true });
});

test('a photo opens in a photo carousel that never walks into videos', async ({ page, request }) => {
  const tmp = path.join(__dirname, '..', '.tmp');
  fs.mkdirSync(tmp, { recursive: true });
  const folder = fs.mkdtempSync(path.join(tmp, 'carousel-'));
  folders.push(folder);

  const created = await request.post('/api/receive', { data: { folder } });
  expect(created.ok()).toBeTruthy();
  const { id } = await created.json();

  const stamp = Date.now();
  const names = [`carousel-a-${stamp}.png`, `carousel-b-${stamp}.png`];
  const videoName = `carousel-v-${stamp}.mp4`;
  // One receive code takes one batch, so the two photos and the video travel
  // in the same multipart request, each name in a `path` field before its bytes.
  const form = new FormData();
  const add = (name, type, buffer) => {
    form.append('path', name);
    form.append('file', new Blob([buffer], { type }), name);
  };
  add(names[0], 'image/png', pngOf(255, 0, 0, `${stamp}-a`));
  add(names[1], 'image/png', pngOf(0, 128, 255, `${stamp}-b`));
  add(videoName, 'video/mp4', Buffer.concat([mp4, Buffer.from(String(stamp))]));
  const sent = await fetch(`${baseURL}/r/${id}/send`, { method: 'POST', body: form });
  expect(sent.ok).toBeTruthy();
  const saved = await request.post(`/api/receive/${id}/save`, { data: {} });
  expect(saved.ok()).toBeTruthy();

  const received = (await (await request.get('/api/received')).json()).received || [];
  const a = received.find((file) => file.name === names[0]);
  const b = received.find((file) => file.name === names[1]);
  const video = received.find((file) => file.name === videoName);
  expect(a && b && video, 'saved batch missing from received').toBeTruthy();

  // The photo carousel is every photo on the PC, in the same order the viewer
  // reads them; the video saved beside them is not part of it.
  const photos = received.filter((file) => String(file.type || '').startsWith('image/'));
  const start = photos.findIndex((file) => file.id === a.id);
  expect(start).toBeGreaterThanOrEqual(0);
  expect(photos.length).toBeGreaterThanOrEqual(2);

  await page.goto(`/view?id=${encodeURIComponent(a.id)}`);
  await expect(page.locator('#viewer')).toBeVisible();
  await expect(page.locator('#image')).toBeVisible();
  await expect(page.locator('#video')).toBeHidden();
  await expect(page.locator('#title')).toHaveText(a.name);
  await expect(page.locator('#counter')).toHaveText(`${start + 1} / ${photos.length} photos`);
  await expect(page.locator('#prevBtn')).toBeVisible();
  await expect(page.locator('#nextBtn')).toBeVisible();
  await expect(page.locator('#rail .railChip')).toHaveCount(photos.length);

  const image = page.locator('#image');
  const src = await image.getAttribute('src');
  expect(src).toContain(`/received/${encodeURIComponent(a.id)}`);
  expect(src).toContain('preview=1');

  // Stepping with the arrow walks every photo and comes back to this one; the
  // video beside them never shows up in the photo carousel.
  const photoNames = new Set(photos.map((file) => file.name));
  for (let step = 1; step <= photos.length; step++) {
    await page.locator('#nextBtn').click();
    const expected = photos[(start + step) % photos.length];
    await expect(page.locator('#title')).toHaveText(expected.name);
    await expect(page.locator('#counter')).toHaveText(`${((start + step) % photos.length) + 1} / ${photos.length} photos`);
    expect(photoNames.has(await page.locator('#title').textContent())).toBeTruthy();
    await expect(page.locator('#image')).toBeVisible();
    await expect(page.locator('#video')).toBeHidden();
    const download = await page.locator('#download').getAttribute('download');
    expect(download).toBe(expected.name);
  }
  await expect(page.locator('#title')).toHaveText(a.name);

  // The video opens on its own carousel: one video means no counter and no
  // arrows; other specs may have saved videos beside it, and then it walks the
  // video set only, never the photos.
  const listed = (await (await request.get('/api/received')).json()).received || [];
  const videos = listed.filter((file) => String(file.type || '').startsWith('video/'));
  const videoIndex = videos.findIndex((file) => file.id === video.id);
  expect(videoIndex).toBeGreaterThanOrEqual(0);
  await page.goto(`/view?id=${encodeURIComponent(video.id)}`);
  await expect(page.locator('#viewer')).toBeVisible();
  await expect(page.locator('#video')).toBeVisible();
  await expect(page.locator('#image')).toBeHidden();
  await expect(page.locator('#title')).toHaveText(videoName);
  await expect(page.locator('#meta')).toContainText('Original quality');
  if (videos.length > 1) {
    await expect(page.locator('#counter')).toHaveText(`${videoIndex + 1} / ${videos.length} videos`);
    await expect(page.locator('#prevBtn')).toBeVisible();
    await expect(page.locator('#nextBtn')).toBeVisible();
  } else {
    await expect(page.locator('#counter')).toBeHidden();
    await expect(page.locator('#prevBtn')).toBeHidden();
    await expect(page.locator('#nextBtn')).toBeHidden();
  }
});
