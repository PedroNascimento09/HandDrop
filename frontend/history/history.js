(() => {
  'use strict';

  const $ = (name) => document.getElementById(name);
  const el = {
    list: $('list'),
    empty: $('empty'),
    error: $('error'),
    notice: $('notice'),
    refresh: $('refresh'),
    openFolder: $('openFolder'),
    exportBtn: $('export'),
    clear: $('clear'),
    clearConfirm: $('clearConfirm'),
    clearYes: $('clearYes'),
    clearNo: $('clearNo'),
    pcName: $('pcName'),
    filter: $('filter'),
  };

  const locale = () => (window.HandDropI18n && window.HandDropI18n.lang) || 'en';
  const dateFormat = () => new Intl.DateTimeFormat(locale() === 'pt' ? 'pt-PT' : locale(), {
    day: '2-digit', month: 'short', hour: '2-digit', minute: '2-digit',
  });
  let latest = [];
  let confirming = false;

  const say = (message) => {
    el.error.hidden = true;
    if (!el.notice) return;
    el.notice.textContent = message || '';
    el.notice.hidden = !message;
  };

  const fail = (message) => {
    if (el.notice) el.notice.hidden = true;
    el.error.textContent = message;
    el.error.hidden = false;
  };

  const size = (bytes) => {
    if (!bytes) return '0 B';
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
    if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
    return `${(bytes / 1024 / 1024 / 1024).toFixed(1)} GB`;
  };

  const kind = (type, name) => {
    const t = (type || '').toLowerCase();
    const n = (name || '').toLowerCase();
    if (t.startsWith('image/') || /\.(jpg|jpeg|png|gif|webp|heic|heif|avif|bmp|tiff?)$/.test(n)) return 'IMG';
    if (t.startsWith('video/') || /\.(mp4|mov|webm|mkv|avi|m4v)$/.test(n)) return 'VID';
    if (t.startsWith('audio/') || /\.(mp3|m4a|wav|flac|ogg|aac)$/.test(n)) return 'AUD';
    if (/\.(zip|rar|7z|tar|gz|tgz)$/.test(n)) return 'ZIP';
    const dot = n.lastIndexOf('.');
    return dot >= 0 && n.length - dot - 1 >= 1 && n.length - dot - 1 <= 4 ? n.slice(dot + 1).toUpperCase() : 'FILE';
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

  const matches = (entry, query) => {
    if (!query) return true;
    const hay = [entry.name, entry.source, entry.rel, entry.type].filter(Boolean).join(' ').toLowerCase();
    return hay.includes(query);
  };

  // The header actions know what the list can do: nothing to export or clear
  // on an empty history, and Clear steps aside while the question is open.
  const syncActions = () => {
    if (el.exportBtn) el.exportBtn.disabled = latest.length === 0;
    if (el.clear) el.clear.disabled = confirming || latest.length === 0;
  };

  const setConfirm = (on) => {
    confirming = on;
    if (el.clearConfirm) el.clearConfirm.hidden = !on;
    syncActions();
    if (on && el.clearNo) el.clearNo.focus();
  };

  const draw = () => {
    const all = latest;
    const query = (el.filter ? el.filter.value : '').trim().toLowerCase();
    const entries = query ? all.filter((entry) => matches(entry, query)) : all;
    el.list.textContent = '';
    el.empty.hidden = entries.length > 0;
    syncActions();
    if (!entries.length) {
      el.empty.textContent = all.length && query
        ? 'No matches.'
        : 'Nothing yet. Files a phone sends appear here with time, size and source.';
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
      const remove = button('Remove', 'remove');
      remove.classList.add('danger');
      actions.append(remove);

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
            fail('Could not copy the path.');
          }
          return;
        }
        if (act === 'remove') {
          try {
            const response = await fetch('/api/history/remove', {
              method: 'POST',
              headers: { 'Content-Type': 'application/json' },
              body: JSON.stringify({ path: entry.path }),
            });
            if (!response.ok) throw new Error();
            latest = latest.filter((item) => item.path !== entry.path);
            draw();
            say('Removed from history.');
          } catch {
            fail('Could not remove the entry.');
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
          fail('Could not open it. The file may have moved.');
        }
      });

      row.append(main, actions);
      el.list.append(row);
    }
  };

  const render = (entries) => {
    latest = entries;
    if (!latest.length) setConfirm(false);
    draw();
  };

  // Export is built in the page from the list already on screen: no new
  // server door and no file name in a URL. Paths stay in the JSON because
  // that is what makes the export useful back on this PC.
  const exportJSON = () => {
    if (!latest.length) return;
    const payload = {
      app: 'HandDrop',
      exportedAt: new Date().toISOString(),
      count: latest.length,
      entries: latest.map((entry) => ({
        at: entry.at,
        name: entry.name,
        rel: entry.rel || '',
        path: entry.path,
        size: entry.size,
        type: entry.type || '',
        source: entry.source || '',
        folder: entry.folder || '',
        exists: Boolean(entry.exists),
      })),
    };
    const stamp = new Date().toISOString().slice(0, 10);
    const blob = new Blob([JSON.stringify(payload, null, 2) + '\n'], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = `handdrop-history-${stamp}.json`;
    document.body.append(link);
    link.click();
    link.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
    say('Exported as JSON.');
  };

  if (el.filter) el.filter.addEventListener('input', draw);
  window.addEventListener('hd:lang', () => { draw(); });
  if (el.exportBtn) el.exportBtn.addEventListener('click', exportJSON);
  if (el.clear) el.clear.addEventListener('click', () => { say(''); setConfirm(true); });
  if (el.clearNo) el.clearNo.addEventListener('click', () => setConfirm(false));
  if (el.clearYes) {
    el.clearYes.addEventListener('click', async () => {
      try {
        const response = await fetch('/api/history/clear', { method: 'POST' });
        if (!response.ok) throw new Error();
        setConfirm(false);
        latest = [];
        draw();
        say('History cleared.');
      } catch {
        setConfirm(false);
        fail('Could not clear the history.');
      }
    });
  }

  const load = async () => {
    el.error.hidden = true;
    try {
      const response = await fetch('/api/history', { cache: 'no-store' });
      if (!response.ok) throw new Error();
      const body = await response.json();
      render(Array.isArray(body.entries) ? body.entries : []);
    } catch {
      fail('Could not read the history.');
    }
  };

  if (el.openFolder) {
    el.openFolder.addEventListener('click', async () => {
      el.error.hidden = true;
      try {
        const response = await fetch('/api/received/open', { method: 'POST' });
        if (!response.ok) throw new Error();
      } catch {
        fail('Could not open it. The file may have moved.');
      }
    });
  }
  el.refresh.addEventListener('click', () => { say(''); load(); });
  load();
})();
