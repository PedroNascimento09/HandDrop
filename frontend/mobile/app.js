(() => {
  'use strict';

  const CONCURRENCY = 2;
  const MAX_ATTEMPTS = 3;
  const MAX_MB = 32768;
  const STORAGE_NAME = 'handdrop.name';
  const STORAGE_HINT = 'handdrop.hint';

  const storage = {
    get(key) {
      try { return localStorage.getItem(key); } catch { return null; }
    },
    set(key, value) {
      try { localStorage.setItem(key, value); } catch { /* storage may be disabled */ }
    },
    remove(key) {
      try { localStorage.removeItem(key); } catch { /* storage may be disabled */ }
    },
  };

  const timeoutSignal = (milliseconds) => {
    if (typeof AbortSignal !== 'undefined' && typeof AbortSignal.timeout === 'function') {
      return AbortSignal.timeout(milliseconds);
    }
    const controller = new AbortController();
    setTimeout(() => controller.abort(), milliseconds);
    return controller.signal;
  };

  const $ = (id) => document.getElementById(id);

  const el = {
    status: $('status'),
    pcName: $('pcName'),
    deviceName: $('deviceName'),
    nameButton: $('nameButton'),
    viewSend: $('viewSend'),
    viewReceive: $('viewReceive'),
    viewDone: $('viewDone'),
    viewShare: $('viewShare'),
    viewPin: $('viewPin'),
    cameraButton: $('cameraButton'),
    libraryButton: $('libraryButton'),
    shareButton: $('shareButton'),
    fileCamera: $('fileCamera'),
    fileLibrary: $('fileLibrary'),
    queue: $('queue'),
    keepOpen: $('keepOpen'),
    doneTitle: $('doneTitle'),
    doneSub: $('doneSub'),
    moreButton: $('moreButton'),
    installCard: $('installCard'),
    installHow: $('installHow'),
    nameModal: $('nameModal'),
    nameForm: $('nameForm'),
    nameInput: $('nameInput'),
    nameClose: $('nameClose'),
    nameCancel: $('nameCancel'),
    shareAddress: $('shareAddress'),
    copyButton: $('copyButton'),
    shareDone: $('shareDone'),
    finishButton: $('finishButton'),
    pinForm: $('pinForm'),
    pinInput: $('pinInput'),
    pinError: $('pinError'),
    tabs: $('tabs'),
    tabSend: $('tabSend'),
    tabReceive: $('tabReceive'),
    toast: $('toast'),
    receiveEmpty: $('receiveEmpty'),
    receiveEmptyTitle: $('receiveEmptyTitle'),
    receiveEmptySub: $('receiveEmptySub'),
    receivePhoto: $('receivePhoto'),
    receiveActions: $('receiveActions'),
    photoCount: $('photoCount'),
    photoFrame: $('photoFrame'),
    photoPrev: $('photoPrev'),
    photoNext: $('photoNext'),
    photoDiscard: $('photoDiscard'),
    photoHintText: $('photoHintText'),
    finishOverlay: $('finishOverlay'),
    textInput: $('textInput'),
    textSend: $('textSend'),
    pasteText: $('pasteText'),
    textCount: $('textCount'),
  };

  const state = {
    token: '',
    pc: '',
    items: [],
    files: [],
    active: 0,
    retries: 0,
    counter: 0,
    paused: false,
    pauseMessage: '',
  };

  const formatSize = (bytes) => {
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
    if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
    return `${(bytes / 1024 / 1024 / 1024).toFixed(1)} GB`;
  };

  const guessDevice = () => {
    const ua = navigator.userAgent;
    if (/iPad/.test(ua)) return 'iPad';
    if (/iPhone/.test(ua)) return 'iPhone';
    if (/Android/.test(ua)) return 'Android';
    return 'Phone';
  };

  const isStandalone = () =>
    window.matchMedia('(display-mode: standalone)').matches || window.navigator.standalone === true;

  let toastTimer = null;
  const toast = (message) => {
    el.toast.textContent = message;
    el.toast.hidden = false;
    requestAnimationFrame(() => el.toast.classList.add('show'));
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => {
      el.toast.classList.remove('show');
      setTimeout(() => { el.toast.hidden = true; }, 200);
    }, 2600);
  };

  const showView = (name) => {
    el.viewSend.classList.toggle('hidden', name !== 'send');
    el.viewReceive.classList.toggle('hidden', name !== 'receive');
    el.viewDone.classList.toggle('hidden', name !== 'done');
    el.viewShare.classList.toggle('hidden', name !== 'share');
    el.viewPin.classList.toggle('hidden', name !== 'pin');
    el.tabs.classList.toggle('hidden', !state.token);
    window.scrollTo(0, 0);
  };

  const statusLabel = (label) => {
    const name = String(label || '').trim();
    return /^handdrop$/i.test(name) ? 'This PC' : name;
  };

  const setStatus = (value, label) => {
    el.status.dataset.state = value;
    if (label) el.pcName.textContent = statusLabel(label);
  };

  const deviceName = () => storage.get(STORAGE_NAME) || guessDevice();

  const saveToken = (token) => {
    state.token = token;
  };

  // The server explains a refusal now: how many tries are left, or how long
  // this phone is in its cooldown. Repeating "wrong PIN" while the door is
  // already shut only invites more guessing.
  const pinMessage = (body) => {
    if (body && body.blocked) {
      const seconds = Number(body.retry_after) || 0;
      if (seconds > 0) {
        const minutes = Math.floor(seconds / 60);
        const rest = String(seconds % 60).padStart(2, '0');
        return `Too many tries. Try again in ${minutes}:${rest}.`;
      }
      return 'Too many tries. Try again in a couple of minutes.';
    }
    const left = body && Number(body.attempts_left);
    if (left > 0) return `Wrong PIN. ${left} ${left === 1 ? 'try' : 'tries'} left.`;
    return 'Wrong PIN. Check Settings → Security on the PC.';
  };

  const requirePin = (message) => {
    saveToken('');
    el.tabs.classList.add('hidden');
    el.pinError.textContent = message || '';
    el.pinError.hidden = !message;
    showView('pin');
    el.pinInput.focus();
  };

  const json = async (url, options) => {
    const response = await fetch(url, options);
    let body = null;
    try { body = await response.json(); } catch { body = null; }
    return { status: response.status, body };
  };

  const health = async () => {
    try {
      const { status } = await json('/health', { signal: timeoutSignal(4000) });
      if (status !== 200) throw new Error();
      setStatus('online', state.pc || 'PC');
      return true;
    } catch {
      setStatus(state.token ? 'offline' : 'connecting', state.token ? 'No connection' : 'Connecting');
      return false;
    }
  };

  // Liveness is cheap but not free: a phone that keeps this tab in the
  // background should not wake the radio every six seconds for hours. The
  // timer stops while the page is hidden and slows down after a failure,
  // then returns to the fast cadence on the first good answer.
  let healthTimer = null;
  let healthFailures = 0;
  const healthDelay = () => {
    if (healthFailures <= 0) return 6000;
    return Math.min(30000, 6000 * 2 ** (healthFailures - 1));
  };
  const stopHealth = () => {
    if (healthTimer) clearTimeout(healthTimer);
    healthTimer = null;
  };
  const healthTick = async () => {
    healthTimer = null;
    if (document.hidden) return;
    const ok = await health();
    healthFailures = ok ? 0 : healthFailures + 1;
    if (document.hidden) return;
    healthTimer = setTimeout(healthTick, healthDelay());
  };
  const resumeHealth = () => {
    if (healthTimer) return;
    healthTick();
  };

  const loadFiles = async () => {
    if (!state.token) return;
    let result;
    try { result = await json('/api/files', { signal: timeoutSignal(8000) }); }
    catch { setStatus('offline', 'No connection'); return; }
    const { status, body } = result;
    if (status === 401) {
      requirePin(body && body.security ? 'Enter the Access PIN from the PC to continue.' : 'This link has expired. Scan a new QR code on the PC.');
      return;
    }
    if (status !== 200) return;
    state.files = (body.files || []).filter((file) => !discarded.has(file.id));
    renderFiles();
  };

  // The receive screen shows one photo at a time, already at the size it will
  // be saved at: the browser's own long press on the image does the saving, so
  // there is no viewer to open and nothing to come back from. Only the
  // directions that exist are drawn, and the side without an arrow keeps its
  // column so the photo never slides between pictures.
  const discarded = new Set();
  let photoIndex = 0;

  const renderCurrentPhoto = () => {
    const files = state.files;
    const file = files[photoIndex];
    if (!file) return;

    el.photoFrame.textContent = '';
    const type = (file.type || '').toLowerCase();
    if (type.startsWith('image/')) {
      const img = document.createElement('img');
      img.className = 'photoImage';
      img.src = file.preview || file.url;
      img.alt = file.name || 'File from the PC';
      img.decoding = 'async';
      el.photoFrame.append(img);
    } else if (type.startsWith('video/') || type.startsWith('audio/')) {
      // Playing it here is the clearest way to check the right file arrived.
      const media = document.createElement(type.startsWith('video/') ? 'video' : 'audio');
      media.className = 'photoMedia';
      media.controls = true;
      media.preload = 'metadata';
      media.src = file.url;
      if (media.tagName === 'VIDEO') media.playsInline = true;
      el.photoFrame.append(media);
    } else {
      const placeholder = document.createElement('div');
      placeholder.className = 'photoPlaceholder';
      const match = /\.([a-z0-9]{1,5})$/i.exec(file.name || '');
      placeholder.textContent = match ? match[1].toUpperCase() : 'FILE';
      el.photoFrame.append(placeholder);
    }

    if (el.photoHintText) {
      el.photoHintText.textContent = type.startsWith('image/')
        ? 'Press and hold the photo to save it to your gallery.'
        : type.startsWith('video/')
          ? 'Play it here, or save the original with Save.'
          : type.startsWith('audio/')
            ? 'Play it here, or save the original with Save.'
            : 'Save keeps this file; other apps open it from Files or Downloads.';
    }

    el.photoPrev.classList.toggle('isOff', photoIndex === 0);
    el.photoNext.classList.toggle('isOff', photoIndex === files.length - 1);

    const many = files.length > 1;
    el.photoCount.hidden = !many;
    el.photoCount.textContent = many ? `${photoIndex + 1} of ${files.length}` : '';
  };

  const renderFiles = () => {
    const count = state.files.length;

    el.receiveEmpty.hidden = count > 0;
    el.receivePhoto.hidden = count === 0;
    el.receiveActions.hidden = count === 0;

    if (!count) {
      photoIndex = 0;
      const cleared = discarded.size > 0;
      el.receiveEmptyTitle.textContent = cleared ? 'All caught up' : 'Nothing from the PC yet';
      el.receiveEmptySub.textContent = cleared
        ? 'Every file from this drop has been handled.'
        : 'Files the PC sends to this phone appear here, ready to save.';
      return;
    }

    if (photoIndex > count - 1) photoIndex = count - 1;
    if (photoIndex < 0) photoIndex = 0;
    renderCurrentPhoto();
  };

  const setItemState = (item, status, text, percent) => {
    if (!item.el) return;
    item.el.li.dataset.status = status;
    if (text != null) item.el.state.textContent = text;
    if (percent != null) item.el.fill.style.width = `${Math.round(percent)}%`;
  };

  const renderItem = (item) => {
    const li = document.createElement('li');
    li.className = 'item';
    li.dataset.status = 'queued';

    if (item.preview) {
      const img = document.createElement('img');
      img.className = 'thumb';
      img.alt = '';
      img.src = item.preview;
      li.append(img);
    } else {
      const placeholder = document.createElement('div');
      placeholder.className = 'thumb placeholder';
      placeholder.textContent = (item.file.type || '').startsWith('video/') ? 'VID' : 'FILE';
      li.append(placeholder);
    }

    const meta = document.createElement('div');
    meta.className = 'meta';

    const name = document.createElement('div');
    name.className = 'fname';
    name.textContent = item.file.name || 'file.bin';

    const line = document.createElement('div');
    line.className = 'fstate';
    line.textContent = `${formatSize(item.file.size)} · waiting`;

    const bar = document.createElement('div');
    bar.className = 'bar';
    const fill = document.createElement('i');
    bar.append(fill);

    meta.append(name, line, bar);

    const kill = document.createElement('button');
    kill.className = 'kill';
    kill.type = 'button';
    kill.setAttribute('aria-label', 'Cancel sending');
    kill.textContent = '✕';
    kill.addEventListener('click', () => cancelItem(item));

    li.append(meta, kill);
    item.el = { li, state: line, fill };
    el.queue.append(li);
  };

  const addFiles = (fileList) => {
    const files = Array.from(fileList || []);
    if (!files.length) return;

    if (!state.token) { requirePin(); return; }
    state.paused = false;
    state.pauseMessage = '';

    for (const file of files) {
      if (file.size > MAX_MB * 1024 * 1024) {
        toast(`"${file.name}" is ${formatSize(file.size)}. The limit is 32 GB.`);
        continue;
      }
      state.counter += 1;
      const item = {
        id: state.counter,
        file,
        attempts: 0,
        status: 'queued',
        preview: (file.type || '').startsWith('image/') ? URL.createObjectURL(file) : null,
      };
      state.items.push(item);
      renderItem(item);
    }

    showView('send');
    el.keepOpen.hidden = false;
    pump();
  };

  const cancelItem = (item) => {
    if (item.status === 'uploading' && item.xhr) {
      item.status = 'cancelled';
      item.xhr.abort();
      return;
    }
    if (item.status === 'queued') {
      item.status = 'cancelled';
      setItemState(item, 'error', 'cancelled', 0);
      revokePreview(item);
    }
  };

  const revokePreview = (item) => {
    if (!item.preview) return;
    URL.revokeObjectURL(item.preview);
    item.preview = null;
  };

  const describeError = (status) => {
    if (status === 413) return 'File too large';
    if (status === 507) return 'The PC is out of space';
    return 'Could not send';
  };

  const retry = (item) => {
    item.attempts += 1;
    if (item.attempts >= MAX_ATTEMPTS) {
      item.status = 'error';
      setItemState(item, 'error', 'Could not send. Try again.', 0);
      return;
    }
    item.status = 'retrying';
    state.retries += 1;
    setItemState(item, 'uploading', 'Trying again', 0);
    setTimeout(() => {
      state.retries -= 1;
      if (state.paused || item.status !== 'retrying') return;
      item.status = 'queued';
      pump();
    }, 1000 * 2 ** (item.attempts - 1));
  };

  // A pause is a deliberate refusal, not a network wobble. Stop the queue and
  // tell every waiting file the same thing instead of retrying a closed door.
  const pauseBatch = (body) => {
    state.paused = true;
    state.pauseMessage = body && body.error
      ? body.error
      : 'The PC paused transfers. Resume them in HandDrop Settings, then send again.';
    for (const pending of state.items) {
      if (pending.status === 'queued' || pending.status === 'retrying') {
        pending.status = 'error';
        setItemState(pending, 'error', 'Paused on the PC', 0);
      }
    }
  };

  const upload = (item) => {
    item.status = 'uploading';
    state.active += 1;
    setItemState(item, 'uploading', `${formatSize(item.file.size)} · sending`, 0);

    const xhr = new XMLHttpRequest();
    item.xhr = xhr;
    xhr.open('POST', '/api/upload');
    xhr.setRequestHeader('X-Device', encodeURIComponent(deviceName()));
    xhr.setRequestHeader('X-Filename', encodeURIComponent(item.file.name || 'file.bin'));
    xhr.setRequestHeader('Content-Type', item.file.type || 'application/octet-stream');

    xhr.upload.addEventListener('progress', (event) => {
      if (!event.lengthComputable) return;
      setItemState(item, 'uploading', `${formatSize(event.loaded)} of ${formatSize(event.total)}`,
        (event.loaded / event.total) * 100);
    });

    const finish = () => { state.active -= 1; pump(); };

    xhr.addEventListener('load', () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        item.status = 'done';
        setItemState(item, 'done', 'On the PC', 100);
        if (navigator.vibrate) navigator.vibrate(12);
      } else if (xhr.status === 409) {
        item.status = 'done';
        setItemState(item, 'done', 'Already on the PC', 100);
      } else if (xhr.status === 401) {
        item.status = 'error';
        setItemState(item, 'error', 'Code expired', 0);
        let security = false;
        try { security = Boolean(JSON.parse(xhr.responseText || '{}').security); } catch { /* keep the expiry message */ }
        requirePin(security ? 'Enter the Access PIN from the PC to continue.' : 'This link has expired. Scan a new QR code on the PC.');
      } else if (xhr.status === 413 || xhr.status === 507) {
        item.status = 'error';
        setItemState(item, 'error', describeError(xhr.status), 0);
      } else if (xhr.status === 503) {
        let body = null;
        try { body = JSON.parse(xhr.responseText || '{}'); } catch { body = null; }
        if (body && body.paused) {
          item.status = 'error';
          setItemState(item, 'error', 'Paused on the PC', 0);
          pauseBatch(body);
        } else {
          retry(item);
        }
      } else {
        retry(item);
      }
      finish();
    });

    xhr.addEventListener('error', () => { retry(item); finish(); });
    xhr.addEventListener('abort', () => {
      setItemState(item, 'error', 'cancelled', 0);
      finish();
    });

    xhr.send(item.file);
  };

  const pump = () => {
    while (state.active < CONCURRENCY) {
      const next = state.items.find((item) => item.status === 'queued');
      if (!next) break;
      upload(next);
    }

    const pending = state.items.some(
      (item) => item.status === 'queued' || item.status === 'uploading' || item.status === 'retrying'
    );
    if (!pending && state.retries === 0) settle();
  };

  const settle = () => {
    const done = state.items.filter((item) => item.status === 'done').length;
    const failed = state.items.filter((item) => item.status === 'error').length;

    el.keepOpen.hidden = true;
    for (const item of state.items) revokePreview(item);

    if (!done) {
      if (state.paused) toast(state.pauseMessage);
      else if (failed) toast('Could not send. Check that both devices are on the same Wi-Fi.');
      showView('send');
      return;
    }

    el.doneTitle.textContent = done === 1 ? 'Sent to the PC' : `${done} files sent`;
    el.doneSub.textContent = failed
      ? `Saved on the PC. ${failed} did not go through.`
      : 'Saved on the PC.';
    if (state.paused) toast(state.pauseMessage);

    showView('done');
    offerInstall();
  };

  const offerInstall = () => {
    if (isStandalone()) return;
    // Only worth suggesting once this phone has proved it can reach the PC;
    // a dead session has nothing to put on a home screen.
    if (!state.token) return;
    if (storage.get(STORAGE_HINT) === 'done') return;
    el.installHow.textContent = /iPad|iPhone|iPod/.test(navigator.userAgent)
      ? 'In Safari, tap Share, then “Add to Home Screen”. It then opens straight to the PC.'
      : 'In the browser menu, tap “Add to Home screen”. It then opens straight to the PC.';
    el.installCard.hidden = false;
    storage.set(STORAGE_HINT, 'done');
  };

  // The browser owns this tab, so a script cannot close it; a tab that the
  // page opened itself can be closed for real. In the first case the site is
  // replaced by a blank page, which leaves the browser exactly where it was
  // and takes HandDrop off the screen instead of the other way round.
  const closePage = () => {
    window.close();
    if (window.closed) return;
    setTimeout(() => {
      if (window.closed) return;
      try { window.location.replace('about:blank'); } catch { /* nothing left to try */ }
    }, 80);
  };

  const switchTab = (name) => {
    el.tabSend.classList.toggle('active', name === 'send');
    el.tabReceive.classList.toggle('active', name === 'receive');
    el.tabSend.setAttribute('aria-selected', String(name === 'send'));
    el.tabReceive.setAttribute('aria-selected', String(name === 'receive'));
    showView(name);
    if (name === 'receive') loadFiles();
  };

  const openShare = async () => {
    if (!state.token) { requirePin(); return; }
    let result;
    try { result = await json('/api/share', { signal: timeoutSignal(8000) }); }
    catch { toast('Could not reach the PC.'); return; }
    const { status, body } = result;
    if (status === 401) {
      requirePin(body && body.security ? 'Enter the Access PIN from the PC to continue.' : 'This link has expired. Scan a new QR code on the PC.');
      return;
    }
    if (status !== 200) { toast('Could not create the link.'); return; }

    const full = String(body.url || body.address || '');
    el.shareAddress.textContent = full.split('?')[0];
    el.shareAddress.dataset.full = full;
    showView('share');
  };

  const activate = async () => {
    setStatus('online', state.pc || 'PC');
    el.tabs.classList.remove('hidden');
    showView('send');
    await loadFiles();
  };

  const boot = async () => {
    const query = state.token ? `?t=${encodeURIComponent(state.token)}` : '';
    let result;
    try { result = await json(`/api/session${query}`, { signal: timeoutSignal(8000) }); }
    catch { setStatus('offline', 'No connection'); requirePin(); return; }
    const { status, body } = result;
    if (body && body.pc) {
      state.pc = body.pc;
      setStatus('online', body.pc);
    }
    if (status !== 200) { setStatus('offline', 'No connection'); requirePin(); return; }
    if (body && body.token) saveToken(body.token);
    if (!state.token) {
      requirePin(body && body.security ? 'Enter the Access PIN from the PC to continue.'
        : (query ? 'This link has expired. Scan a new QR code on the PC.' : ''));
      return;
    }
    await activate();
  };

  el.cameraButton.addEventListener('click', () => el.fileCamera.click());
  el.libraryButton.addEventListener('click', () => el.fileLibrary.click());

  const updateTextCount = () => {
    if (!el.textInput || !el.textCount) return;
    const locale = (window.HandDropI18n && window.HandDropI18n.lang) || undefined;
    const used = (el.textInput.value || '').length;
    el.textCount.textContent = `${used.toLocaleString(locale)} / ${(32000).toLocaleString(locale)}`;
    el.textCount.classList.toggle('near', used >= 30000);
  };

  const sendNote = () => {
    const text = (el.textInput.value || '').trim();
    if (!text) { el.textInput.focus(); return; }
    if (!state.token) { requirePin(); return; }
    const stamp = new Date().toISOString().replace(/[-:]/g, '').replace(/\..*$/, '').replace('T', '-');
    const file = new File([text], `note-${stamp}.txt`, { type: 'text/plain' });
    el.textInput.value = '';
    updateTextCount();
    const box = el.textInput.closest('.textBox');
    if (box) box.open = false;
    addFiles([file]);
  };

  if (el.textInput) {
    el.textInput.addEventListener('input', updateTextCount);
    el.textInput.addEventListener('keydown', (event) => {
      if (event.key === 'Enter' && (event.metaKey || event.ctrlKey)) {
        event.preventDefault();
        sendNote();
      }
    });
    updateTextCount();
  }
  if (el.pasteText && el.textInput) {
    el.pasteText.addEventListener('click', async () => {
      try {
        const text = await navigator.clipboard.readText();
        if (text) {
          el.textInput.value = text.slice(0, 32000);
          el.textInput.dispatchEvent(new Event('input'));
        }
      } catch { el.textInput.focus(); }
    });
  }
  if (el.textSend) el.textSend.addEventListener('click', sendNote);

  el.shareButton.addEventListener('click', openShare);

  const watch = (input) => {
    input.addEventListener('change', () => {
      const files = Array.from(input.files || []);
      input.value = '';
      addFiles(files);
    });
  };

  watch(el.fileCamera);
  watch(el.fileLibrary);

  el.moreButton.addEventListener('click', () => {
    for (const item of state.items) revokePreview(item);
    state.items = [];
    el.queue.textContent = '';
    showView('send');
    el.fileLibrary.click();
  });

  el.tabSend.addEventListener('click', () => switchTab('send'));
  el.tabReceive.addEventListener('click', () => switchTab('receive'));

  el.photoPrev.addEventListener('click', () => {
    if (photoIndex === 0) return;
    photoIndex -= 1;
    renderCurrentPhoto();
  });

  el.photoNext.addEventListener('click', () => {
    if (photoIndex >= state.files.length - 1) return;
    photoIndex += 1;
    renderCurrentPhoto();
  });

  // Discarding drops the photo from this phone's list only: the copy already
  // sits on the PC, so there is nothing left to download or clean up.
  el.photoDiscard.addEventListener('click', () => {
    const file = state.files[photoIndex];
    if (!file) return;
    discarded.add(file.id);
    state.files.splice(photoIndex, 1);
    if (photoIndex > state.files.length - 1) photoIndex = state.files.length - 1;
    renderFiles();
    if (state.files.length) toast('Photo discarded');
  });

  const closeName = () => {
    el.nameModal.hidden = true;
    document.body.classList.remove('modal-open');
    document.getElementById('app').inert = false;
    el.nameButton.focus();
  };

  const openName = () => {
    el.nameInput.value = deviceName();
    el.nameModal.hidden = false;
    document.body.classList.add('modal-open');
    document.getElementById('app').inert = true;
    el.nameModal.querySelector('.dialog').scrollTop = 0;
    el.nameInput.focus();
    el.nameInput.select();
  };

  el.nameButton.addEventListener('click', openName);
  el.nameClose.addEventListener('click', closeName);
  el.nameCancel.addEventListener('click', closeName);
  el.nameModal.addEventListener('click', (event) => {
    if (event.target === el.nameModal) closeName();
  });
  el.nameForm.addEventListener('submit', (event) => {
    event.preventDefault();
    const clean = el.nameInput.value.trim().slice(0, 32);
    if (!clean) {
      el.nameInput.focus();
      return;
    }
    storage.set(STORAGE_NAME, clean);
    el.deviceName.textContent = clean;
    closeName();
  });
  document.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape') return;
    if (!el.nameModal.hidden) closeName();
    else if (!el.finishOverlay.hidden) closeFinishOverlay();
  });

  el.copyButton.addEventListener('click', async () => {
    const full = el.shareAddress.dataset.full || el.shareAddress.textContent;
    try {
      await navigator.clipboard.writeText(full);
      toast('Link copied');
    } catch {
      toast('Press and hold the link to copy');
    }
  });

  el.shareDone.addEventListener('click', () => switchTab('receive'));

  el.finishButton.addEventListener('click', () => {
    el.finishOverlay.hidden = false;
    document.body.classList.add('modal-open');
    document.getElementById('app').inert = true;
  });

  const closeFinishOverlay = () => {
    el.finishOverlay.hidden = true;
    document.body.classList.remove('modal-open');
    document.getElementById('app').inert = false;
  };

  document.getElementById('finishNotNow').addEventListener('click', closeFinishOverlay);
  el.finishOverlay.addEventListener('click', (event) => {
    if (event.target === el.finishOverlay) closeFinishOverlay();
  });
  document.getElementById('finishConfirm').addEventListener('click', () => {
    closeFinishOverlay();
    closePage();
  });

  el.pinForm.addEventListener('submit', async (event) => {
    event.preventDefault();
    const pin = el.pinInput.value.replace(/\D/g, '');
    if (pin.length !== 6) {
      el.pinError.textContent = 'The PIN has six digits.';
      el.pinError.hidden = false;
      return;
    }

    const { status, body } = await json('/api/pin', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ pin }),
    });

    if (status !== 200 || !body || !body.token) {
      el.pinError.textContent = pinMessage(body);
      el.pinError.hidden = false;
      el.pinInput.classList.add('shake');
      setTimeout(() => el.pinInput.classList.remove('shake'), 320);
      el.pinInput.select();
      return;
    }

    saveToken(body.token);
    state.pc = body.pc || state.pc;
    el.pinError.hidden = true;
    el.pinInput.value = '';
    await activate();
  });

  el.pinInput.addEventListener('input', () => {
    el.pinInput.value = el.pinInput.value.replace(/\D/g, '').slice(0, 6);
  });

  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState !== 'visible') {
      stopHealth();
      return;
    }
    resumeHealth();
    if (state.items.some((item) => item.status === 'queued' || item.status === 'uploading')) pump();
  });

  window.addEventListener('online', health);
  window.addEventListener('offline', () => setStatus('offline', 'No connection'));

  const start = () => {
    el.deviceName.textContent = deviceName();
    const params = new URLSearchParams(window.location.search);
    const shared = params.get('handdrop_share_text');
    if (shared && el.textInput) {
      el.textInput.value = shared.slice(0, 32000);
      updateTextCount();
      const box = el.textInput.closest('.textBox');
      if (box) box.open = true;
    }
    const fromUrl = params.get('t');
    if (fromUrl) {
      saveToken(fromUrl);
      window.history.replaceState({}, '', window.location.pathname);
    }
    boot();
    healthTick();
  };

  start();
})();
