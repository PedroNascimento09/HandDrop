(() => {
  'use strict';
  const $ = (name) => document.getElementById(name);
  const el = { list: $('list'), empty: $('empty'), error: $('error'), refresh: $('refresh'), pcName: $('pcName'), filter: $('filter') };
  const locale = () => (window.HandDropI18n && window.HandDropI18n.lang) || 'en';
  const dateFormat = () => new Intl.DateTimeFormat(locale() === 'pt' ? 'pt-PT' : locale(), { day: '2-digit', month: 'short', hour: '2-digit', minute: '2-digit' });
  const size = (bytes) => {
    if (!bytes) return '0 B';
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
    if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
    return `${(bytes / 1024 / 1024 / 1024).toFixed(1)} GB`;
  };
  let latest = [];
  const kind = (type, name) => {
    const t = (type || '').toLowerCase(); const n = (name || '').toLowerCase();
    if (t.startsWith('image/') || /\.(jpg|jpeg|png|gif|webp|heic|heif|avif|bmp|tiff?)$/.test(n)) return 'IMG';
    if (t.startsWith('video/') || /\.(mp4|mov|webm|mkv|avi|m4v)$/.test(n)) return 'VID';
    if (t.startsWith('audio/') || /\.(mp3|m4a|wav|flac|ogg|aac)$/.test(n)) return 'AUD';
    if (/\.(zip|rar|7z|tar|gz|tgz)$/.test(n)) return 'ZIP';
    const dot = n.lastIndexOf('.');
    return dot >= 0 && n.length - dot - 1 >= 1 && n.length - dot - 1 <= 4 ? n.slice(dot + 1).toUpperCase() : 'FILE';
  };
  const matches = (entry, query) => {
    if (!query) return true;
    const hay = [entry.name, entry.source, entry.rel, entry.type].filter(Boolean).join(' ').toLowerCase();
    return hay.includes(query);
  };

  const draw = () => {
    const all = latest;
    const query = (el.filter ? el.filter.value : '').trim().toLowerCase();
    const entries = query ? all.filter((entry) => matches(entry, query)) : all;
    el.list.textContent = '';
    el.empty.hidden = entries.length > 0;
    if (!entries.length) {
      el.empty.textContent = all.length && query
        ? 'No matches.'
        : 'Nothing yet. Files you send appear here.';
      return;
    }
    for (const entry of entries) {
      const row = document.createElement('article');
      row.className = 'row' + (entry.exists ? '' : ' missing');
      const main = document.createElement('div');
      main.className = 'main';
      const name = document.createElement('p');
      name.className = 'name';
      name.textContent = `${kind(entry.type, entry.name)} · ${entry.name}`;
      const meta = document.createElement('p');
      meta.className = 'meta';
      meta.textContent = [dateFormat().format(new Date(entry.at)), size(entry.size), entry.source || '', entry.rel || ''].filter(Boolean).join(' · ');
      main.append(name, meta);
      if (!entry.exists) {
        const gone = document.createElement('p');
        gone.className = 'gone';
        gone.textContent = 'Missing from disk';
        main.append(gone);
      }
      const state = document.createElement('span');
      state.className = 'state' + (entry.exists ? ' ok' : '');
      state.textContent = entry.exists ? 'Saved' : 'Gone';
      row.append(main, state);
      el.list.append(row);
    }
  };
  const render = (entries) => {
    latest = entries;
    draw();
  };

  if (el.filter) el.filter.addEventListener('input', draw);
  window.addEventListener('hd:lang', () => { draw(); });
  const load = async () => {
    el.error.hidden = true;
    try {
      const response = await fetch('/api/phone/history', { cache: 'no-store' });
      if (!response.ok) throw new Error();
      const body = await response.json();
      render(Array.isArray(body.entries) ? body.entries : []);
    } catch {
      el.error.textContent = 'Could not read the history. Link this phone first.';
      el.error.hidden = false;
    }
  };
  el.refresh.addEventListener('click', load);
  load();
  if ('serviceWorker' in navigator) { navigator.serviceWorker.register('/phone/sw.js', { scope: '/phone' }).catch(() => {}); }
})();
