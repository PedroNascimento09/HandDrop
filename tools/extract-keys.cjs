// Dev-only helper: prints the catalogue keys so they can be translated in bulk.
// It is not shipped and never runs in the app.
const fs = require('fs');
const path = require('path');
const vm = require('vm');

const code = fs.readFileSync('frontend/i18n.js', 'utf8');
const sandbox = {
  window: {},
  document: {
    readyState: 'loading',
    addEventListener() {},
    documentElement: {},
    querySelector() { return null; },
    cookie: '',
    title: '',
    body: {},
  },
  navigator: { language: 'en' },
  location: { search: '' },
  localStorage: { getItem() { return null; }, setItem() {} },
  MutationObserver: class { observe() {} },
  URLSearchParams,
  console,
};
sandbox.window = sandbox;
vm.createContext(sandbox);
vm.runInContext(code, sandbox);
const PT = sandbox.HandDropI18n.PT;
fs.mkdirSync(path.join('tools', '.cache'), { recursive: true, mode: 0o700 });
const out = path.join('tools', '.cache', 'hd-keys.json');
fs.writeFileSync(out, JSON.stringify(Object.keys(PT), null, 1));
console.log(out);
console.log(Object.keys(PT).length + ' keys');
