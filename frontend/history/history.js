(() => {
  'use strict';

  const $ = (name) => document.getElementById(name);
  const el = {
    list: $('list'),
    empty: $('empty'),
    error: $('error'),
    refresh: $('refresh'),
    pcName: $('pcName'),
  };

  const locale = () => (window.HandDropI18n && window.HandDropI18n.lang) || 'en';
  const dateFormat = () => new Intl.DateTimeFormat(locale() === 'pt' ? 'pt-PT' : locale(), {
    day: '2-digit', month: 'short', hour: '2-digit', minute: '2-digit',
  });
  let latest = [];

  const size = (bytes) => {
    if (!bytes) return '0 B';
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
    if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
    return `${(bytes / 1024 / 1024 / 1024).toFixed(1)} GB`;
  };

  const button = (label, action) => {
    const item = document.createElement('button');
    item.type = 'button';
    item.className = 'link';
    item.textContent = label;
    item.dataset.act = action;
    return item;
  };

  const copy = async (text) => {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
      return;
    }
    const area = document.createElement('textarea');
    area.value = text;
    area.style.position = 'fixed';
    area.style.opacity = '0';
    document.body.append(area);
    area.select();
    document.execCommand('copy');
    area.remove();
  };

  const render = (entries) => {
    latest = entries;
    el.list.textContent = '';
    el.empty.hidden = entries.length > 0;
    for (const entry of entries) {
      const row = document.createElement('article');
      row.className = 'row' + (entry.exists ? '' : ' missing');

      const main = document.createElement('div');
      main.className = 'main';
      const name = document.createElement('p');
      name.className = 'name';
      name.textContent = entry.name;
      const meta = document.createElement('p');
      meta.className = 'meta';
      const parts = [
        dateFormat().format(new Date(entry.at)),
        size(entry.size),
        entry.source || '',
        entry.rel || '',
      ].filter(Boolean);
      meta.textContent = parts.join(' · ');
      main.append(name, meta);
      if (!entry.exists) {
        const gone = document.createElement('p');
        gone.className = 'gone';
        gone.textContent = 'Missing from disk';
        main.append(gone);
      }

      const actions = document.createElement('div');
      actions.className = 'actions';
      if (entry.exists) {
        actions.append(
          button('Open', 'open'),
          button('Show in folder', 'reveal'),
        );
      }
      actions.append(button('Copy path', 'copy'));

      actions.addEventListener('click', async (event) => {
        const target = event.target.closest('button[data-act]');
        if (!target) return;
        const act = target.dataset.act;
        if (act === 'copy') {
          try {
            await copy(entry.path);
            target.textContent = 'Copied';
            setTimeout(() => { target.textContent = 'Copy path'; }, 1600);
          } catch {
            el.error.textContent = 'Could not copy the path.';
            el.error.hidden = false;
          }
          return;
        }
        try {
          const response = await fetch('/api/history/open', {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify({ path: entry.path, reveal: act === 'reveal' }),
          });
          if (!response.ok) throw new Error();
        } catch {
          el.error.textContent = 'Could not open it. The file may have moved.';
          el.error.hidden = false;
        }
      });

      row.append(main, actions);
      el.list.append(row);
    }
  };

  window.addEventListener('hd:lang', () => {
    if (latest.length) render(latest);
  });

  const load = async () => {
    el.error.hidden = true;
    try {
      const response = await fetch('/api/history', { cache: 'no-store' });
      if (!response.ok) throw new Error();
      const body = await response.json();
      render(Array.isArray(body.entries) ? body.entries : []);
    } catch {
      el.error.textContent = 'Could not read the history.';
      el.error.hidden = false;
    }
  };

  el.refresh.addEventListener('click', load);
  load();
})();
