// Dev-only helper. Builds frontend/i18n.langs.js from the English source keys
// using Google's public translate endpoint. The app never calls it: it just
// reads the generated, committed catalogue.
const fs = require('fs');
const path = require('path');

const targets = process.argv.slice(2).length ? process.argv.slice(2) : [
  'es', 'fr', 'de', 'it', 'nl', 'pl', 'ru', 'tr', 'ar', 'hi', 'ja', 'ko', 'zh-CN',
];
const cacheDir = path.join('tools', '.cache');
fs.mkdirSync(cacheDir, { recursive: true, mode: 0o700 });
const keys = JSON.parse(fs.readFileSync(path.join(cacheDir, 'hd-keys.json'), 'utf8'));

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function translate(text, target, attempt = 0) {
  const url = 'https://clients5.google.com/translate_a/t?client=dict-chrome-ex'
    + `&sl=en&tl=${encodeURIComponent(target)}&q=${encodeURIComponent(text)}`;
  try {
    // codeql[js/file-access-to-http] the URL host is a fixed constant; only this repo's own UI strings travel as the query.
    const response = await fetch(url, { signal: AbortSignal.timeout(15000) });
    if (!response.ok) throw new Error(String(response.status));
    const data = await response.json();
    const out = Array.isArray(data) ? data.join('') : String(data);
    if (!out.trim()) throw new Error('empty');
    return out.trim();
  } catch (error) {
    if (attempt >= 3) throw error;
    await sleep(600 * (attempt + 1));
    return translate(text, target, attempt + 1);
  }
}

async function pool(items, size, work) {
  const out = new Array(items.length);
  let next = 0;
  await Promise.all(Array.from({ length: size }, async () => {
    while (next < items.length) {
      const index = next++;
      out[index] = await work(items[index]);
    }
  }));
  return out;
}

(async () => {
  const all = {};
  for (const target of targets) {
    const done = path.join(cacheDir, `hd-lang-${target}.json`);
    let existing;
    try {
      existing = JSON.parse(fs.readFileSync(done, 'utf8'));
    } catch { existing = null; }
    if (existing) {
      if (Object.keys(existing).length === keys.length) {
        all[target] = existing;
        console.log(target, 'already done');
        continue;
      }
    }
    const started = Date.now();
    const values = await pool(keys, 3, async (key) => {
      await sleep(40);
      return translate(key, target);
    });
    all[target] = Object.fromEntries(keys.map((key, i) => [key, values[i]]));
    console.log(target, 'done in', Date.now() - started, 'ms');
    fs.writeFileSync(path.join(cacheDir, `hd-lang-${target}.json`), JSON.stringify(all[target], null, 1));
  }
  fs.writeFileSync(path.join(cacheDir, 'hd-langs.json'), JSON.stringify(all));
})().catch((error) => { console.error(error); process.exit(1); });
