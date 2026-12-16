// Captures the real phone pages from a running HandDrop server at 2x.
// Usage: node tools/marketing/capture-phone.js [baseURL]
// Writes docs/marketing/source/phone-*.png. No mock UI: every pixel comes
// from the server's own pages and the real upload path.
const fs = require('fs');
const os = require('os');
const path = require('path');
const { chromium } = require('../../e2e/node_modules/@playwright/test');

const base = process.argv[2] || process.env.HANDDROP_BASE || 'http://127.0.0.1:8799';
const out = path.resolve(__dirname, '../../docs/marketing/source');
const photos = [1, 2, 3].map((i) => path.resolve(__dirname, `photos/photo-${i}.jpg`));

async function main() {
  fs.mkdirSync(out, { recursive: true });
  const folder = fs.mkdtempSync(path.join(os.tmpdir(), 'handdrop-marketing-receive-'));
  const browser = await chromium.launch();
  const context = await browser.newContext({
    viewport: { width: 440, height: 900 },
    deviceScaleFactor: 2,
    locale: 'en-US',
    colorScheme: 'light',
  });
  const page = await context.newPage();
  const spots = {};
  const norm = (box) => ({ x: box.x / 440, y: box.y / 900, w: box.width / 440, h: box.height / 900 });

  // Phone to PC: the receive page, from picker to sent.
  const created = await fetch(`${base}/api/receive`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ folder }),
  }).then((r) => r.json());
  if (!created.id) throw new Error(`receive create failed: ${JSON.stringify(created)}`);

  await page.goto(`${base}/r/${created.id}`);
  await page.waitForSelector('#pick:not([hidden])');
  await page.waitForTimeout(300);
  await page.screenshot({ path: path.join(out, 'phone-pick.png') });
  spots.pick = { choose: norm(await page.locator('#choose').boundingBox()) };

  await page.setInputFiles('#picker', photos);
  await page.waitForSelector('#confirm:not([hidden])');
  await page.waitForTimeout(300);
  await page.screenshot({ path: path.join(out, 'phone-confirm.png') });
  spots.confirm = { send: norm(await page.locator('#send').boundingBox()) };

  // Slow the upload just enough to catch the real progress state.
  const cdp = await context.newCDPSession(page);
  await cdp.send('Network.enable');
  await cdp.send('Network.emulateNetworkConditions', {
    offline: false,
    latency: 10,
    downloadThroughput: 10 * 1024 * 1024,
    uploadThroughput: 180 * 1024,
  });
  await page.click('#send');
  await page.waitForSelector('#sending:not([hidden])');
  await page.waitForTimeout(1500);
  await page.screenshot({ path: path.join(out, 'phone-sending.png') });
  await page.waitForSelector('#done:not([hidden])', { timeout: 60000 });
  await page.waitForTimeout(300);
  await page.screenshot({ path: path.join(out, 'phone-done.png') });

  // PC to phone: the drop page with the same three photos.
  const form = new FormData();
  for (const photo of photos) {
    form.append('file', new Blob([fs.readFileSync(photo)], { type: 'image/jpeg' }), path.basename(photo));
  }
  const drop = await fetch(`${base}/api/drop`, { method: 'POST', body: form }).then((r) => r.json());
  if (!drop.id) throw new Error(`drop create failed: ${JSON.stringify(drop)}`);
  await page.goto(`${base}/d/${drop.id}`);
  await page.waitForSelector('#ask:not([hidden])');
  await page.waitForFunction(() => {
    const img = document.querySelector('#photoFrame img');
    return img && img.complete && img.naturalWidth > 0;
  });
  await page.waitForTimeout(400);
  await page.screenshot({ path: path.join(out, 'phone-save.png') });

  fs.writeFileSync(path.join(out, 'phone-hotspots.json'), JSON.stringify(spots, null, 2));
  await browser.close();
  fs.rmSync(folder, { recursive: true, force: true });
  console.log('phone captures written to', out);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
