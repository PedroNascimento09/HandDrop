// Dev-only helper. Joins the generated dictionaries with the sentences that
// carry counts and names, and writes frontend/i18n.langs.js. The app only ever
// reads the generated file.
const fs = require('fs');
const path = require('path');

const meta = {
  es: ['Español', 'ltr'], fr: ['Français', 'ltr'], de: ['Deutsch', 'ltr'],
  it: ['Italiano', 'ltr'], nl: ['Nederlands', 'ltr'], pl: ['Polski', 'ltr'],
  ru: ['Русский', 'ltr'], tr: ['Türkçe', 'ltr'], ar: ['العربية', 'rtl'],
  hi: ['हिन्दी', 'ltr'], ja: ['日本語', 'ltr'], ko: ['한국어', 'ltr'],
  'zh-CN': ['中文', 'ltr'],
};

// Parallel to RULES in frontend/i18n.js. The English source is the key; each
// translation keeps {1}, {2}, {3} in the position its grammar needs.
const templates = [
  '{1} files sent',
  '{1} files saved on the PC.',
  'Saved on the PC. {1} did not go through.',
  'On the PC, choose where to save these {1} files.',
  '{1} files reached the PC. The rest of the batch was too large.',
  '{1} files reached the PC, but the transfer was interrupted. Try again for the rest.',
  '{1} files reached the PC, but the rest were too large. Try fewer at a time.',
  'One file reached the PC, but the transfer was interrupted. Try again for the rest.',
  '{1} of {2}',
  '+{1} more in this transfer',
  'Download all {1} as one ZIP',
  'Save all {1} at once…',
  'See all {1} {2}',
  'Send {1} {2}',
  '{1} {2}',
  'Sending in {1}… tap Send now, or choose different files to stop.',
  'Switch to {1} theme',
  '{1} of 5 attempts left on this phone.',
  'Wrong PIN. {1} {2} left.',
  'Up to {1} per send · {2} files',
  'That selection is {1}. One send carries up to {2}; choose fewer files.',
  '{1} did not go through.',
  '{1} files',
  'Sending {1} of {2}…',
  'A ZIP file with {1} {2} downloads to your Downloads folder. Open it in Files to {3}.',
];

const nouns = {
  file: ['file', 'files'],
  photo: ['photo', 'photos'],
  video: ['video', 'videos'],
  audio: ['audio', 'audio'],
  document: ['document', 'documents'],
  archive: ['archive', 'archives'],
  try: ['try', 'tries'],
};
const themes = { dark: 'dark', light: 'light' };

// Languages whose noun after a number has more than two forms. Machine
// translation of the bare word cannot know them, so they are spelled out.
const pluralOverrides = {
  ru: {
    file: { one: 'файл', few: 'файла', many: 'файлов' },
    photo: { one: 'фото', few: 'фото', many: 'фото' },
    document: { one: 'документ', few: 'документа', many: 'документов' },
    archive: { one: 'архив', few: 'архива', many: 'архивов' },
    try: { one: 'попытка', few: 'попытки', many: 'попыток' },
  },
  pl: {
    file: { one: 'plik', few: 'pliki', many: 'plików' },
    photo: { one: 'zdjęcie', few: 'zdjęcia', many: 'zdjęć' },
    document: { one: 'dokument', few: 'dokumenty', many: 'dokumentów' },
    archive: { one: 'archiwum', few: 'archiwa', many: 'archiwów' },
    try: { one: 'próba', few: 'próby', many: 'prób' },
  },
  ar: {
    file: { one: 'ملف', two: 'ملفان', few: 'ملفات', many: 'ملفًا', other: 'ملف' },
    photo: { one: 'صورة', two: 'صورتان', few: 'صور', many: 'صورة', other: 'صورة' },
    document: { one: 'مستند', two: 'مستندان', few: 'مستندات', many: 'مستندًا', other: 'مستند' },
    archive: { one: 'أرشيف', two: 'أرشيفان', few: 'أرشيفات', many: 'أرشيفًا', other: 'أرشيف' },
    try: { one: 'محاولة', two: 'محاولتان', few: 'محاولات', many: 'محاولة', other: 'محاولة' },
  },
};

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

async function translate(text, target, attempt = 0) {
  const url = 'https://clients5.google.com/translate_a/t?client=dict-chrome-ex'
    + `&sl=en&tl=${encodeURIComponent(target)}&q=${encodeURIComponent(text)}`;
  try {
    const response = await fetch(url, { signal: AbortSignal.timeout(15000) });
    if (!response.ok) throw new Error(String(response.status));
    const data = await response.json();
    const out = Array.isArray(data) ? data.join('') : String(data);
    if (!out.trim()) throw new Error('empty');
    return out.trim();
  } catch (error) {
    if (attempt >= 3) throw error;
    await sleep(800 * (attempt + 1));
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
  const languages = {};
  for (const [code, [name, dir]] of Object.entries(meta)) {
    const cacheDir = path.join('tools', '.cache');
    const file = path.join(cacheDir, `hd-lang-${code}.json`);
    let raw;
    try {
      raw = JSON.parse(fs.readFileSync(file, 'utf8'));
    } catch {
      console.log('missing', code);
      continue;
    }
    const dict = {};
    for (const [key, value] of Object.entries(raw)) {
      let text = String(value).trim();
      // UI labels keep the sentence case of the English source.
      if (/^\p{Lu}/u.test(key) && /^\p{Ll}/u.test(text)) {
        text = text[0].toUpperCase() + text.slice(1);
      }
      dict[key] = text;
    }
    const ruleFile = path.join(cacheDir, `hd-rules-${code}.json`);
    let extra;
    try {
      extra = JSON.parse(fs.readFileSync(ruleFile, 'utf8'));
    } catch { }
    if (!extra) {
      const jobs = templates.map((text) => ['template', text])
        .concat(Object.entries(nouns).flatMap(([key, pair]) => pair.map((text) => [`noun:${key}`, text])))
        .concat(Object.entries(themes).map(([key, text]) => [`theme:${key}`, text]));
      const values = await pool(jobs, 3, async ([kind, text]) => {
        await sleep(40);
        return translate(text, code);
      });
      extra = { rules: [], nouns: {}, themes: {} };
      const byText = new Map(jobs.map(([, text], i) => [text, values[i]]));
      extra.rules = templates.map((text) => byText.get(text));
      for (const [key, pair] of Object.entries(nouns)) {
        extra.nouns[key] = { one: byText.get(pair[0]), other: byText.get(pair[1]) };
      }
      for (const [key, text] of Object.entries(themes)) extra.themes[key] = byText.get(text);
      fs.writeFileSync(ruleFile, JSON.stringify(extra, null, 1));
      console.log(code, 'rules done');
    }
    if (code === 'nl') dict['Open HandDrop'] = 'HandDrop openen';
    if (pluralOverrides[code]) {
      for (const [noun, forms] of Object.entries(pluralOverrides[code])) {
        extra.nouns[noun] = { ...extra.nouns[noun], ...forms };
      }
    }
    languages[code] = { name, dir, dict, rules: extra.rules, nouns: extra.nouns, themes: extra.themes };
  }

  const body = '// Generated by tools/build-langs.cjs. The app reads this file; it never\n'
    + '// calls a translation service. English is the source and is built in.\n'
    + 'window.HandDropLangs = ' + JSON.stringify(languages, null, 1) + ';\n';
  fs.writeFileSync('frontend/i18n.langs.js', body);
  console.log('wrote', Object.keys(languages).length, 'languages,',
    body.length, 'bytes');
})().catch((error) => { console.error(error); process.exit(1); });
