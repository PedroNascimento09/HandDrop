(() => {
  'use strict';

  const id = decodeURIComponent(
    window.location.pathname.replace(/^\/r\//, '').replace(/\/+$/, '')
  );
  const base = `/r/${encodeURIComponent(id)}`;

  const $ = (name) => document.getElementById(name);
  const MAX_FILES = 1000;
  const el = {
    loading: $('loading'),
    pick: $('pick'),
    confirm: $('confirm'),
    sending: $('sending'),
    done: $('done'),
    locked: $('locked'),
    gone: $('gone'),
    pcName: $('pcName'),
    toPc: $('toPc'),
    choose: $('choose'),
    confirmTitle: $('confirmTitle'),
    thumbs: $('thumbs'),
    error: $('error'),
    send: $('send'),
    more: $('more'),
    sendingSub: $('sendingSub'),
    progress: $('progress'),
    pauseLine: $('pauseLine'),
    doneSub: $('doneSub'),
    doneHint: $('doneHint'),
    linked: $('linked'),
    linkedTitle: $('linkedTitle'),
    goneTitle: $('goneTitle'),
    goneSub: $('goneSub'),
    goneHint: $('goneHint'),
    pinForm: $('pinForm'),
    pinInput: $('pinInput'),
    pinError: $('pinError'),
    lockedTitle: $('lockedTitle'),
    lockedSub: $('lockedSub'),
    pinAttempts: $('pinAttempts'),
    picker: $('picker'),
    folder: $('folder'),
    folderPicker: $('folderPicker'),
    camera: $('camera'),
    cameraInput: $('cameraInput'),
    autoNote: $('autoNote'),
    limits: $('limits'),
    limitError: $('limitError'),
    textInput: $('textInput'),
    textSend: $('textSend'),
    pasteText: $('pasteText'),
    textCount: $('textCount'),
  };

  const state = {
    pc: '',
    etag: '',
    pause: null,
    files: [],
    over: false,
    sending: false,
    objects: [],
    maxFiles: MAX_FILES,
    maxBytes: 0,
  };

  const show = (name) => {
    for (const view of ['loading', 'pick', 'confirm', 'sending', 'done', 'locked', 'gone']) {
      el[view].hidden = view !== name;
    }
    window.scrollTo(0, 0);
  };

  // The PC owns the drain rule. This page only renders the line it publishes,
  // so the phone and the window cannot disagree about a paused hand-off.
  const applyPause = (pause) => {
    const line = pause && pause.paused ? String(pause.line || '') : '';
    el.pauseLine.hidden = !line;
    if (el.pauseLine.textContent !== line) el.pauseLine.textContent = line;
  };

  let pauseWatching = false;
  let lastPauseRead = 0;
  let pauseReadSeq = 0;
  const readPause = async () => {
    if (!state.sending || !pauseWatching) return;
    const attempt = ++pauseReadSeq;
    try {
      const headers = state.etag ? { 'If-None-Match': state.etag } : undefined;
      const response = await fetch(`${base}/state`, { cache: 'no-store', headers });
      // A loadstart read and a progress read can overlap. The older response
      // must not put an older percentage back on screen, and a stopped upload
      // must not paint a line after its view is gone.
      if (attempt !== pauseReadSeq || !state.sending || !pauseWatching) return;
      if (response.status === 304) {
        applyPause(state.pause);
        return;
      }
      if (!response.ok) return;
      state.etag = response.headers.get('ETag') || state.etag;
      const data = await response.json();
      if (attempt !== pauseReadSeq || !state.sending || !pauseWatching) return;
      state.pause = data.pause || null;
      applyPause(state.pause);
    } catch {
      // The upload's own progress remains the primary signal.
    }
  };

  const startPauseWatch = () => {
    if (pauseWatching) return;
    pauseWatching = true;
    lastPauseRead = 0;
  };

  const stopPauseWatch = () => {
    pauseWatching = false;
    pauseReadSeq++;
    lastPauseRead = 0;
    applyPause(null);
  };

  // Upload start and progress are the phone's existing clock. Reuse them to
  // read the desktop's aggregate; there is no new polling loop or server timer.
  const maybeReadPause = () => {
    if (!pauseWatching) return;
    const now = Date.now();
    if (lastPauseRead && now - lastPauseRead < 600) return;
    lastPauseRead = now;
    readPause();
  };

  const showPIN = (attemptsLeft) => {
    el.lockedTitle.textContent = 'Enter the Access PIN';
    el.lockedSub.textContent = 'Enter the PIN set in Settings → Security on the PC. It is never shown here.';
    el.pinForm.hidden = false;
    el.pinAttempts.hidden = false;
    el.pinAttempts.textContent = Number.isFinite(Number(attemptsLeft)) && Number(attemptsLeft) > 0
      ? `${Number(attemptsLeft)} of 5 attempts left on this phone.`
      : 'Five attempts on this phone.';
    show('locked');
  };

  const blocked = () => lockOut(
    'Too many attempts on this phone',
    'Wait two minutes, then reload this page. Other phones can still use this code.'
  );

  const lockOut = (title, sub) => {
    el.lockedTitle.textContent = title;
    el.lockedSub.textContent = sub;
    el.pinForm.hidden = true;
    el.pinAttempts.hidden = true;
    el.pinError.hidden = true;
    show('locked');
  };

  const formatSize = (bytes) => {
    if (!bytes) return '';
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
    return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  };

  // The confirmation names what the phone is about to send: "1 photo ·
  // 2 documents" reads better than a bare "3 files" and matches the PC.
  const kindOf = (file) => {
    const type = (file.type || '').toLowerCase();
    if (type.startsWith('image/')) return 'photo';
    if (type.startsWith('video/')) return 'video';
    if (type.startsWith('audio/')) return 'audio';
    if (type === 'application/pdf' || type.startsWith('text/')) return 'document';
    if (/\.(zip|rar|7z|tar|gz)$/i.test(file.name || '')) return 'archive';
    if (/\.(docx?|xlsx?|pptx?|odt|ods|odp|rtf|csv|json|md)$/i.test(file.name || '')) return 'document';
    return 'file';
  };
  const KIND_PLURAL = { photo: 'photos', video: 'videos', audio: 'audio', document: 'documents', archive: 'archives', file: 'files' };
  const KIND_ORDER = ['photo', 'video', 'audio', 'document', 'archive', 'file'];
  const breakdown = (files) => {
    const counts = new Map();
    for (const file of files) {
      const kind = kindOf(file);
      counts.set(kind, (counts.get(kind) || 0) + 1);
    }
    return KIND_ORDER
      .filter((kind) => counts.get(kind))
      .map((kind) => `${counts.get(kind)} ${KIND_PLURAL[kind]}`)
      .join(' · ');
  };

  const guessDevice = () => {
    const ua = navigator.userAgent;
    if (/iPad/.test(ua)) return 'iPad';
    if (/iPhone/.test(ua)) return 'iPhone';
    if (/Android/.test(ua)) return 'Android';
    return 'Phone';
  };

  const deviceName = () => {
    try { return localStorage.getItem('handdrop.name') || guessDevice(); } catch { return guessDevice(); }
  };

  const gone = (title, sub, hint) => {
    if (state.over) return;
    state.over = true;
    clearThumbs();
    el.goneTitle.textContent = title;
    el.goneSub.textContent = sub;
    el.goneHint.textContent = hint || 'Nothing was sent.';
    show('gone');
  };

  const openPicker = () => {
    if (state.over || state.sending) return;
    el.picker.click();
  };

  const clearThumbs = () => {
    for (const url of state.objects) URL.revokeObjectURL(url);
    state.objects = [];
    el.thumbs.textContent = '';
  };

  // A tile is about 80 px wide. A phone photo is often 12 MP, and letting the
  // browser paint it into an <img> decodes and keeps a full 4000×3000 frame
  // (about 48 MB) for every tile: six of them are a quarter of a gigabyte on a
  // screen that shows six squares. Decoding once at the tile's own size keeps
  // the grid identical on screen and spends a fraction of the time and memory,
  // which is what makes a fifty-photo selection feel instant instead of heavy.
  const TILE = 256;

  // Every kind of file gets a tile. A picture is decoded at tile size; a video
  // and a document get their label instead, so a PDF, a ZIP and a MOV are told
  // apart before anything is sent.
  const fileKind = (file) => {
    const type = (file.type || '').toLowerCase();
    if (type.startsWith('image/') && type !== 'image/svg+xml') return 'image';
    if (type.startsWith('video/')) return 'video';
    return 'file';
  };

  const extensionOf = (file) => {
    const match = /\.([a-z0-9]{1,5})$/i.exec(file.name || '');
    return match ? match[1].toUpperCase() : 'FILE';
  };

  const paintBadge = (figure, file) => {
    const badge = document.createElement('span');
    badge.className = 'fileBadge';
    badge.textContent = fileKind(file) === 'video' ? 'VID' : extensionOf(file);
    figure.classList.add('file');
    figure.title = file.name || 'File';
    figure.setAttribute('aria-label', file.name || 'File');
    figure.append(badge);
  };

  const paintTile = async (figure, file) => {
    const label = file.name || 'File';
    if (fileKind(file) !== 'image') {
      paintBadge(figure, file);
      return;
    }
    if (typeof createImageBitmap === 'function') {
      try {
        const bitmap = await createImageBitmap(file, { resizeWidth: TILE, resizeQuality: 'high' });
        const canvas = document.createElement('canvas');
        canvas.width = TILE;
        canvas.height = TILE;
        const context = canvas.getContext('2d');
        const scale = Math.max(TILE / bitmap.width, TILE / bitmap.height);
        const width = bitmap.width * scale;
        const height = bitmap.height * scale;
        context.drawImage(bitmap, (TILE - width) / 2, (TILE - height) / 2, width, height);
        bitmap.close();
        canvas.setAttribute('role', 'img');
        canvas.setAttribute('aria-label', label);
        figure.append(canvas);
        return;
      } catch {
        // A browser without scaled decoding still gets the plain element.
      }
    }
    const img = document.createElement('img');
    img.alt = label;
    const url = URL.createObjectURL(file);
    // createObjectURL answers a blob: URL of this document's own bytes.
    // Refusing anything else keeps a future change from handing this element
    // a remote address it would fetch instead.
    if (!url.startsWith('blob:')) return;
    state.objects.push(url);
    img.src = url;
    figure.append(img);
  };

  const renderThumbs = () => {
    clearThumbs();

    const files = state.files;
    const shown = files.slice(0, 6);
    for (const file of shown) {
      const figure = document.createElement('figure');
      // The square is reserved before its pixels exist, so the grid and the
      // Send button never jump under the thumb.
      el.thumbs.append(figure);
      paintTile(figure, file);
    }
    if (files.length > shown.length) {
      const more = document.createElement('figure');
      more.className = 'more';
      more.textContent = `+${files.length - shown.length}`;
      el.thumbs.append(more);
    }

    const kinds = new Set(files.map(kindOf));
    const single = [...kinds][0] || 'file';
    const noun = kinds.size === 1 ? KIND_PLURAL[single] : 'files';
    el.confirmTitle.textContent = files.length === 1 ? `1 ${single}` : `${files.length} ${noun}`;
    el.send.textContent = files.length === 1 ? 'Send to PC' : `Send ${files.length} ${noun}`;

    const total = files.reduce((sum, file) => sum + (file.size || 0), 0);
    el.confirm.querySelector('.sub').textContent = `${breakdown(files)} · ${formatSize(total)} · ready`;
  };

  // Once the files are picked the page sends by itself after a short countdown:
  // picking *is* the decision. The countdown is the undo, not a second screen
  // that asks the person to confirm what they just chose.
  let autoTimer = null;
  const disarmAutoSend = () => {
    if (autoTimer) clearInterval(autoTimer);
    autoTimer = null;
    el.autoNote.hidden = true;
  };
  const armAutoSend = () => {
    disarmAutoSend();
    const files = state.files;
    const total = files.reduce((sum, file) => sum + (Number(file.size) || 0), 0);
    // A huge batch is the one case where reading the screen matters more than
    // one tap; it keeps the explicit Send button.
    if (!files.length || files.length > 20 || total > 100 * 1024 * 1024) return;
    let left = 4;
    el.autoNote.hidden = false;
    el.autoNote.textContent = `Sending in ${left}… tap Send now, or choose different files to stop.`;
    autoTimer = setInterval(() => {
      left -= 1;
      if (left <= 0) {
        disarmAutoSend();
        send();
        return;
      }
      el.autoNote.textContent = `Sending in ${left}… tap Send now, or choose different files to stop.`;
    }, 1000);
  };

  // A note travels as a .txt file through the same door as everything else, so
  // the PC's arrivals card and folder stay the single source of truth.
  const noteFile = () => {
    const text = (el.textInput.value || '').trim();
    if (!text) {
      el.textInput.focus();
      return null;
    }
    const stamp = new Date().toISOString().replace(/[-:]/g, '').replace(/\..*$/, '').replace('T', '-');
    return new File([text], `note-${stamp}.txt`, { type: 'text/plain' });
  };

  const updateTextCount = () => {
    if (!el.textInput || !el.textCount) return;
    const locale = (window.HandDropI18n && window.HandDropI18n.lang) || undefined;
    const used = (el.textInput.value || '').length;
    el.textCount.textContent = `${used.toLocaleString(locale)} / ${(32000).toLocaleString(locale)}`;
    el.textCount.classList.toggle('near', used >= 30000);
  };

  // The screen stays awake through the upload when the browser allows it; a
  // locked phone pauses the page and the transfer with it.
  let wakeLock = null;
  const holdScreen = async () => {
    try {
      if (navigator.wakeLock && !wakeLock) wakeLock = await navigator.wakeLock.request('screen');
    } catch { /* not available on plain http or when the battery is low */ }
  };
  const releaseScreen = () => {
    try { if (wakeLock) wakeLock.release(); } catch { /* already released */ }
    wakeLock = null;
  };

  const formatLimit = (bytes) => bytes >= 1024 * 1024 * 1024
    ? `${(bytes / (1024 * 1024 * 1024)).toFixed(0)} GB`
    : formatSize(bytes);
  const applyLimits = (limits) => {
    if (!limits) return;
    state.maxFiles = Number(limits.files) || state.maxFiles;
    state.maxBytes = Number(limits.bytes) || 0;
    if (el.limits && state.maxBytes) {
      el.limits.textContent = `Up to ${formatLimit(state.maxBytes)} per send · ${state.maxFiles.toLocaleString()} files`;
    }
  };

  // A folder upload uses the same endpoint and the same File objects; the
  // only extra is the relative path the browser reports for each file.
  const folderPaths = new WeakMap();
  const choose = (fileList) => {
    let files = Array.from(fileList || []);
    if (!files.length) return;

    if (state.over) {
      gone(
        'This code expired',
        'On the PC, create a new code in the Receive tab.',
        'Nothing was sent.'
      );
      return;
    }

    // The 1,000-file limit belongs to the whole batch, so trim before the
    // FormData is built instead of uploading files the PC will never keep.
    let clipped = 0;
    if (files.length > state.maxFiles) {
      clipped = files.length - state.maxFiles;
      files = files.slice(0, state.maxFiles);
    }

    // Say the byte limit before the upload, not after a 413 that already
    // carried most of the batch across the Wi-Fi.
    const total = files.reduce((sum, file) => sum + (Number(file.size) || 0), 0);
    if (state.maxBytes && total > state.maxBytes) {
      el.limitError.textContent = `That selection is ${formatLimit(total)}. One send carries up to ${formatLimit(state.maxBytes)}; choose fewer files.`;
      el.limitError.hidden = false;
      return;
    }
    el.limitError.hidden = true;

    state.files = files;
    renderThumbs();
    if (clipped) {
      el.confirm.querySelector('.sub').textContent += ` · only the first ${state.maxFiles} fit`;
    }
    el.error.hidden = true;
    show('confirm');
    armAutoSend();
  };

  const markRetry = (reason = 'Check that both devices are on the same Wi-Fi.') => {
    el.confirmTitle.textContent = 'Try again.';
    el.confirm.querySelector('.sub').textContent = `The files are still selected. ${reason}`;
  };

  const markPaused = () => {
    el.confirmTitle.textContent = 'Transfers paused on the PC.';
    el.confirm.querySelector('.sub').textContent = 'The files are still selected. Resume transfers in HandDrop Settings, then tap Send.';
  };

  const send = (attempt = 0) => {
    if (state.sending || state.over || !state.files.length) return;

    disarmAutoSend();
    holdScreen();
    state.sending = true;
    el.error.hidden = true;
    el.progress.style.width = '0%';
    startPauseWatch();
    el.sendingSub.textContent = 'Keep this page open for a moment.';
    show('sending');

    const form = new FormData();
    for (const file of state.files) {
      const rel = folderPaths.get(file);
      if (rel) form.append('path', rel);
      form.append('file', file, file.name || 'file.bin');
    }

    const upStart = performance.now();
    const xhr = new XMLHttpRequest();
    xhr.open('POST', `${base}/send`);
    xhr.setRequestHeader('X-Device', encodeURIComponent(deviceName()));
    // The PC can say how much of this batch has landed while it uploads,
    // instead of showing a paused code as if nothing were moving.
    xhr.setRequestHeader('X-Photo-Count', String(state.files.length));

    xhr.upload.addEventListener('loadstart', maybeReadPause);

    xhr.upload.addEventListener('progress', (event) => {
      maybeReadPause();
      if (!event.lengthComputable) return;
      el.progress.style.width = `${Math.round((event.loaded / event.total) * 100)}%`;
      const rate = event.timeStamp ? event.loaded / Math.max(1, (event.timeStamp - upStart) / 1000) : 0;
      const eta = rate > 0 ? Math.ceil((event.total - event.loaded) / rate) : 0;
      el.sendingSub.textContent = `${formatSize(event.loaded)} of ${formatSize(event.total)}` + (rate > 0 ? ` · ${formatSize(rate)}/s` + (eta > 1 ? ` · ~${eta}s left` : '') : '');
    });

    xhr.addEventListener('load', () => {
      state.sending = false;
      stopPauseWatch();
      releaseScreen();

      if (xhr.status === 200) {
        let body = null;
        try { body = JSON.parse(xhr.responseText); } catch { body = null; }
        const count = body && body.count ? body.count : state.files.length;

        state.over = true;
        clearThumbs();

        const failed = body && body.failed ? Number(body.failed) : 0;
        el.doneSub.textContent = (count === 1
          ? 'On the PC, choose where to save it.'
          : `On the PC, choose where to save these ${count} files.`) +
          (failed ? ` ${failed} did not go through.` : '') +
          (body && body.too_many ? ' Only the first 1,000 were sent.' : '');

        // Completing the code linked this browser to the PC. Say so, and
        // give it the stable page to put on the home screen.
        if (body && body.connected) {
          el.linkedTitle.textContent = `This phone is linked to ${state.pc}`;
          el.linked.hidden = false;
          el.doneHint.textContent = 'This code was used. Next time, open HandDrop from your home screen.';
        }

        show('done');
    if ('Notification' in window && Notification.permission === 'granted') new Notification('HandDrop: sent');
        if (navigator.vibrate) navigator.vibrate(14);
        return;
      }

      if (xhr.status === 503) {
        let body = null;
        try { body = JSON.parse(xhr.responseText); } catch { body = null; }
        if (body && body.paused) {
          el.error.textContent = body.error || "The PC paused transfers. Turn them back on in HandDrop's Settings.";
          el.error.hidden = false;
          markPaused();
          show('confirm');
          return;
        }
        if (body && body.retryable) {
          el.error.textContent = body.error || 'The PC is busy. Try again in a moment.';
          el.error.hidden = false;
          markRetry('The PC is busy; try again in a moment.');
          show('confirm');
          return;
        }
      }

      if (xhr.status === 410) {
        gone(
          'This code expired',
          'On the PC, create a new code in the Receive tab.',
          'Nothing was sent.'
        );
        return;
      }

      if (xhr.status === 401) {
        let body = null;
        try { body = JSON.parse(xhr.responseText); } catch { body = null; }
        if (body && body.security) {
          if (body.blocked) blocked();
          else showPIN(body.attempts_left);
          return;
        }
        gone(
          'This code is no longer valid',
          'On the PC, create a new code in the Receive tab.',
          'Nothing was sent.'
        );
        return;
      }

      if (xhr.status === 409) {
        gone(
          'This code was already used',
          'On the PC, create a new code in the Receive tab.',
          'Nothing new was sent.'
        );
        return;
      }

      if (xhr.status === 413) {
        let body = null;
        try { body = JSON.parse(xhr.responseText); } catch { body = null; }
        if (body && Number(body.count) > 0) {
          const count = Number(body.count) || 0;
          el.doneSub.textContent = count === 1
            ? 'The file reached the PC. The rest of the batch was too large.'
            : `${count} files reached the PC. The rest of the batch was too large.`;
          show('done');
    if ('Notification' in window && Notification.permission === 'granted') new Notification('HandDrop: sent');
          return;
        }
      }

      if (xhr.status === 400 || xhr.status === 500 || xhr.status === 507) {
        let body = null;
        try { body = JSON.parse(xhr.responseText); } catch { body = null; }
        if (body && body.retryable) {
          el.error.textContent = body.error || 'Transfer interrupted. The code is still open; try again.';
          el.error.hidden = false;
          markRetry();
          show('confirm');
          return;
        }
        if (xhr.status === 507) {
          el.error.textContent = 'The PC is out of disk space. Free some space and try again.';
        } else {
          el.error.textContent = 'The PC could not save the files. Try again.';
        }
        el.error.hidden = false;
        markRetry();
        show('confirm');
        return;
      }

      el.error.textContent = xhr.status === 413
        ? 'That batch is too large. Try fewer or smaller files.'
        : 'The PC did not respond. Check the Wi-Fi and try again.';
      el.error.hidden = false;
      markRetry();
      show('confirm');
    });

    xhr.addEventListener('error', () => {
      state.sending = false;
      stopPauseWatch();
      releaseScreen();
      // One silent retry absorbs the common Wi-Fi hiccup. The server reports
      // files it already has as duplicates, so the retry is safe.
      if (attempt < 3 && !state.over) {
        el.sendingSub.textContent = 'Connection lost — retrying�…';
        setTimeout(() => { if (!state.over) send(attempt + 1); }, 1200 * (attempt + 1));
        return;
      }
      el.error.textContent = 'Could not reach the PC. Check that both devices are on the same Wi-Fi.';
      el.error.hidden = false;
      markRetry();
      show('confirm');
    });

    xhr.addEventListener('abort', () => {
      state.sending = false;
      stopPauseWatch();
      releaseScreen();
      el.error.textContent = 'The upload was canceled. Try again.';
      el.error.hidden = false;
      markRetry();
      show('confirm');
    });

    xhr.send(form);
  };

  const load = async () => {
    let response;
    try {
      response = await fetch(`${base}/state`, { cache: 'no-store' });
    } catch {
      gone(
        'The PC is not responding',
        'Check that HandDrop is open on the PC and that this phone is on the same Wi-Fi.',
        'Nothing was sent.'
      );
      return;
    }

    if (response.status === 410 || response.status === 404) {
      gone(
        'This code expired',
        'On the PC, create a new code in the Receive tab.',
        'Nothing was sent.'
      );
      return;
    }
    if (response.status === 401) {
      const gate = await response.json().catch(() => ({}));
      if (gate.blocked) blocked();
      else showPIN(gate.attempts_left);
      return;
    }
    if (response.status === 429) {
      blocked();
      return;
    }
    if (!response.ok) {
      gone(
        'The PC is not responding',
        'Check that HandDrop is open on the PC and that this phone is on the same Wi-Fi.',
        'Nothing was sent.'
      );
      return;
    }

    state.etag = response.headers.get('ETag') || '';
    const data = await response.json();
    state.pause = data.pause || null;
    applyPause(state.pause);
    if (data.state === 'done' || data.state === 'pending') {
      gone(
        'This code was already used',
        'On the PC, create a new code in the Receive tab.',
        'Nothing new was sent.'
      );
      return;
    }

    state.pc = data.pc || 'the PC';
    el.pcName.textContent = state.pc;
    el.toPc.textContent = state.pc;
    applyLimits(data.limits);

    show('pick');

    // Browsers usually require a tap before opening a file picker. Try
    // anyway, so Android can jump straight into the gallery; the big
    // Choose button is the fallback on iOS.
    setTimeout(openPicker, 350);
  };

  const chooseAgain = () => {
    disarmAutoSend();
    openPicker();
  };
  el.choose.addEventListener('click', chooseAgain);
  // Folder picking is a progressive enhancement: where the browser cannot do
  // it the button stays hidden instead of pretending.
  const folderSupported = 'webkitdirectory' in document.createElement('input');
  if (el.folder) {
    el.folder.hidden = !folderSupported;
    el.folder.addEventListener('click', () => el.folderPicker.click());
  }
  if (el.folderPicker) {
    el.folderPicker.addEventListener('change', () => {
      const files = Array.from(el.folderPicker.files || []);
      for (const file of files) {
        const rel = file.webkitRelativePath || '';
        if (rel) folderPaths.set(file, rel);
      }
      el.folderPicker.value = '';
      choose(files);
    });
  }
  if (el.camera) el.camera.addEventListener('click', () => el.cameraInput.click());
  el.more.addEventListener('click', chooseAgain);
  el.send.addEventListener('click', () => {
    disarmAutoSend();
    send();
  });
  if (el.textInput) {
    el.textInput.addEventListener('input', updateTextCount);
    el.textInput.addEventListener('keydown', (event) => {
      if (event.key === 'Enter' && (event.metaKey || event.ctrlKey) && el.textSend) {
        event.preventDefault();
        el.textSend.click();
      }
    });
    updateTextCount();
  }
  if (el.pasteText && el.textInput) {
    el.pasteText.addEventListener('click', async () => {
      try {
        const text = await navigator.clipboard.readText();
        if (text) { el.textInput.value = text.slice(0, 32000); el.textInput.dispatchEvent(new Event('input')); }
      } catch { el.textInput.focus(); }
    });
  }
  if (el.textSend) {
    el.textSend.addEventListener('click', () => {
      const file = noteFile();
      if (!file) return;
      state.files = [file];
      el.textInput.value = '';
      updateTextCount();
      const box = el.textInput.closest('.textBox');
      if (box) box.open = false;
      el.error.hidden = true;
      renderThumbs();
      show('confirm');
      armAutoSend();
    });
  }

  el.pinForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    const pin = el.pinInput.value.replace(/\D/g, '');
    if (pin.length !== 6) {
      el.pinError.textContent = 'The PIN has six digits.';
      el.pinError.hidden = false;
      return;
    }
    el.pinError.hidden = true;
    try {
      const response = await fetch(`${base}/unlock`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ pin }),
      });
      if (response.status === 429) {
        blocked();
        return;
      }
      if (!response.ok) {
        const gate = await response.json().catch(() => ({}));
        const left = Number(gate.attempts_left);
        el.pinError.textContent = 'Wrong PIN.';
        // The counter and the error must never disagree about the same try.
        el.pinAttempts.textContent = Number.isFinite(left) && left > 0
          ? `${left} of 5 attempts left on this phone.`
          : 'Check Settings → Security on the PC.';
        el.pinError.hidden = false;
        el.pinInput.select();
        return;
      }
      el.pinInput.value = '';
      await load();
    } catch {
      el.pinError.textContent = 'Could not reach the PC. Check the Wi-Fi.';
      el.pinError.hidden = false;
    }
  });

  el.pinInput.addEventListener('input', () => {
    el.pinInput.value = el.pinInput.value.replace(/\D/g, '').slice(0, 6);
  });

  el.picker.addEventListener('change', () => {
    // Copy the selection before clearing the input; some browsers empty
    // the live FileList when the value is reset.
    const files = Array.from(el.picker.files || []);
    el.picker.value = '';
    choose(files);
  });

  if (el.cameraInput) {
    el.cameraInput.addEventListener('change', () => {
      const files = Array.from(el.cameraInput.files || []);
      el.cameraInput.value = '';
      choose(files);
    });
  }

  const announceScan = async () => {
    try {
      await fetch(`${base}/scan`, { method: 'POST' });
    } catch {
      // The state request below is the authoritative answer.
    }
  };

  (async () => {
    await announceScan();
    await load();
  })();
})();
