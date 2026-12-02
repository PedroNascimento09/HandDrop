const fs = require('fs');
const os = require('os');
const path = require('path');
const { test, expect } = require('@playwright/test');

// A real 1x1 PNG: the server decides the type from its first bytes, so the
// fixture has to be a valid image rather than a renamed text file.
const png = Buffer.from(
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==',
  'base64'
);

const photo = { name: 'photo.png', mimeType: 'image/png', buffer: png };

test('the drop page shows the photo and saves it', async ({ page, request }) => {
  const created = await request.post('/api/drop', { multipart: { file: photo } });
  expect(created.ok()).toBeTruthy();
  const { id } = await created.json();

  await page.goto(`/d/${id}`);
  await expect(page.locator('#ask')).toBeVisible();
  await expect(page.locator('#photoFrame img').first()).toBeVisible();

  const [download] = await Promise.all([
    page.waitForEvent('download'),
    page.locator('#save').click(),
  ]);
  expect(download.suggestedFilename()).toMatch(/\.png$/i);
});

test('a receive code opens the picker and delivers the photo', async ({ page, request }) => {
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), 'handdrop-e2e-receive-'));
  const created = await request.post('/api/receive', { data: { folder } });
  expect(created.ok()).toBeTruthy();
  const { id } = await created.json();

  await page.goto(`/r/${id}`);
  await expect(page.locator('#pick')).toBeVisible();

  // The page may open the picker by itself; either path ends in the same
  // change event on the hidden input.
  await page.setInputFiles('#picker', photo);
  await expect(page.locator('#confirm')).toBeVisible();
  await page.locator('#send').click();

  await expect(page.locator('#done')).toBeVisible({ timeout: 20_000 });
  await expect(page.locator('#done')).toContainText('Sent to your PC');

  // The phone's job ends with the upload on the PC's disk, waiting for the
  // person at the PC to press Save. "pending" is that state; "done" only
  // arrives after the native window commits the files.
  const state = await request.get(`/api/receive/${id}`);
  expect(state.ok()).toBeTruthy();
  const payload = await state.json();
  expect(payload.state).toBe('pending');
  expect(payload.files).toHaveLength(1);
  expect(payload.files[0].name).toMatch(/\.png$/i);
});

test('the linked-phone page loads under the strict security policy', async ({ page }) => {
  const errors = [];
  page.on('console', (message) => {
    if (message.type() === 'error') errors.push(message.text());
  });

  const response = await page.goto('/phone');
  expect(response.status()).toBe(200);
  expect(response.headers()['content-security-policy']).toContain("default-src 'self'");
  await expect(page).toHaveTitle(/HandDrop/);
  await expect(page.locator('body')).not.toBeEmpty();

  expect(errors).toEqual([]);
});
