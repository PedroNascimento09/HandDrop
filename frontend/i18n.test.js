// Checks that every shipped catalogue covers every page string, that the
// count/name rules exist in each language, and that no key is left behind.
//
// Run with: node --test frontend/i18n.test.js
const test = require('node:test');
const assert = require('node:assert');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');

const root = path.join(__dirname, '..');
const source = fs.readFileSync(path.join(__dirname, 'i18n.js'), 'utf8');
const langsSource = fs.readFileSync(path.join(__dirname, 'i18n.langs.js'), 'utf8');

function loadCatalogue() {
  const sandbox = {
    document: {
      readyState: 'loading',
      cookie: '',
      title: '',
      querySelector: () => null,
      addEventListener() {},
      documentElement: {},
    },
    navigator: { language: 'en' },
    localStorage: { getItem: () => null, setItem() {} },
    location: { search: '' },
    MutationObserver: function () { this.observe = () => {}; },
    URLSearchParams,
    console,
  };
  sandbox.window = sandbox;
  vm.createContext(sandbox);
  vm.runInContext(langsSource, sandbox);
  vm.runInContext(source, sandbox);
  return { engine: sandbox.HandDropI18n, catalogs: sandbox.HandDropLangs };
}

const { engine, catalogs } = loadCatalogue();
const PT = engine.PT;
const codes = Object.keys(catalogs);

const htmlPages = ['drop', 'receive', 'phone', 'mobile', 'history'].map((name) =>
  fs.readFileSync(path.join(root, 'frontend', name, 'index.html'), 'utf8')
);
const scripts = [
  'drop/drop.js',
  'receive/receive.js',
  'phone/phone.js',
  'mobile/app.js',
  'history/history.js',
  'theme.js',
].map((name) => fs.readFileSync(path.join(root, 'frontend', name), 'utf8'));
const pageSource = htmlPages.join('\n') + '\n' + scripts.join('\n');

// Words that are the same in many languages, or are product/format names.
const SAME = new Set([
  'HandDrop', 'Hand', 'Drop', 'Wi-Fi', 'PDF', 'HEIC', 'iPhone', 'Android', 'ZIP', 'QR',
  'EN', 'PT', 'HD', 'OK', 'PIN', 'Access PIN', 'Send', 'Save', 'Open', 'Link', 'Receive',
]);

function staticText(html) {
  return html
    .replace(/<script[\s\S]*?<\/script[^>]*>/gi, ' ')
    .replace(/<style[\s\S]*?<\/style>/gi, ' ')
    .replace(/<!--[\s\S]*?-->/g, ' ')
    .replace(/<[^>]+>/g, '\n')
    .split('\n')
    .map((line) => line.replace(/\s+/g, ' ').trim())
    .filter((line) => line.length > 2 && /[A-Za-z]/.test(line));
}

test('the catalogue covers every language and every key', () => {
  assert.ok(codes.length >= 10, `only ${codes.length} languages generated`);
  const keys = Object.keys(PT);
  assert.ok(keys.length > 100, 'the catalogue looks empty');
  for (const [key, value] of Object.entries(PT)) {
    assert.ok(value.trim().length > 0, `empty Portuguese translation for ${key}`);
    assert.notStrictEqual(value, key, `untranslated Portuguese key ${key}`);
  }

  for (const code of codes) {
    const catalog = catalogs[code];
    assert.ok(catalog.name && catalog.name.length > 1, `${code} has no native name`);
    assert.deepStrictEqual(
      Object.keys(catalog.dict).sort(),
      keys.slice().sort(),
      `${code} does not translate exactly the Portuguese keys`
    );
    for (const [key, value] of Object.entries(catalog.dict)) {
      assert.ok(typeof value === 'string' && value.trim().length > 0, `${code}: empty ${key}`);
      if (!SAME.has(key)) {
        assert.notStrictEqual(value.trim(), key.trim(), `${code}: untranslated ${key}`);
      }
    }
    assert.strictEqual(catalog.rules.length, engine.RULES.length,
      `${code} has ${catalog.rules.length} rules, engine has ${engine.RULES.length}`);
    for (const [index, rule] of catalog.rules.entries()) {
      assert.ok(typeof rule === 'string' && rule.trim().length > 0,
        `${code}: empty rule ${index}`);
    }
    for (const noun of ['file', 'photo', 'video', 'audio', 'document', 'archive', 'try']) {
      assert.ok(catalog.nouns[noun]?.one && catalog.nouns[noun]?.other,
        `${code}: incomplete noun ${noun}`);
    }
    assert.ok(catalog.themes.dark && catalog.themes.light, `${code}: incomplete theme words`);
  }

  const selector = [...engine.languages].map((item) => item.code).sort();
  const expected = ['en', 'pt', ...codes].sort();
  assert.deepStrictEqual(selector, expected, 'selector and catalogues disagree');
});

test('every page loads the engine and the catalogue', () => {
  for (const [index, html] of htmlPages.entries()) {
    assert.match(html, /src="\/i18n\.langs\.js"/, `page ${index} misses the catalogue`);
    assert.match(html, /src="\/i18n\.js"/, `page ${index} misses the engine`);
  }
});

test('no catalogue key is orphaned', () => {
  const orphans = Object.keys(PT).filter((key) => !pageSource.includes(key));
  assert.deepStrictEqual(orphans, [], 'catalogue keys no page uses');
});

test('the sources carry no untranslated static text', () => {
  for (const html of htmlPages) {
    for (const line of staticText(html)) {
      if (SAME.has(line) || /^https?:\/\//.test(line)) continue;
      assert.ok(Object.prototype.hasOwnProperty.call(PT, line), `missing translation: ${line}`);
    }
  }
});

test('the count and name rules produce translated text', () => {
  for (const code of codes) {
    const catalog = catalogs[code];
    // Each rule sentence keeps the placeholders its grammar needs; at least
    // one of the first three must remain so a count cannot be dropped.
    for (const [index, rule] of catalog.rules.entries()) {
      if (index === 7) continue; // the fixed "One file…" sentence has no count
      assert.match(rule, /\{[123]\}/, `${code}: rule ${index} lost its placeholders`);
    }
  }
});
