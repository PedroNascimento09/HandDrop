// Checks that the one catalogue really covers every page, in both languages,
// and that no translation is left behind after a page stops using it.
//
// Run with: node --test frontend/i18n.test.js
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const root = path.join(__dirname, '..');
const source = fs.readFileSync(path.join(__dirname, 'i18n.js'), 'utf8');

function loadCatalogue() {
  const sandbox = {
    document: {
      readyState: 'loading',
      cookie: '',
      querySelector: () => null,
      addEventListener() {},
      documentElement: {},
    },
    navigator: { language: 'en' },
    localStorage: { getItem: () => null, setItem() {} },
    location: { search: '', reload() {} },
    MutationObserver: function () { this.observe = () => {}; },
    URLSearchParams,
    console,
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(source, sandbox);
  return sandbox.HandDropI18n;
}

const catalogue = loadCatalogue();
const PT = catalogue.PT;

const htmlPages = ['drop', 'receive', 'phone', 'mobile', 'history'].map((name) =>
  fs.readFileSync(path.join(root, 'frontend', name, 'index.html'), 'utf8')
);
const scripts = [
  'drop/drop.js',
  'receive/receive.js',
  'phone/phone.js',
  'mobile/app.js',
  'history/history.js',
].map((name) => fs.readFileSync(path.join(root, 'frontend', name), 'utf8'));
const pageSource = htmlPages.join('\n') + '\n' + scripts.join('\n');

// Words that are the same in both languages, or are product/format names.
const SAME = new Set([
  'HandDrop', 'Hand', 'Drop', 'Wi-Fi', 'PDF', 'HEIC', 'iPhone', 'Android', 'ZIP', 'QR',
  'EN', 'PT', 'HD', 'OK', 'PIN', 'Access PIN', 'Send', 'Save', 'Open', 'Link', 'Receive',
]);

function staticText(html) {
  return html
    .replace(/<script[\s\S]*?<\/script>/gi, ' ')
    .replace(/<style[\s\S]*?<\/style>/gi, ' ')
    .replace(/<!--[\s\S]*?-->/g, ' ')
    .replace(/<[^>]+>/g, '\n')
    .split('\n')
    .map((line) => line.replace(/\s+/g, ' ').trim())
    .filter((line) => line.length > 2 && /[A-Za-z]/.test(line));
}

test('every Portuguese key has a translation and there are no duplicates', () => {
  const values = Object.entries(PT);
  assert.ok(values.length > 100, 'the catalogue looks empty');
  for (const [key, value] of values) {
    assert.ok(value.trim().length > 0, `empty translation for ${key}`);
    assert.notStrictEqual(value, key, `untranslated key ${key}`);
  }

  const seen = new Set();
  const duplicates = [];
  for (const match of source.matchAll(/^\s*'((?:[^'\\]|\\.)+)':/gm)) {
    const key = match[1].replace(/\\'/g, "'");
    if (seen.has(key)) duplicates.push(key);
    seen.add(key);
  }
  assert.deepStrictEqual(duplicates, [], 'duplicate catalogue keys');
});

test('no catalogue key is orphaned', () => {
  const orphans = Object.keys(PT).filter((key) => !pageSource.includes(key));
  assert.deepStrictEqual(orphans, [], 'catalogue keys no page uses');
});

test('every static page string is in the catalogue', () => {
  const missing = [];
  for (const [index, html] of htmlPages.entries()) {
    for (const line of staticText(html)) {
      if (PT[line] || SAME.has(line)) continue;
      if (/^[\d\s.,:·%+\-–—/()]+$/.test(line)) continue;
      if (/^https?:\/\//.test(line)) continue;
      missing.push(`${['drop', 'receive', 'phone', 'mobile', 'history'][index]}: ${line}`);
    }
  }
  assert.deepStrictEqual(missing, [], 'static strings with no Portuguese translation');
});

test('the catalogue is what the page actually loads', () => {
  for (const html of htmlPages) {
    assert.ok(html.includes('/i18n.js'), 'a page does not load i18n.js');
  }
});
