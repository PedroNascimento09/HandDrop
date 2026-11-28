(() => {
  'use strict';

  const $ = (id) => document.getElementById(id);

  const timeoutSignal = (milliseconds) => {
    if (typeof AbortSignal !== 'undefined' && typeof AbortSignal.timeout === 'function') {
      return AbortSignal.timeout(milliseconds);
    }
    const controller = new AbortController();
    setTimeout(() => controller.abort(), milliseconds);
    return controller.signal;
  };

  const el = {
    status: $('status'),
    tabs: [$('tabSend'), $('tabReceive')],
    panes: { send: $('paneSend'), receive: $('paneReceive') },
    drop: $('drop'),
    dropTitle: $('dropTitle'),
    dropHint: $('dropHint'),
    picker: $('picker'),
    sendIdle: $('sendIdle'),
    sendReady: $('sendReady'),
    sendQrStage: $('sendQrStage'),
    sendQr: $('sendQr'),
    sendCount: $('sendCount'),
    sendScanStatus: $('sendScanStatus'),
    sendScanTitle: $('sendScanTitle'),
    sendScanText: $('sendScanText'),
    sendScanHint: $('sendScanHint'),
    sendScanAttempts: $('sendScanAttempts'),
    sendExpiry: $('sendExpiry'),
    sendReset: $('sendReset'),
    sendConnected: $('sendConnected'),
    sendConnectedText: $('sendConnectedText'),
    sendJoinQr: $('sendJoinQr'),
    sendConnectedExpiry: $('sendConnectedExpiry'),
    sendConnectedReset: $('sendConnectedReset'),
    sendKey: $('sendKey'),
    receiveButton: $('receiveButton'),
    receiveIdle: $('receiveIdle'),
    receiveReady: $('receiveReady'),
    receiveQrStage: $('receiveQrStage'),
    receivePending: $('receivePending'),
    pendingTitle: $('pendingTitle'),
    pendingLead: $('pendingLead'),
    pendingThumbs: $('pendingThumbs'),
    pendingSave: $('pendingSave'),
    pendingDiscard: $('pendingDiscard'),
    receiveQr: $('receiveQr'),
    receiveReadyText: $('receiveReadyText'),
    receiveScanStatus: $('receiveScanStatus'),
    receiveScanTitle: $('receiveScanTitle'),
    receiveScanText: $('receiveScanText'),
    receiveScanHint: $('receiveScanHint'),
    receiveScanAttempts: $('receiveScanAttempts'),
    receiveConnected: $('receiveConnected'),
    receiveConnectedText: $('receiveConnectedText'),
    receiveJoinQr: $('receiveJoinQr'),
    receiveConnectedCancel: $('receiveConnectedCancel'),
    receiveCancel: $('receiveCancel'),
    receiveStatus: $('receiveStatus'),
    receiveClock: $('receiveClock'),
    receivedList: $('receivedList'),
    receivedEmpty: $('receivedEmpty'),
    receivedMore: $('receivedMore'),
    receivedClear: $('receivedClear'),
    openFolder: $('openFolder'),
    drawerOpenFolder: $('drawerOpenFolder'),
    drawerOpenLog: $('drawerOpenLog'),
    settingsToggle: $('settingsToggle'),
    settingsClose: $('settingsClose'),
    drawer: $('drawer'),
    setVersion: $('setVersion'),
    setFolder: $('setFolder'),
    settingsFolder: $('settingsFolder'),
    setHotkey: $('setHotkey'),
    setReceiveHotkey: $('setReceiveHotkey'),
    sendHotkeyRow: $('sendHotkeyRow'),
    receiveHotkeyRow: $('receiveHotkeyRow'),
    shortcutStatus: $('shortcutStatus'),
    securityMode: $('securityMode'),
    pinSetting: $('pinSetting'),
    securityPin: $('securityPin'),
    savePin: $('savePin'),
    pinSettingHint: $('pinSettingHint'),
    pinSettingStatus: $('pinSettingStatus'),
    saveModal: $('saveModal'),
    saveClose: $('saveClose'),
    saveLead: $('saveLead'),
    folderChoice: $('folderChoice'),
    saveFolderName: $('saveFolderName'),
    saveFolderPath: $('saveFolderPath'),
    saveZip: $('saveZip'),
    saveNote: $('saveNote'),
    saveError: $('saveError'),
    saveCancel: $('saveCancel'),
    saveConfirm: $('saveConfirm'),
    pinModal: $('pinModal'),
    pinClose: $('pinClose'),
    pinForm: $('pinForm'),
    pinInput: $('pinInput'),
    pinError: $('pinError'),
    pinCancel: $('pinCancel'),
    pairCount: $('pairCount'),
    pairList: $('pairList'),
    pairEmpty: $('pairEmpty'),
    toast: $('toast'),
  };

  const dropTitleMarkup = el.dropTitle.innerHTML;

  const state = {
    address: '',
    folder: '',
    version: '',
    hotkey: 'Ctrl+Shift+V',
    receiveHotkey: 'Ctrl+Shift+R',
    pinSet: false,
    pendingEnable: false,
    folderDefault: '',
    receiveFolder: '',
    receiveZip: false,
    securityMode: false,
    received: [],
    pairs: [],
    busy: false,
    loadInFlight: false,
    receiveStarting: false,
    receivePolling: false,
    send: {
      id: '', expiresAt: null, count: 0, scanned: false, scans: 0,
      devices: 0, unlocked: false, security: false,
    },
    receive: {
      id: '', expiresAt: null, opened: false, scanned: false, scans: 0,
      devices: 0, unlocked: false, security: false,
    },
    pending: null,
    pinVerified: false,
    saveFolder: '',
    saveZip: false,
    saving: false,
    showAllReceived: false,
    etag: '',
    uploadXHR: null,
  };

  const formatSize = (bytes) => {
    if (!bytes) return '0 B';
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
    if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
    return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GB`;
  };

  const clock = (left) => {
    const total = Math.max(0, Math.ceil(left / 1000));
    return `${Math.floor(total / 60)}:${String(total % 60).padStart(2, '0')}`;
  };

  let toastTimer = null;
  const toast = (message, tone = '') => {
    el.toast.textContent = message;
    if (tone) el.toast.dataset.tone = tone;
    else delete el.toast.dataset.tone;
    el.toast.hidden = false;
    requestAnimationFrame(() => el.toast.classList.add('show'));
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => {
      el.toast.classList.remove('show');
      setTimeout(() => { el.toast.hidden = true; }, 180);
    }, 2400);
  };

  const setStatus = (value, label) => {
    el.status.dataset.state = value;
    el.status.textContent = label;
    el.status.title = label;
  };

  const activateTab = (name, updateHash = true) => {
    if (!el.panes[name]) return;

    for (const tab of el.tabs) {
      tab.setAttribute('aria-selected', String(tab.dataset.tab === name));
    }
    for (const [key, pane] of Object.entries(el.panes)) {
      pane.hidden = key !== name;
    }
    if (updateHash) {
      history.replaceState(null, '', `#${name}`);
    }
  };

  let receivedSignature = '';
  const renderReceived = () => {
    const visible = state.showAllReceived
      ? state.received.slice().reverse()
      : state.received.slice(-6).reverse();
    const signature = visible.map((file) => `${file.url || ''}|${file.name || ''}`).join('\n');
    if (signature === receivedSignature) return;
    receivedSignature = signature;

    el.receivedList.textContent = '';
    el.receivedEmpty.hidden = state.received.length > 0;
    el.receivedMore.hidden = state.received.length <= 6;
    el.receivedMore.textContent = state.showAllReceived ? 'Show recent' : 'Show all';
    el.receivedClear.hidden = state.received.length === 0;

    for (const file of visible) {
      const li = document.createElement('li');
      const link = document.createElement('a');
      link.href = file.url;
      link.target = '_blank';
      link.rel = 'noopener';

      if ((file.type || '').startsWith('image/')) {
        const img = document.createElement('img');
        img.src = file.preview || file.url;
        img.alt = file.name;
        img.loading = 'lazy';
        img.addEventListener('error', () => {
          const fallback = document.createElement('span');
          fallback.className = 'fileIcon';
          fallback.textContent = 'PHOTO';
          img.replaceWith(fallback);
        }, { once: true });
        link.append(img);
      } else {
        const icon = document.createElement('span');
        icon.className = 'fileIcon';
        icon.textContent = (file.type || '').startsWith('video/') ? 'VID' : 'FILE';
        link.append(icon);
      }

      const name = document.createElement('span');
      name.className = 'fname';
      name.textContent = file.name;
      link.append(name);
      li.append(link);
      el.receivedList.append(li);
    }
  };

  const ago = (value) => {
    const then = new Date(value).getTime();
    if (!then) return '';

    const seconds = Math.max(0, Math.round((Date.now() - then) / 1000));
    if (seconds < 60) return 'just now';
    const minutes = Math.round(seconds / 60);
    if (minutes < 60) return `${minutes} min ago`;
    const hours = Math.round(minutes / 60);
    if (hours < 24) return `${hours} h ago`;
    return `${Math.round(hours / 24)} d ago`;
  };

  let pairsSignature = '';
  const renderPairs = () => {
    const signature = state.pairs
      .map((pair) => `${pair.id || ''}|${pair.label || ''}|${pair.lastSeen || ''}`)
      .join('\n');
    if (signature === pairsSignature) return;
    pairsSignature = signature;

    el.pairList.textContent = '';
    el.pairEmpty.hidden = state.pairs.length > 0;
    el.pairCount.textContent = state.pairs.length
      ? (state.pairs.length === 1 ? '1 linked' : `${state.pairs.length} linked`)
      : 'none';

    for (const pair of state.pairs) {
      const li = document.createElement('li');

      const label = document.createElement('span');
      label.className = 'deviceLabel';
      label.textContent = pair.label || 'Phone';

      const when = document.createElement('span');
      when.className = 'deviceWhen';
      when.textContent = ago(pair.lastSeen);

      const revoke = document.createElement('button');
      revoke.className = 'mini';
      revoke.type = 'button';
      revoke.dataset.id = pair.id;
      revoke.textContent = 'Revoke';

      li.append(label, when, revoke);
      el.pairList.append(li);
    }
  };

  const applyState = (data) => {
    const previousAddress = state.address;
    state.address = data.address || '';
    state.folder = data.folder || '';
    state.version = data.version || '';
    state.hotkey = data.hotkey || 'Ctrl+Shift+V';
    state.receiveHotkey = data.receive_hotkey || 'Ctrl+Shift+R';
    state.pinSet = Boolean(data.pin_set);
    state.received = Array.isArray(data.received) ? data.received : [];
    state.pairs = Array.isArray(data.pairs) ? data.pairs : [];

    el.sendKey.textContent = state.hotkey;
    if (!hotkeyCapture) {
      el.setHotkey.textContent = state.hotkey;
      el.setReceiveHotkey.textContent = state.receiveHotkey;
    }
    state.receiveFolder = data.receive_folder || state.folder;
    el.setFolder.textContent = state.receiveFolder || '–';
    el.setFolder.title = state.receiveFolder || '';
    el.setVersion.textContent = state.version || 'dev';
    if (data.log_file) el.drawerOpenLog.title = data.log_file;
    state.folderDefault = data.folder || '';
    state.receiveZip = Boolean(data.receive_zip);
    const wasSecurityMode = state.securityMode;
    state.securityMode = Boolean(data.security_mode);
    if (state.securityMode && !wasSecurityMode) state.pinVerified = false;
    if (!state.pendingEnable && !el.securityMode.matches(':focus')) {
      el.securityMode.checked = state.securityMode;
    }
    syncSecurityPanel();

    if (previousAddress && state.address && previousAddress !== state.address) {
      // The QR contains the address as well as the token. After a Wi-Fi or
      // VPN change, redraw the live code instead of leaving the old host on
      // screen.
      if (state.send.id) {
        el.sendQr.src = `/d/${encodeURIComponent(state.send.id)}/qr.png?ts=${Date.now()}`;
      }
      if (state.receive.id) {
        el.receiveQr.src = `/api/receive/${encodeURIComponent(state.receive.id)}/qr.png?ts=${Date.now()}`;
      }
    }

    renderReceived();
    renderPairs();
  };

  const load = async () => {
    if (state.loadInFlight) return;
    state.loadInFlight = true;

    try {
      const headers = {};
      if (state.etag) headers['If-None-Match'] = state.etag;
      const response = await fetch('/api/state', {
        cache: 'no-store',
        headers,
        signal: timeoutSignal(5000),
      });
      if (response.status === 304) {
        setStatus('live', 'Ready');
        return;
      }
      if (!response.ok) throw new Error();
      const etag = response.headers.get('ETag');
      if (etag) state.etag = etag;
      applyState(await response.json());
      setStatus('live', 'Ready');
    } catch {
      setStatus('down', 'Offline');
    } finally {
      state.loadInFlight = false;
    }
  };

  let sendTimer = null;
  const stopSendTimer = () => {
    clearInterval(sendTimer);
    sendTimer = null;
  };

  const emptySend = () => ({
    id: '', expiresAt: null, count: 0, scanned: false, scans: 0,
    devices: 0, unlocked: false, security: false,
  });

  let sendStatusTimer = null;
  let sendStatusInFlight = false;

  const stopSendStatus = () => {
    clearInterval(sendStatusTimer);
    sendStatusTimer = null;
    sendStatusInFlight = false;
  };

  const resetSend = async (discardRemote = true) => {
    const id = state.send.id;
    stopSendTimer();
    stopSendStatus();
    state.send = emptySend();
    el.sendReady.hidden = true;
    el.sendIdle.hidden = false;
    el.sendQrStage.hidden = false;
    el.sendScanStatus.hidden = true;
    el.sendConnected.hidden = true;
    el.picker.value = '';

    if (discardRemote && id) {
      try {
        await fetch(`/api/drop/${encodeURIComponent(id)}`, { method: 'DELETE' });
      } catch {
        // It also dies with its five minutes.
      }
    }
  };

  const sendTick = () => {
    if (!state.send.expiresAt) return;

    const left = new Date(state.send.expiresAt).getTime() - Date.now();
    if (state.send.security && state.send.unlocked) {
      el.sendConnectedExpiry.textContent = left > 0 ? `Expires in ${clock(left)}` : '';
      return;
    }
    if (left <= 0) {
      resetSend(false);
      toast('That code expired. Choose the photos again.', 'error');
      return;
    }
    el.sendExpiry.textContent = `Expires in ${clock(left)}`;
    el.sendConnectedExpiry.textContent = `Expires in ${clock(left)}`;
  };

  const renderSendGate = () => {
    const send = state.send;
    if (!send.id) return;

    if (send.security && send.unlocked) {
      el.sendQrStage.hidden = true;
      el.sendConnected.hidden = false;
      if (el.sendJoinQr) el.sendJoinQr.src = el.sendQr.src;
      if (el.sendConnectedText) {
        const phones = Number(send.devices) || 1;
        el.sendConnectedText.textContent = phones === 1
          ? 'The photos are ready on your phone. Finish saving them there.'
          : `${phones} phones are connected. Any phone with the PIN can join.`;
      }
      if (send.expiresAt) {
        const left = new Date(send.expiresAt).getTime() - Date.now();
        el.sendConnectedExpiry.textContent = left > 0 ? `Expires in ${clock(left)}` : '';
      }
      return;
    }

    el.sendQrStage.hidden = false;
    el.sendConnected.hidden = true;
    el.sendScanStatus.hidden = !send.scanned;
    if (!send.scanned) return;

    if (send.security) {
      el.sendScanTitle.textContent = 'QR code scanned';
      el.sendScanText.textContent = 'Enter the PIN on your phone.';
      el.sendScanHint.textContent = 'Each phone gets 5 tries. Other phones can still scan this code.';
      el.sendScanHint.hidden = false;
      el.sendScanAttempts.hidden = true;
    } else {
      el.sendScanTitle.textContent = 'QR code scanned';
      el.sendScanText.textContent = 'Continue on your phone to save the photos.';
      el.sendScanHint.textContent = 'The QR stays available until it expires.';
      el.sendScanHint.hidden = false;
      el.sendScanAttempts.hidden = true;
    }
  };

  const pollSendStatus = async () => {
    const id = state.send.id;
    if (!id || sendStatusInFlight) return;
    sendStatusInFlight = true;
    try {
      const response = await fetch(`/api/drop/${encodeURIComponent(id)}/status`, {
        cache: 'no-store',
        signal: timeoutSignal(4000),
      });
      if (state.send.id !== id) return;
      if (response.status === 410) {
        resetSend(false);
        toast('That code expired. Choose the photos again.', 'error');
        return;
      }
      if (!response.ok) return;
      const data = await response.json();
      if (state.send.id !== id) return;
      state.send.scanned = Boolean(data.scanned);
      state.send.scans = Number(data.scans) || 0;
      state.send.devices = Number(data.devices) || 0;
      state.send.unlocked = Boolean(data.unlocked);
      state.send.security = Boolean(data.security);
      if (data.expiresAt) state.send.expiresAt = data.expiresAt;
      renderSendGate();
      sendTick();
    } catch {
      // The next poll repeats; a dropped packet is not fatal.
    } finally {
      sendStatusInFlight = false;
    }
  };

  const startSendStatus = () => {
    stopSendStatus();
    pollSendStatus();
    sendStatusTimer = setInterval(pollSendStatus, 1200);
  };

  const uploadDrop = (form) => new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    state.uploadXHR = xhr;
    xhr.open('POST', '/api/drop');
    xhr.upload.addEventListener('progress', (event) => {
      if (!event.lengthComputable) return;
      const pct = Math.max(4, Math.min(100, Math.round((event.loaded / event.total) * 100)));
      el.drop.style.setProperty('--upload-progress', `${pct}%`);
      el.dropHint.textContent = `${formatSize(event.loaded)} of ${formatSize(event.total)}`;
    });
    xhr.addEventListener('load', () => {
      state.uploadXHR = null;
      let body = null;
      try { body = JSON.parse(xhr.responseText); } catch { body = null; }
      resolve({ status: xhr.status, body });
    });
    xhr.addEventListener('error', () => {
      state.uploadXHR = null;
      reject(new Error('network'));
    });
    xhr.addEventListener('abort', () => {
      state.uploadXHR = null;
      reject(new Error('cancelled'));
    });
    xhr.send(form);
  });

  const sendFiles = async (fileList) => {
    const files = Array.from(fileList || []);
    if (!files.length || state.busy) return;

    state.busy = true;
    el.drop.classList.add('busy');
    el.drop.setAttribute('aria-busy', 'true');
    const previous = state.send.id;
    const form = new FormData();
    for (const file of files) form.append('file', file, file.name);
    el.dropTitle.textContent = 'Sending photos…';
    el.drop.style.setProperty('--upload-progress', '4%');
    el.dropHint.textContent = 'Preparing…';

    try {
      const result = await uploadDrop(form);
      if (result.status === 413) {
        toast('That batch is too large for one transfer. Try fewer or smaller photos.', 'error');
        return;
      }
      if (result.status < 200 || result.status >= 300) throw new Error();

      const data = result.body;
      if (!data) throw new Error();
      if (previous) {
        fetch(`/api/drop/${encodeURIComponent(previous)}`, { method: 'DELETE' }).catch(() => {});
      }

      state.send = {
        ...emptySend(),
        id: data.id,
        expiresAt: data.expiresAt,
        count: Number(data.count) || files.length,
        security: Boolean(state.securityMode),
      };

      el.sendQr.src = `${data.qr || `/d/${encodeURIComponent(data.id)}/qr.png`}?ts=${Date.now()}`;
      el.sendCount.textContent = state.send.count === 1 ? '1 photo' : `${state.send.count} photos`;
      el.sendIdle.hidden = true;
      el.sendReady.hidden = false;
      renderSendGate();
      sendTick();
      stopSendTimer();
      sendTimer = setInterval(sendTick, 1000);
      startSendStatus();
      toast(state.send.count === 1 ? 'Code ready' : `${state.send.count} photos ready`);
    } catch (error) {
      const cancelled = error?.message === 'cancelled';
      toast(cancelled ? 'Send cancelled' : 'Could not prepare those photos', cancelled ? '' : 'error');
    } finally {
      state.busy = false;
      state.uploadXHR = null;
      el.drop.classList.remove('busy');
      el.drop.removeAttribute('aria-busy');
      el.drop.style.removeProperty('--upload-progress');
      el.dropTitle.innerHTML = dropTitleMarkup;
      el.dropHint.textContent = 'or click to choose files';
      el.picker.value = '';
    }
  };

  el.drop.addEventListener('click', () => el.picker.click());
  el.drop.addEventListener('keydown', (event) => {
    if (event.key === 'Enter' || event.key === ' ') {
      event.preventDefault();
      el.picker.click();
    }
  });
  el.picker.addEventListener('change', () => sendFiles(el.picker.files));

  for (const name of ['dragenter', 'dragover']) {
    el.drop.addEventListener(name, (event) => {
      event.preventDefault();
      el.drop.classList.add('hot');
    });
  }
  for (const name of ['dragleave', 'dragend']) {
    el.drop.addEventListener(name, () => el.drop.classList.remove('hot'));
  }
  el.drop.addEventListener('drop', (event) => {
    event.preventDefault();
    el.drop.classList.remove('hot');
    sendFiles(event.dataTransfer.files);
  });
  window.addEventListener('dragover', (event) => event.preventDefault());
  window.addEventListener('drop', (event) => event.preventDefault());

  document.addEventListener('paste', (event) => {
    const files = Array.from(event.clipboardData?.items || [])
      .filter((item) => item.kind === 'file')
      .map((item) => item.getAsFile())
      .filter(Boolean);
    if (files.length) {
      event.preventDefault();
      sendFiles(files);
    }
  });

  el.sendReset.addEventListener('click', () => resetSend(true));
  el.sendConnectedReset.addEventListener('click', () => resetSend(true));

  let receivePoll = null;
  let receiveTimer = null;
  let receiveStream = null;

  const emptyReceive = () => ({
    id: '', expiresAt: null, opened: false, scanned: false, scans: 0,
    devices: 0, unlocked: false, security: false,
  });

  const stopReceiveTimers = () => {
    clearInterval(receivePoll);
    clearInterval(receiveTimer);
    receivePoll = null;
    receiveTimer = null;
    if (receiveStream) {
      receiveStream.close();
      receiveStream = null;
    }
  };

  const resetReceive = (message) => {
    stopReceiveTimers();
    state.receive = emptyReceive();
    state.pending = null;
    state.pinVerified = false;
    state.receiveStarting = false;
    state.receivePolling = false;
    el.receiveReady.hidden = true;
    el.receivePending.hidden = true;
    el.receiveQrStage.hidden = false;
    el.receiveScanStatus.hidden = true;
    el.receiveConnected.hidden = true;
    el.receiveIdle.hidden = false;
    el.receiveButton.hidden = false;
    el.receiveButton.disabled = false;
    el.receiveButton.textContent = 'Generate a code';
    el.receiveClock.textContent = '';
    el.receiveStatus.classList.remove('ok');
    if (message != null) el.receiveStatus.textContent = message;
  };

  const receiveTick = () => {
    if (!state.receive.expiresAt) return;
    const left = new Date(state.receive.expiresAt).getTime() - Date.now();
    if (left <= 0) {
      resetReceive('That code expired. Generate a new one.');
      return;
    }
    if (state.receive.security && state.receive.unlocked) {
      el.receiveClock.textContent = 'Phone connected';
      return;
    }
    if (state.receive.opened) return;
    el.receiveClock.textContent = `Expires in ${clock(left)}`;
  };

  const finishReceive = (count) => {
    stopReceiveTimers();
    state.receive = emptyReceive();
    state.pending = null;
    state.pinVerified = false;
    el.receiveReady.hidden = true;
    el.receivePending.hidden = true;
    el.receiveQrStage.hidden = false;
    el.receiveScanStatus.hidden = true;
    el.receiveConnected.hidden = true;
    el.receiveIdle.hidden = false;
    el.receiveButton.hidden = false;
    el.receiveButton.disabled = false;
    el.receiveButton.textContent = 'Receive more photos';
    el.receiveClock.textContent = '';
    el.receiveStatus.classList.add('ok');
    el.receiveStatus.textContent = count === 1 ? '1 photo received' : `${count} photos received`;
  };

  const renderReceiveGate = () => {
    const rec = state.receive;
    if (!rec.id) return;
    el.receiveReady.hidden = false;

    if (rec.security && rec.unlocked) {
      el.receiveQrStage.hidden = true;
      el.receiveConnected.hidden = false;
      if (el.receiveJoinQr) el.receiveJoinQr.src = el.receiveQr.src;
      el.receiveClock.textContent = 'Phone connected';
      return;
    }

    el.receiveQrStage.hidden = false;
    el.receiveConnected.hidden = true;
    el.receiveScanStatus.hidden = !rec.scanned;
    if (!rec.scanned) return;

    if (rec.security) {
      el.receiveScanTitle.textContent = 'QR code scanned';
      el.receiveScanText.textContent = 'Enter the PIN on your phone.';
      el.receiveScanHint.textContent = 'Each phone gets 5 tries. Other phones can still scan this code.';
      el.receiveScanHint.hidden = false;
      el.receiveScanAttempts.hidden = true;
    } else {
      el.receiveScanTitle.textContent = 'QR code scanned';
      el.receiveScanText.textContent = 'Choose photos on your phone.';
      el.receiveScanHint.textContent = 'The code stays available until it expires.';
      el.receiveScanHint.hidden = false;
      el.receiveScanAttempts.hidden = true;
    }
  };

  const renderPending = (data) => {
    const files = Array.isArray(data.files) ? data.files : [];
    const count = Number(data.count) || files.length;
    if (state.pending?.id !== data.id) state.pinVerified = false;
    state.pending = { ...data, files };
    state.receive.expiresAt = data.expiresAt || state.receive.expiresAt;
    state.receive.opened = true;
    stopReceiveTimers();

    el.pendingTitle.textContent = count === 1 ? '1 photo from your phone' : `${count} photos from your phone`;
    el.pendingLead.textContent = count === 1
      ? 'Save it where you want on this PC.'
      : 'Save them where you want on this PC.';
    el.pendingSave.textContent = count === 1 ? 'Save photo' : `Save ${count} photos`;
    el.pendingThumbs.textContent = '';

    for (const file of files.slice(0, 6)) {
      const figure = document.createElement('figure');
      if ((file.type || '').startsWith('image/') && file.preview) {
        const img = document.createElement('img');
        img.alt = file.name || 'Photo';
        img.src = file.preview;
        img.loading = 'eager';
        img.addEventListener('error', () => {
          figure.textContent = 'PHOTO';
        }, { once: true });
        figure.append(img);
      } else {
        figure.textContent = (file.type || '').startsWith('video/') ? 'VID' : 'FILE';
      }
      el.pendingThumbs.append(figure);
    }
    if (files.length > 6) {
      const more = document.createElement('figure');
      more.className = 'more';
      more.textContent = `+${files.length - 6}`;
      el.pendingThumbs.append(more);
    }

    el.receiveIdle.hidden = true;
    el.receiveReady.hidden = true;
    el.receivePending.hidden = false;
    el.receiveQrStage.hidden = false;
    el.receiveScanStatus.hidden = true;
    el.receiveConnected.hidden = true;
    el.receiveClock.textContent = '';
    el.receiveStatus.classList.remove('ok');
    el.receiveStatus.textContent = 'Waiting for you to save.';
  };

  const applyReceiveState = async (data) => {
    if (data.state === 'pending') {
      renderPending(data);
      return;
    }
    if (data.state === 'done') {
      const count = Number(data.count) || 0;
      finishReceive(count);
      toast(count === 1 ? '1 photo received' : `${count} photos received`);
      await load();
      return;
    }

    state.receive.scanned = Boolean(data.scanned);
    state.receive.scans = Number(data.scans) || 0;
    state.receive.devices = Number(data.devices) || 0;
    state.receive.unlocked = Boolean(data.unlocked);
    state.receive.security = Boolean(data.security);
    if (data.expiresAt) state.receive.expiresAt = data.expiresAt;
    if (data.opened) state.receive.opened = true;

    if (data.state === 'sending') {
      el.receiveConnectedText.textContent = 'The photos are on their way to the PC.';
    }

    if (state.receive.security && state.receive.unlocked) {
      renderReceiveGate();
      if (data.state !== 'sending') {
        const phones = Number(state.receive.devices) || 1;
        el.receiveConnectedText.textContent = phones === 1
          ? 'Choose the photos on your phone.'
          : `${phones} phones are connected. Any phone with the PIN can join.`;
      }
      el.receiveStatus.textContent = 'PIN accepted. Waiting for photos…';
      return;
    }

    renderReceiveGate();
    if (state.receive.opened) {
      el.receiveClock.textContent = 'Phone connected';
      el.receiveStatus.textContent = 'Waiting for photos…';
    } else if (state.receive.scanned && state.receive.security) {
      el.receiveStatus.textContent = 'QR scanned. Waiting for the PIN.';
    }
  };

  const pollReceive = async () => {
    if (!state.receive.id || state.receivePolling) return;
    state.receivePolling = true;

    try {
      const response = await fetch(`/api/receive/${encodeURIComponent(state.receive.id)}`, {
        signal: timeoutSignal(4000),
      });
      if (response.status === 410) {
        resetReceive('That code expired. Generate a new one.');
        return;
      }
      if (!response.ok) return;
      await applyReceiveState(await response.json());
    } catch {
      // The fallback repeats in a second; a dropped packet is not fatal.
    } finally {
      state.receivePolling = false;
    }
  };

  const startReceiveStream = () => {
    if (!state.receive.id) return;
    if (typeof EventSource !== 'function') {
      receivePoll = setInterval(pollReceive, 1200);
      return;
    }

    const source = new EventSource(`/api/receive/${encodeURIComponent(state.receive.id)}/events`);
    receiveStream = source;
    source.onopen = () => {
      // A fallback poll is unnecessary while the stream is healthy.
      clearInterval(receivePoll);
      receivePoll = null;
    };
    source.onmessage = (event) => {
      try {
        applyReceiveState(JSON.parse(event.data));
      } catch {
        // Ignore a malformed frame; the next one repeats the whole state.
      }
    };
    source.addEventListener('gone', () => {
      if (receiveStream === source) {
        source.close();
        receiveStream = null;
        resetReceive('That code expired. Generate a new one.');
      }
    });
    source.onerror = () => {
      // EventSource reconnects by itself. Also keep a slow poll as a fallback
      // for browsers or proxies that buffer or reject event streams.
      if (receiveStream === source && !receivePoll) {
        receivePoll = setInterval(pollReceive, 1500);
      }
    };
  };

  const startReceive = async () => {
    if (state.receive.id || state.receiveStarting) return;
    state.receiveStarting = true;
    el.receiveButton.disabled = true;
    el.receiveButton.textContent = 'Creating code…';

    try {
      const response = await fetch('/api/receive', {
        method: 'POST',
      });
      if (response.status === 403) {
        state.receiveStarting = false;
        el.receiveButton.disabled = false;
        el.receiveButton.textContent = 'Generate a code';
        toast('Open this page on the PC to receive photos', 'error');
        return;
      }
      if (!response.ok) {
        let detail = '';
        try { detail = (await response.json()).error || ''; } catch { detail = ''; }
        throw new Error(detail || 'Could not create a code');
      }

      const data = await response.json();
      if (data.folder) state.receiveFolder = data.folder;
      state.receiveZip = Boolean(data.zip);
      state.receive = {
        ...emptyReceive(),
        id: data.id,
        expiresAt: data.expiresAt,
        security: Boolean(state.securityMode),
      };
      state.receiveStarting = false;
      el.receiveQr.src = `/api/receive/${encodeURIComponent(data.id)}/qr.png?ts=${Date.now()}`;
      el.receiveReadyText.textContent = 'Scan with your phone to choose photos';
      el.receiveConnectedText.textContent = 'Choose the photos on your phone.';
      el.receiveIdle.hidden = true;
      el.receiveReady.hidden = false;
      el.receiveQrStage.hidden = false;
      el.receiveScanStatus.hidden = true;
      el.receiveConnected.hidden = true;
      el.receiveStatus.classList.remove('ok');
      el.receiveStatus.textContent = 'Waiting for your phone…';

      receiveTick();
      startReceiveStream();
      receiveTimer = setInterval(receiveTick, 1000);
    } catch (error) {
      state.receiveStarting = false;
      el.receiveButton.disabled = false;
      el.receiveButton.textContent = 'Generate a code';
      toast(error && error.message ? error.message : 'Could not create a code', 'error');
    }
  };

  const cancelReceive = async () => {
    const id = state.receive.id;
    resetReceive('Code cancelled.');
    if (!id) return;

    try {
      await fetch(`/api/receive/${encodeURIComponent(id)}`, { method: 'DELETE' });
    } catch {
      // It dies on its own at the five minute mark.
    }
  };

  el.receiveButton.addEventListener('click', startReceive);
  el.receiveCancel.addEventListener('click', cancelReceive);
  el.receiveConnectedCancel.addEventListener('click', cancelReceive);

  const setFeedback = (node, message, tone = '') => {
    node.textContent = message;
    node.hidden = !message;
    if (tone) node.dataset.tone = tone;
    else delete node.dataset.tone;
  };

  const syncSecurityPanel = () => {
    // The PIN exists to unlock Security mode, so its editor stays out of the
    // way until the owner asks for the protection that needs it.
    el.pinSetting.hidden = !el.securityMode.checked;
    el.pinSettingHint.textContent = state.pinSet
      ? 'PIN set. It is never shown on screen. Enter a new one to replace it; changing it unlinks remembered phones.'
      : 'No PIN set yet. Choose six digits; it is never shown on screen.';
  };

  const saveSetting = async (payload) => {
    const response = await fetch('/api/settings', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(payload),
    });
    const data = await response.json().catch(() => ({}));
    if (!response.ok) throw new Error(data.error || 'Could not save that setting');
    return data;
  };

  el.securityMode.addEventListener('change', async () => {
    const wanted = el.securityMode.checked;
    if (!wanted && !state.securityMode) {
      // Nothing reached the server yet, so this only closes a half-finished
      // attempt instead of turning the protection off.
      state.pendingEnable = false;
      syncSecurityPanel();
      setFeedback(el.pinSettingStatus, '');
      return;
    }
    if (wanted && !state.pinSet) {
      // Keep the box on: the owner asked for protection and the PIN below is
      // the missing half. Saving it turns Security mode on in one step.
      state.pendingEnable = true;
      syncSecurityPanel();
      setFeedback(el.pinSettingStatus, 'Choose six digits below to turn Security mode on.');
      el.securityPin.focus();
      return;
    }
    el.securityMode.disabled = true;
    try {
      const data = await saveSetting({ security_mode: wanted });
      state.securityMode = Boolean(data.security_mode);
      state.pinSet = Boolean(data.pin_set);
      state.pendingEnable = false;
      if (state.securityMode) state.pinVerified = false;
      el.securityMode.checked = state.securityMode;
      syncSecurityPanel();
      toast(wanted ? 'Security mode is on' : 'Security mode is off');
    } catch (error) {
      el.securityMode.checked = !wanted;
      state.securityMode = !wanted;
      state.pendingEnable = false;
      syncSecurityPanel();
      toast(error.message, 'error');
    } finally {
      el.securityMode.disabled = false;
    }
  });

  el.securityPin.addEventListener('input', () => {
    el.securityPin.value = el.securityPin.value.replace(/\D/g, '').slice(0, 6);
    setFeedback(el.pinSettingStatus, '');
  });

  el.savePin.addEventListener('click', async () => {
    const pin = el.securityPin.value.replace(/\D/g, '');
    if (pin.length !== 6) {
      setFeedback(el.pinSettingStatus, 'The PIN must be exactly six digits.', 'error');
      el.securityPin.focus();
      return;
    }

    el.savePin.disabled = true;
    el.savePin.textContent = 'Saving…';
    try {
      // A box that is already on means the owner wanted protection but had no
      // PIN for it: this save finishes the job instead of asking for a second
      // click on the same switch.
      const enableNow = el.securityMode.checked && !state.securityMode;
      const data = enableNow
        ? await saveSetting({ pin, security_mode: true })
        : await saveSetting({ pin });
      state.pinSet = Boolean(data.pin_set);
      state.securityMode = Boolean(data.security_mode);
      state.pendingEnable = false;
      state.pinVerified = false;
      el.securityMode.checked = state.securityMode;
      el.securityPin.value = '';
      setFeedback(
        el.pinSettingStatus,
        state.securityMode
          ? 'PIN saved. Security mode is on; phones will ask for it.'
          : 'PIN saved for when you turn on Security mode.',
        'ok'
      );
      syncSecurityPanel();
      toast(state.securityMode ? 'Security mode is on' : 'Access PIN saved');
    } catch (error) {
      setFeedback(el.pinSettingStatus, error.message, 'error');
    } finally {
      el.savePin.disabled = false;
      el.savePin.textContent = 'Save PIN';
    }
  });

  let hotkeyCapture = null;

  const shortcutFromEvent = (event) => {
    const modifiers = [];
    if (event.ctrlKey) modifiers.push('Ctrl');
    if (event.altKey) modifiers.push('Alt');
    if (event.shiftKey) modifiers.push('Shift');
    if (event.metaKey) modifiers.push('Win');
    if (!modifiers.length) return { error: 'Add Ctrl, Alt, Shift or Win.' };

    let key = '';
    if (/^[a-zA-Z]$/.test(event.key)) key = event.key.toUpperCase();
    else if (/^[0-9]$/.test(event.key)) key = event.key;
    else if (/^F([1-9]|1[0-2])$/.test(event.key)) key = event.key.toUpperCase();
    if (!key) return { error: 'Use a letter, a number or F1–F12.' };

    return { combo: [...modifiers, key].join('+') };
  };

  const shortcutElements = (which) => (which === 'send'
    ? { row: el.sendHotkeyRow, kbd: el.setHotkey }
    : { row: el.receiveHotkeyRow, kbd: el.setReceiveHotkey });

  const endHotkeyCapture = (restore = false) => {
    if (!hotkeyCapture) return;
    const capture = hotkeyCapture;
    hotkeyCapture = null;
    document.removeEventListener('keydown', capture.handler, true);
    capture.row.classList.remove('recording');
    capture.row.setAttribute('aria-pressed', 'false');
    if (restore) capture.kbd.textContent = capture.previous;
  };

  const saveShortcut = async (which, combo, previous) => {
    const { row, kbd } = shortcutElements(which);
    row.classList.remove('recording');
    row.setAttribute('aria-pressed', 'false');
    kbd.textContent = 'Saving…';
    setFeedback(el.shortcutStatus, '');

    try {
      const field = which === 'send' ? 'hotkey' : 'receive_hotkey';
      const data = await saveSetting({ [field]: combo });
      state.hotkey = data.hotkey || state.hotkey;
      state.receiveHotkey = data.receive_hotkey || state.receiveHotkey;
      el.sendKey.textContent = state.hotkey;
      el.setHotkey.textContent = state.hotkey;
      el.setReceiveHotkey.textContent = state.receiveHotkey;
      setFeedback(el.shortcutStatus, 'Shortcut updated.', 'ok');
      toast(which === 'send' ? 'Send shortcut updated' : 'Receive shortcut updated');
    } catch (error) {
      kbd.textContent = previous;
      setFeedback(el.shortcutStatus, error.message, 'error');
    }
  };

  const beginHotkeyCapture = (which) => {
    if (hotkeyCapture) endHotkeyCapture(true);
    const { row, kbd } = shortcutElements(which);
    const previous = kbd.textContent;
    const handler = (event) => {
      if (!hotkeyCapture) return;
      event.preventDefault();
      event.stopPropagation();
      if (event.repeat) return;

      if (event.key === 'Escape') {
        endHotkeyCapture(true);
        setFeedback(el.shortcutStatus, 'Shortcut unchanged.');
        return;
      }
      if (['Control', 'Shift', 'Alt', 'Meta'].includes(event.key)) {
        const modifiers = [];
        if (event.ctrlKey) modifiers.push('Ctrl');
        if (event.altKey) modifiers.push('Alt');
        if (event.shiftKey) modifiers.push('Shift');
        if (event.metaKey) modifiers.push('Win');
        if (modifiers.length) kbd.textContent = `${modifiers.join('+')}+…`;
        return;
      }

      const result = shortcutFromEvent(event);
      if (result.error) {
        kbd.textContent = previous;
        setFeedback(el.shortcutStatus, result.error, 'error');
        return;
      }
      const other = which === 'send' ? state.receiveHotkey : state.hotkey;
      if (result.combo.toLowerCase() === String(other).toLowerCase()) {
        kbd.textContent = previous;
        setFeedback(el.shortcutStatus, 'Send and Receive cannot use the same shortcut.', 'error');
        return;
      }

      endHotkeyCapture(false);
      saveShortcut(which, result.combo, previous);
    };

    hotkeyCapture = { which, row, kbd, previous, handler };
    row.classList.add('recording');
    row.setAttribute('aria-pressed', 'true');
    kbd.textContent = 'Press keys…';
    setFeedback(el.shortcutStatus, '');
    document.addEventListener('keydown', handler, true);
    row.focus();
  };

  el.sendHotkeyRow.addEventListener('click', () => beginHotkeyCapture('send'));
  el.receiveHotkeyRow.addEventListener('click', () => beginHotkeyCapture('receive'));

  const syncModalLock = () => {
    const open = !el.saveModal.hidden || !el.pinModal.hidden;
    document.body.classList.toggle('modal-open', open);
  };

  let modalReturnFocus = null;
  const modalOpen = () => !el.saveModal.hidden || !el.pinModal.hidden;
  const rememberModalFocus = () => {
    if (!modalOpen()) modalReturnFocus = document.activeElement;
  };
  const restoreModalFocus = () => {
    const target = modalReturnFocus;
    modalReturnFocus = null;
    if (target && document.contains(target) && typeof target.focus === 'function') target.focus();
  };

  const closeSaveModal = (force = false) => {
    if (state.saving && !force) return;
    el.saveModal.hidden = true;
    el.saveError.hidden = true;
    syncModalLock();
    restoreModalFocus();
  };

  const closePinModal = () => {
    el.pinModal.hidden = true;
    el.pinError.hidden = true;
    syncModalLock();
    restoreModalFocus();
  };

  const updateSaveSummary = () => {
    const count = Number(state.pending?.count) || state.pending?.files?.length || 0;
    const folder = state.saveFolder || state.receiveFolder || state.folderDefault || '';
    const clean = folder.replace(/[\\/]+$/, '');
    const name = clean.split(/[\\/]/).pop() || 'Default folder';
    el.saveFolderName.textContent = name;
    el.saveFolderPath.textContent = folder || 'Default folder';
    el.saveLead.textContent = count === 1
      ? 'Choose where this photo should go.'
      : `Choose where these ${count} photos should go.`;
    el.saveNote.textContent = state.saveZip
      ? 'The ZIP contains the original files, unchanged.'
      : 'The originals are not compressed or changed.';
    el.saveConfirm.textContent = count === 1 ? 'Save photo' : `Save ${count} photos`;
  };

  const openPinModal = () => {
    rememberModalFocus();
    el.pinInput.value = '';
    el.pinError.hidden = true;
    el.pinModal.hidden = false;
    syncModalLock();
    requestAnimationFrame(() => el.pinInput.focus());
  };

  const openSaveModal = () => {
    if (!state.pending || state.saving) return;
    if (state.securityMode && !state.pinVerified) {
      openPinModal();
      return;
    }
    rememberModalFocus();
    state.saveFolder = state.receiveFolder || state.folderDefault;
    state.saveZip = Boolean(state.receiveZip);
    el.saveZip.checked = state.saveZip;
    el.saveConfirm.disabled = false;
    el.saveCancel.disabled = false;
    el.folderChoice.disabled = false;
    el.saveError.hidden = true;
    updateSaveSummary();
    el.saveModal.hidden = false;
    syncModalLock();
    requestAnimationFrame(() => el.saveConfirm.focus());
  };

  const chooseFolder = async (initial) => {
    let response = await fetch('/api/folder', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ initial }),
    });
    if (response.status === 501) {
      const manual = window.prompt(
        'This system has no native folder picker. Type the full path to an existing folder:',
        initial || ''
      );
      if (!manual || !manual.trim()) return '';
      response = await fetch('/api/folder', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ path: manual.trim() }),
      });
    }
    const data = await response.json().catch(() => null);
    if (!response.ok) throw new Error(data?.error || 'Could not open the folder chooser');
    if (!data || data.cancelled) return '';
    return data.folder || '';
  };

  const chooseSaveFolder = async () => {
    if (state.saving) return;
    el.folderChoice.disabled = true;
    try {
      const folder = await chooseFolder(state.saveFolder || state.receiveFolder || '');
      if (!folder) return;
      state.saveFolder = folder;
      state.receiveFolder = folder;
      el.setFolder.textContent = state.receiveFolder;
      el.setFolder.title = state.receiveFolder;
      el.saveError.hidden = true;
      updateSaveSummary();
    } catch (error) {
      // There is always a usable destination: keep the Save button alive
      // and explain exactly what still works when the native picker cannot
      // be shown (remote desktop, locked-down Windows, unsupported system).
      const fallback = state.saveFolder || state.receiveFolder || state.folderDefault;
      el.saveError.textContent = fallback
        ? `The folder picker could not open. Photos will still be saved to ${fallback}.`
        : 'The folder picker could not open. Cancel and try again from the PC.';
      el.saveError.hidden = false;
    } finally {
      el.folderChoice.disabled = false;
    }
  };

  el.settingsFolder.addEventListener('click', async () => {
    el.settingsFolder.disabled = true;
    try {
      const folder = await chooseFolder(state.receiveFolder || state.folderDefault || '');
      if (!folder) return;
      state.receiveFolder = folder;
      el.setFolder.textContent = folder;
      el.setFolder.title = folder;
      toast('Saving folder updated');
    } catch (error) {
      toast(error?.message || 'Could not change the saving folder', 'error');
    } finally {
      el.settingsFolder.disabled = false;
    }
  });

  const savePending = async () => {
    if (!state.pending || state.saving) return;
    state.saving = true;
    el.saveError.hidden = true;
    el.saveConfirm.disabled = true;
    el.saveCancel.disabled = true;
    el.saveConfirm.textContent = 'Saving…';

    try {
      const response = await fetch(`/api/receive/${encodeURIComponent(state.receive.id)}/save`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ folder: state.saveFolder, zip: state.saveZip }),
      });
      const data = await response.json().catch(() => null);
      if (!response.ok) throw new Error(data?.error || 'Could not save those photos');

      state.saving = false;
      state.receiveFolder = data?.folder || state.receiveFolder;
      state.receiveZip = Boolean(data?.zip);
      el.setFolder.textContent = state.receiveFolder;
      el.setFolder.title = state.receiveFolder;
      closeSaveModal(true);
      const count = Number(data?.saved) || Number(data?.count) || Number(state.pending?.count) || 0;
      const duplicates = Number(data?.duplicates) || 0;
      finishReceive(count);
      if (duplicates > 0) {
        if (count === 0) {
          el.receiveStatus.textContent = 'Already on this PC';
        }
        toast(`${duplicates === 1 ? '1 photo was' : `${duplicates} photos were`} already on this PC`);
      } else {
        toast(count === 1 ? '1 photo saved' : `${count} photos saved`);
      }
      await load();
    } catch (error) {
      state.saving = false;
      el.saveConfirm.disabled = false;
      el.saveCancel.disabled = false;
      updateSaveSummary();
      el.saveError.textContent = error?.message || 'Could not save those photos';
      el.saveError.hidden = false;
    }
  };

  const discardPending = async () => {
    if (!state.pending) return;
    el.pendingSave.disabled = true;
    el.pendingDiscard.disabled = true;
    try {
      const response = await fetch(`/api/receive/${encodeURIComponent(state.receive.id)}/discard`, { method: 'POST' });
      if (!response.ok) throw new Error();
      resetReceive('Photos discarded.');
      toast('Nothing was saved');
      await load();
    } catch {
      toast('Could not discard those photos', 'error');
    } finally {
      el.pendingSave.disabled = false;
      el.pendingDiscard.disabled = false;
    }
  };

  el.pendingSave.addEventListener('click', openSaveModal);
  el.pendingDiscard.addEventListener('click', discardPending);
  el.folderChoice.addEventListener('click', chooseSaveFolder);
  el.saveZip.addEventListener('change', () => {
    state.saveZip = el.saveZip.checked;
    updateSaveSummary();
  });
  el.saveConfirm.addEventListener('click', savePending);
  el.saveCancel.addEventListener('click', () => closeSaveModal());
  el.saveClose.addEventListener('click', () => closeSaveModal());
  el.pinClose.addEventListener('click', closePinModal);
  el.pinCancel.addEventListener('click', closePinModal);
  el.saveModal.addEventListener('click', (event) => {
    if (event.target === el.saveModal) closeSaveModal();
  });
  el.pinModal.addEventListener('click', (event) => {
    if (event.target === el.pinModal) closePinModal();
  });

  el.pinInput.addEventListener('input', () => {
    el.pinInput.value = el.pinInput.value.replace(/\D/g, '').slice(0, 6);
  });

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
      const response = await fetch('/api/security/pin', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ pin }),
      });
      if (!response.ok) {
        el.pinError.textContent = 'Wrong PIN. Use the PIN set in Settings → Security.';
        el.pinError.hidden = false;
        el.pinInput.select();
        return;
      }
      state.pinVerified = true;
      closePinModal();
      openSaveModal();
    } catch {
      el.pinError.textContent = 'Could not check the PIN.';
      el.pinError.hidden = false;
    }
  });

  const openFolder = async () => {
    try {
      const response = await fetch('/api/received/open', { method: 'POST' });
      if (!response.ok) throw new Error();
    } catch {
      toast('Could not open the received folder', 'error');
    }
  };
  el.openFolder.addEventListener('click', openFolder);
  el.drawerOpenFolder.addEventListener('click', openFolder);

  const openLog = async () => {
    try {
      const response = await fetch('/api/logs/open', { method: 'POST' });
      const data = await response.json().catch(() => null);
      if (!response.ok) throw new Error(data?.error || 'Could not open the log file');
      toast('Opening handdrop.log');
    } catch (error) {
      toast(error?.message || 'Could not open the log file', 'error');
    }
  };
  el.drawerOpenLog.addEventListener('click', openLog);


  el.receivedMore.addEventListener('click', () => {
    state.showAllReceived = !state.showAllReceived;
    receivedSignature = '';
    renderReceived();
  });

  el.receivedClear.addEventListener('click', async () => {
    if (!window.confirm('Clear this history? The photo files stay in the received folder.')) return;
    try {
      const response = await fetch('/api/received/clear', { method: 'POST' });
      if (!response.ok) throw new Error();
      state.received = [];
      state.showAllReceived = false;
      state.etag = '';
      renderReceived();
      toast('Received history cleared');
    } catch {
      toast('Could not clear the history', 'error');
    }
  });

  el.pairList.addEventListener('click', async (event) => {
    const button = event.target.closest('button[data-id]');
    if (!button) return;

    try {
      const response = await fetch(`/api/pairs/${encodeURIComponent(button.dataset.id)}`, { method: 'DELETE' });
      if (!response.ok) throw new Error();
      toast('Phone unlinked');
      await load();
    } catch {
      toast('Could not unlink that phone', 'error');
    }
  });

  const closeDrawer = (restoreFocus = true) => {
    endHotkeyCapture(true);
    const wasOpen = el.drawer.classList.contains('open');
    el.drawer.classList.remove('open');
    el.drawer.setAttribute('aria-hidden', 'true');
    el.drawer.inert = true;
    el.settingsToggle.setAttribute('aria-expanded', 'false');
    if (wasOpen && restoreFocus) el.settingsToggle.focus();
  };

  document.addEventListener('keydown', (event) => {
    if (event.key === 'Tab' && modalOpen()) {
      const modal = !el.pinModal.hidden ? el.pinModal : el.saveModal;
      const focusable = Array.from(modal.querySelectorAll(
        'button:not([disabled]), [href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])'
      )).filter((node) => !node.hidden && node.getClientRects().length > 0);
      if (focusable.length) {
        const first = focusable[0];
        const last = focusable[focusable.length - 1];
        if (event.shiftKey && document.activeElement === first) {
          event.preventDefault();
          last.focus();
        } else if (!event.shiftKey && document.activeElement === last) {
          event.preventDefault();
          first.focus();
        }
      }
      return;
    }
    if (event.key !== 'Escape') return;
    if (state.uploadXHR) {
      event.preventDefault();
      state.uploadXHR.abort();
      return;
    }
    if (!el.pinModal.hidden) {
      event.preventDefault();
      closePinModal();
    } else if (!el.saveModal.hidden) {
      event.preventDefault();
      closeSaveModal();
    }
  });

  el.settingsToggle.addEventListener('click', () => {
    const open = !el.drawer.classList.contains('open');
    el.drawer.inert = !open;
    el.drawer.setAttribute('aria-hidden', String(!open));
    el.drawer.classList.toggle('open', open);
    el.settingsToggle.setAttribute('aria-expanded', String(open));
    if (!open) endHotkeyCapture(true);
    if (open) {
      requestAnimationFrame(() => el.settingsClose.focus());
    }
  });

  el.settingsClose.addEventListener('click', () => closeDrawer());

  document.addEventListener('keydown', (event) => {
    if (event.key !== 'Escape' || !el.drawer.classList.contains('open')) return;
    event.preventDefault();
    closeDrawer();
  });

  for (const tab of el.tabs) {
    tab.addEventListener('click', () => activateTab(tab.dataset.tab));
    tab.addEventListener('keydown', (event) => {
      if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight') return;
      event.preventDefault();
      const index = el.tabs.indexOf(tab);
      const next = event.key === 'ArrowRight'
        ? el.tabs[(index + 1) % el.tabs.length]
        : el.tabs[(index - 1 + el.tabs.length) % el.tabs.length];
      next.focus();
      activateTab(next.dataset.tab);
    });
  }

  window.addEventListener('hashchange', () => {
    activateTab(location.hash === '#receive' ? 'receive' : 'send', false);
  });

  let loadTimer = null;
  const pollDelay = () => {
    if (document.visibilityState !== 'visible') return 8000;
    if (state.receive.id) return 2000;
    return 4000;
  };

  const scheduleLoad = () => {
    clearTimeout(loadTimer);
    const delay = pollDelay();
    loadTimer = setTimeout(async () => {
      await load();
      scheduleLoad();
    }, delay);
  };

  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'visible') load();
    scheduleLoad();
  });

  activateTab(location.hash === '#receive' ? 'receive' : 'send', false);
  setStatus('live', 'Starting');
  load();
  scheduleLoad();

  setInterval(() => {
    if (document.visibilityState !== 'visible') return;
    fetch('/api/keepalive', { method: 'POST' }).catch(() => {});
  }, 60_000);
})();
