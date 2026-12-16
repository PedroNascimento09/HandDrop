(() => {
  'use strict';

  const $ = (name) => document.getElementById(name);
  const MAX_FILES = 1000;
  const el = {
    loading: $('loading'),
    unpaired: $('unpaired'),
    locked: $('locked'),
    unpairedTitle: $('unpairedTitle'),
    unpairedSub: $('unpairedSub'),
    pick: $('pick'),
    confirm: $('confirm'),
    sending: $('sending'),
    done: $('done'),
    pcName: $('pcName'),
    toPc: $('toPc'),
    days: $('days'),
    retry: $('retry'),
    choose: $('choose'),
    confirmTitle: $('confirmTitle'),
    confirmSub: $('confirmSub'),
    thumbs: $('thumbs'),
    error: $('error'),
    send: $('send'),
    more: $('more'),
    sendingSub: $('sendingSub'),
    progress: $('progress'),
    doneTitle: $('doneTitle'),
    doneSub: $('doneSub'),
    again: $('again'),
    disconnect: $('disconnect'),
    pinForm: $('pinForm'),
    pinInput: $('pinInput'),
    pinError: $('pinError'),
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
    paired: false,
    files: [],
    sending: false,
    objects: [],
    unlinkArmed: false,
    maxFiles: MAX_FILES,
    maxBytes: 0,
  };

  let unlinkTimer = null;

  const show = (name) => {
    for (const view of ['loading', 'unpaired', 'locked', 'pick', 'confirm', 'sending', 'done']) {
      el[view].hidden = view !== name;
    }
    window.scrollTo(0, 0);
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

  const clearThumbs = () => {
    for (const url of state.objects) URL.revokeObjectURL(url);
    state.objects = [];
    el.thumbs.textContent = '';
  };

  const resetFiles = () => {
    state.files = [];
    clearThumbs();
  };

  // Pictures decode to a thumbnail; videos and documents show their extension
  // instead, so one grid covers a gallery pick and a PDF alike.
  const fileKind = (file) => {
    const type = (file.type || '').toLowerCase();
    if (type.startsWith('image/') && type !== 'image/svg+xml') return 'image';
    if (type.startsWith('video/')) return 'video';
    return 'file';
  };

  const paintTile = (figure, file) => {
    if (fileKind(file) !== 'image') {
      const badge = document.createElement('span');
      badge.className = 'fileBadge';
      const match = /\.([a-z0-9]{1,5})$/i.exec(file.name || '');
      badge.textContent = fileKind(file) === 'video'
        ? 'VID'
        : (match ? match[1].toUpperCase() : 'FILE');
      figure.classList.add('file');
      figure.title = file.name || 'File';
      figure.setAttribute('aria-label', file.name || 'File');
      figure.append(badge);
      return;
    }
    const img = document.createElement('img');
    img.alt = file.name || 'Selected photo';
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
      el.thumbs.append(figure);
      paintTile(figure, file);
    }
    if (files.length > shown.length) {
      const more = document.createElement('figure');
      more.className = 'more';
      more.textContent = `+${files.length - shown.length}`;
      el.thumbs.append(more);
    }

    const total = files.reduce((sum, file) => sum + (file.size || 0), 0);
    const kinds = new Set(files.map(kindOf));
    const single = [...kinds][0] || 'file';
    const noun = kinds.size === 1 ? KIND_PLURAL[single] : 'files';
    el.confirmTitle.textContent = files.length === 1 ? `1 ${single}` : `${files.length} ${noun}`;
    el.confirmSub.textContent = `${breakdown(files)} · ${formatSize(total)} · ready to send`;
    el.send.textContent = files.length === 1 ? 'Send to PC' : `Send ${files.length} ${noun}`;
  };

  const markRetry = (reason = 'Check that both devices are on the same Wi-Fi.') => {
    el.confirmTitle.textContent = 'Try again.';
    el.confirmSub.textContent = `The files are still selected. ${reason}`;
  };

  const markPaused = () => {
    el.confirmTitle.textContent = 'Transfers paused on the PC.';
    el.confirmSub.textContent = 'The files are still selected. Resume transfers in HandDrop Settings, then tap Send.';
  };

  const openPicker = () => {
    if (state.sending || !state.paired) return;
    el.picker.click();
  };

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

  let wakeLock = null;
  const holdScreen = async () => {
    try {
      if (navigator.wakeLock && !wakeLock) wakeLock = await navigator.wakeLock.request('screen');
    } catch { /* unavailable on plain http or when the battery is low */ }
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

  const folderPaths = new WeakMap();
  const choose = (fileList) => {
    let files = Array.from(fileList || []);
    if (!files.length) return;

    // The server refuses the 1,001st part anyway. Trim here so a huge
    // selection does not travel the Wi-Fi just to be discarded, and say so
    // before the upload starts.
    let clipped = 0;
    if (files.length > state.maxFiles) {
      clipped = files.length - state.maxFiles;
      files = files.slice(0, state.maxFiles);
    }

    const total = files.reduce((sum, file) => sum + (Number(file.size) || 0), 0);
    if (state.maxBytes && total > state.maxBytes) {
      el.limitError.textContent = `That selection is ${formatLimit(total)}. One send carries up to ${formatLimit(state.maxBytes)}; choose fewer files.`;
      el.limitError.hidden = false;
      return;
    }
    el.limitError.hidden = true;

    state.files = files;
    el.error.hidden = true;
    renderThumbs();
    if (clipped) {
      el.confirmSub.textContent += ` · only the first ${state.maxFiles} fit`;
    }
    show('confirm');
    armAutoSend();
  };

  const unlinked = (title, sub) => {
    state.paired = false;
    el.disconnect.hidden = true;
    el.unpairedTitle.textContent = title || 'Link this phone to your PC';
    el.unpairedSub.textContent = sub || 'On the PC, open the Receive tab and show a QR code. Scan it once with this phone. After that, no code is needed.';
    show('unpaired');
  };

  const send = (attempt = 0) => {
    if (state.sending || !state.paired || !state.files.length) return;

    disarmAutoSend();
    holdScreen();
    state.sending = true;
    el.error.hidden = true;
    el.progress.style.width = '0%';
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
    xhr.open('POST', '/api/phone/upload');

    xhr.upload.addEventListener('progress', (event) => {
      if (!event.lengthComputable) return;
      el.progress.style.width = `${Math.round((event.loaded / event.total) * 100)}%`;
      const rate = event.timeStamp ? event.loaded / Math.max(1, (event.timeStamp - upStart) / 1000) : 0;
      const eta = rate > 0 ? Math.ceil((event.total - event.loaded) / rate) : 0;
      el.sendingSub.textContent = `${formatSize(event.loaded)} of ${formatSize(event.total)}` + (rate > 0 ? ` · ${formatSize(rate)}/s` + (eta > 1 ? ` · ~${eta}s left` : '') : '');
    });

    xhr.addEventListener('load', () => {
      state.sending = false;
      releaseScreen();

      if (xhr.status === 200) {
        let body = null;
        try { body = JSON.parse(xhr.responseText); } catch { body = null; }

        const count = body && Number(body.count) || 0;
        const already = body && Number(body.already) || 0;
        const failed = body && Number(body.failed) || 0;

        if (count > 0) {
          el.doneTitle.textContent = count === 1 ? 'Sent to the PC' : `${count} files sent`;
          el.doneSub.textContent = count === 1
            ? 'Saved on the PC.'
            : `${count} files saved on the PC.`;
          if (failed) el.doneSub.textContent += ` ${failed} did not go through.`;
          if (body && body.too_many) el.doneSub.textContent += ' Only the first 1,000 were sent.';
        } else if (already > 0) {
          el.doneTitle.textContent = 'Already saved';
          el.doneSub.textContent = already === 1
            ? 'That file is already on the PC.'
            : 'Those files are already on the PC.';
        } else {
          el.error.textContent = 'The PC did not save those files. Try again.';
          el.error.hidden = false;
          show('confirm');
          return;
        }

        resetFiles();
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

      if (xhr.status === 401) {
        let body = null;
        try { body = JSON.parse(xhr.responseText); } catch { body = null; }
        if (body && body.security) {
          resetFiles();
          el.pinError.textContent = 'Enter the Access PIN to unlock this phone.';
          el.pinError.hidden = false;
          show('locked');
          return;
        }
        resetFiles();
        unlinked(
          'This phone is no longer linked',
          'On the PC, create a receive code, then scan it with this phone again.'
        );
        return;
      }

      if (xhr.status === 400 || xhr.status === 500 || xhr.status === 507) {
        let body = null;
        try { body = JSON.parse(xhr.responseText); } catch { body = null; }
        const count = body && Number(body.count) || 0;
        if (xhr.status === 400 && count > 0) {
          el.error.textContent = count === 1
            ? 'One file reached the PC, but the transfer was interrupted. Try again for the rest.'
            : `${count} files reached the PC, but the transfer was interrupted. Try again for the rest.`;
          el.error.hidden = false;
          show('confirm');
          return;
        }
        el.error.textContent = body && body.error
          ? body.error
          : (xhr.status === 507
            ? 'The PC is out of disk space. Free some space and try again.'
            : 'The PC could not save the files. Try again.');
        el.error.hidden = false;
        markRetry();
        show('confirm');
        return;
      }

      if (xhr.status === 413) {
        let body = null;
        try { body = JSON.parse(xhr.responseText); } catch { body = null; }
        if (body && Number(body.count) > 0) {
          el.error.textContent = `${body.count} files reached the PC, but the rest were too large. Try fewer at a time.`;
          el.error.hidden = false;
          show('confirm');
          return;
        }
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
      releaseScreen();
      if (attempt < 3) {
        el.sendingSub.textContent = 'Connection lost — retrying�…';
        setTimeout(() => { if (!state.sending) send(attempt + 1); }, 1200 * (attempt + 1));
        return;
      }
      el.error.textContent = 'Could not reach the PC. Check that both devices are on the same Wi-Fi.';
      el.error.hidden = false;
      markRetry();
      show('confirm');
    });

    xhr.send(form);
  };

  const load = async () => {
    show('loading');

    let response;
    try {
      response = await fetch('/api/phone', { cache: 'no-store' });
    } catch {
      unlinked(
        'The PC is not responding',
        'Check that HandDrop is open on the PC and that this phone is on the same Wi-Fi.'
      );
      return;
    }

    if (!response.ok) {
      unlinked(
        'The PC is not responding',
        'Check that HandDrop is open on the PC and that this phone is on the same Wi-Fi.'
      );
      return;
    }

    const data = await response.json();
    state.pc = data.pc || 'your PC';
    state.paired = Boolean(data.paired);

    el.pcName.textContent = state.pc;
    el.toPc.textContent = state.pc;

    if (data.locked) {
      show('locked');
      return;
    }

    if (!state.paired) {
      unlinked();
      return;
    }

    if (data.expiresAt) {
      const days = Math.max(1, Math.round((new Date(data.expiresAt).getTime() - Date.now()) / 86400000));
      el.days.textContent = String(days);
    }
    applyLimits(data.limits);

    el.disconnect.hidden = false;
    show('pick');

    // The page exists to send: opening it should land in the gallery. The
    // big button stays as the fallback when the browser blocks this.
    setTimeout(openPicker, 400);
  };

  const disarmUnlink = () => {
    clearTimeout(unlinkTimer);
    unlinkTimer = null;
    state.unlinkArmed = false;
    el.disconnect.classList.remove('confirming');
    el.disconnect.textContent = 'Unlink this phone';
  };

  const unlink = async () => {
    if (!state.paired) return;

    if (!state.unlinkArmed) {
      state.unlinkArmed = true;
      el.disconnect.classList.add('confirming');
      el.disconnect.textContent = 'Tap again to unlink';
      unlinkTimer = setTimeout(disarmUnlink, 6000);
      return;
    }

    clearTimeout(unlinkTimer);
    el.disconnect.classList.remove('confirming');
    el.disconnect.disabled = true;
    el.disconnect.textContent = 'Unlinking…';

    try {
      const response = await fetch('/api/phone/forget', { method: 'POST' });
      if (!response.ok) throw new Error();
      state.paired = false;
      el.disconnect.hidden = true;
      disarmUnlink();
      unlinked('This phone is unlinked', 'Scan a receive code on the PC to link it again.');
    } catch {
      state.unlinkArmed = false;
      el.disconnect.disabled = false;
      el.disconnect.classList.add('confirming');
      el.disconnect.textContent = 'Could not unlink. Try again';
      unlinkTimer = setTimeout(disarmUnlink, 6000);
    }
  };

  const chooseAgain = () => {
    disarmAutoSend();
    openPicker();
  };
  el.choose.addEventListener('click', chooseAgain);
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
  el.retry.addEventListener('click', load);
  el.disconnect.addEventListener('click', unlink);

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
      const response = await fetch('/api/pin', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ pin }),
      });
      if (!response.ok) {
        el.pinError.textContent = 'Wrong PIN. Check Settings → Security on the PC.';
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
  el.again.addEventListener('click', () => {
    el.error.hidden = true;
    show('pick');
    setTimeout(openPicker, 250);
  });

  el.picker.addEventListener('change', () => {
    // Copy the selection before clearing the input; some browsers empty the
    // live FileList when the value is reset.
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

  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState !== 'visible') return;
    if (!state.paired && !state.files.length && !state.sending) load();
  });

  load();
})();

if ('serviceWorker' in navigator) { navigator.serviceWorker.register('/phone/sw.js', { scope: '/phone' }).catch(() => {}); }
