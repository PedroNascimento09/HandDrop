// Dev-only helper. Portuguese is the one native catalogue the web already
// carries by hand, so it is seeded from frontend/i18n.js and only the window's
// own labels are sent to the translation service.
const fs = require('fs');
const vm = require('vm');

const file = 'internal/appui/ui_langs.json';
const languages = JSON.parse(fs.readFileSync(file, 'utf8'));

const browser = {
  document: { readyState: 'loading', cookie: '', title: '', querySelector: () => null, addEventListener() {}, documentElement: {} },
  navigator: { language: 'en' },
  localStorage: { getItem: () => 'pt', setItem() {} },
  location: { search: '' },
  MutationObserver: function () { this.observe = () => {}; },
  URLSearchParams,
  console,
};
browser.window = browser;
vm.createContext(browser);
vm.runInContext(fs.readFileSync('frontend/i18n.langs.js', 'utf8'), browser);
vm.runInContext(fs.readFileSync('frontend/i18n.js', 'utf8'), browser);
const web = browser.HandDropI18n.t;

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
async function translate(text, target, attempt = 0) {
  const masked = text.replace(/HandDrop/g, '⟦HandDrop⟧');
  const url = 'https://clients5.google.com/translate_a/t?client=dict-chrome-ex'
    + `&sl=en&tl=${encodeURIComponent(target)}&q=${encodeURIComponent(masked)}`;
  try {
    const response = await fetch(url, { signal: AbortSignal.timeout(15000) });
    if (!response.ok) throw new Error(String(response.status));
    const data = await response.json();
    const out = (Array.isArray(data) ? data.join('') : String(data)).replace(/⟦HandDrop⟧/g, 'HandDrop').trim();
    if (!out) throw new Error('empty');
    return out;
  } catch (error) {
    if (attempt >= 3) throw error;
    await sleep(700 * (attempt + 1));
    return translate(text, target, attempt + 1);
  }
}

const upper = (source, out) => {
  const letters = source.replace(/[^A-Za-zÀ-ÿ]/g, '');
  return letters && letters === letters.toUpperCase() ? out.toUpperCase() : out;
};

(async () => {
  const strings = {};
  for (const key of Object.keys(languages.es.strings)) {
    if (key === 'HandDrop 0.1.3') continue;
    if (key.includes('\n')) continue;
    const reviewed = web(key);
    strings[key] = upper(key, reviewed && reviewed !== key ? reviewed : await translate(key, 'pt'));
  }

  const paragraph = web('Files land in a folder on this PC. No app on the phone, no account, nothing in the cloud.');
  const comma = paragraph.indexOf(', ');
  strings['Files land in a folder on this PC. No app on the phone,\nno account, nothing in the cloud.'] =
    comma > 0 ? paragraph.slice(0, comma + 1) + '\n' + paragraph.slice(comma + 2) : paragraph;
  const ready = web('The code is ready.');
  strings['The code is\nready.'] = ready.split(' ');
  strings['The code is\nready.'] = ready.includes(' ')
    ? ready.slice(0, ready.indexOf(' ', 3)) + '\n' + ready.slice(ready.indexOf(' ', 3) + 1)
    : ready;
  strings['START A CODE\nIN SEND OR\nRECEIVE'] = 'INICIAR UM CÓDIGO\nEM ENVIAR\nOU RECEBER';

  const overrides = {
    Received: 'Recebidos',
    Phones: 'Telemóveis',
    Address: 'Endereço',
    'WORKING…': 'A PROCESSAR…',
    'PREPARING…': 'A PREPARAR…',
    'DOWNLOADING…': 'A TRANSFERIR…',
    'UNAVAILABLE': 'INDISPONÍVEL',
    'Choosing…': 'A escolher…',
    'PHOTO': 'FOTO',
    'IMG': 'IMG',
    'PASSWORD': 'PALAVRA-PASSE',
    '1 · JOIN THIS WI-FI': '1 · LIGUE-SE A ESTE WI-FI',
    '2 · OPEN HANDDROP': '2 · ABRIR HANDDROP',
    'Local build': 'Build local',
    'Local build — updates are off.': 'Build local — atualizações desativadas.',
  };
  Object.assign(strings, overrides);

  const templates = [
    'and {1} more', '{1} {2} on this network', '{1} {2} · {3}', 'shortcut is now {1}',
    '{1} min ago', '{1} h ago', '{1} d ago', 'Sending {1} {2}…', 'Or press {1}',
  ];
  const rules = await Promise.all(templates.map((text) => translate(text, 'pt')));
  rules[7] = 'A enviar {1} {2}…';
  rules[8] = 'Ou prima {1}';

  languages.pt = {
    name: 'Português',
    strings,
    rules,
    nouns: { phone: { one: 'telemóvel', other: 'telemóveis' }, file: { one: 'ficheiro', other: 'ficheiros' } },
  };

  for (const catalog of Object.values(languages)) {
    delete catalog.strings['HandDrop 0.1.3'];
    for (const [key, value] of Object.entries(catalog.strings)) {
      catalog.strings[key] = value.replace(/⟦[^⟧]*⟧/g, 'HandDrop');
    }
  }

  // codeql[js/http-to-file-access] fixed output path for a maintainer-run generator; the content is reviewed before commit.
  fs.writeFileSync(file, JSON.stringify(languages, null, 1) + '\n');
  console.log('pt:', Object.keys(strings).length, 'strings,', rules.length, 'rules; total', Object.keys(languages).length);
})().catch((error) => { console.error(error); process.exit(1); });
