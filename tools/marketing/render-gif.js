// Renders tools/marketing/demo.html frame by frame with real Chromium and
// assembles docs/marketing/demo.gif. Usage:
//   node tools/marketing/render-gif.js            (full GIF)
//   node tools/marketing/render-gif.js --stills   (a few PNG stills in /tmp)
const fs = require('fs');
const os = require('os');
const path = require('path');
const { execFileSync } = require('child_process');
const { chromium } = require('../../e2e/node_modules/@playwright/test');

const here = __dirname;
const root = path.resolve(here, '..', '..');
const demo = 'file:///' + path.join(here, 'demo.html').replace(/\\/g, '/');
const outGif = path.join(root, 'docs', 'marketing', 'demo.gif');
const FPS = 25;
const STEP = 1000 / FPS;

async function main() {
  const stills = process.argv.includes('--stills');
  const browser = await chromium.launch();
  const context = await browser.newContext({
    viewport: { width: 1280, height: 720 },
    deviceScaleFactor: 2,
    colorScheme: 'light',
  });
  const page = await context.newPage();
  await page.goto(demo);
  await page.evaluate(async () => {
    await document.fonts.ready;
    const imgs = [...document.querySelectorAll('img')];
    await Promise.all(imgs.map((img) => img.decode ? img.decode().catch(() => {}) : Promise.resolve()));
  });
  const duration = await page.evaluate(() => window.DURATION);

  if (stills) {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'handdrop-stills-'));
    const times = [500, 1300, 1750, 3000, 3400, 4100, 4650, 5400, 6500, 7600, 8100, 9500, 11200, 14000];
    for (const t of times) {
      await page.evaluate((ms) => window.seek(ms), t);
      const file = path.join(dir, `still-${String(t).padStart(5, '0')}.png`);
      await page.screenshot({ path: file });
      console.log(file);
    }
    await browser.close();
    return;
  }

  const keep = process.env.GIF_FRAMES;
  const frames = keep || fs.mkdtempSync(path.join(os.tmpdir(), 'handdrop-gif-frames-'));
  fs.mkdirSync(frames, { recursive: true });
  const total = Math.round(duration / STEP);
  for (let i = 0; i < total; i++) {
    await page.evaluate((ms) => window.seek(ms), i * STEP);
    await page.screenshot({ path: path.join(frames, `f${String(i).padStart(4, '0')}.png`) });
    if (i % 50 === 0) process.stdout.write(`frame ${i}/${total}\n`);
  }
  await browser.close();

  execFileSync('ffmpeg', [
    '-y', '-loglevel', 'error',
    '-framerate', String(FPS),
    '-i', path.join(frames, 'f%04d.png'),
    '-filter_complex',
    '[0:v]scale=1280:720:flags=lanczos,split[a][b];[a]palettegen=max_colors=128:stats_mode=diff[p];[b][p]paletteuse=dither=bayer:bayer_scale=5:diff_mode=rectangle',
    '-loop', '0',
    outGif,
  ], { stdio: 'inherit' });
  if (!keep) fs.rmSync(frames, { recursive: true, force: true });
  const size = fs.statSync(outGif).size;
  console.log(`wrote ${outGif} (${(size / 1024 / 1024).toFixed(2)} MB)`);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
