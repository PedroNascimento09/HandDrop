(() => {
  'use strict';

  const id = decodeURIComponent(window.location.pathname.replace(/^\/d\//, '').replace(/\/+$/, ''));
  const base = `/d/${encodeURIComponent(id)}`;

  const $ = (name) => document.getElementById(name);
  const el = {
    loading: $('loading'),
    ask: $('ask'),
    saved: $('saved'),
    locked: $('locked'),
    gone: $('gone'),
    pcName: $('pcName'),
    fromPc: $('fromPc'),
    title: $('title'),
    sub: $('sub'),
    preview: $('preview'),
    meta: $('meta'),
    formatChoice: $('formatChoice'),
    formatZip: $('formatZip'),
    formatLoose: $('formatLoose'),
    save: $('save'),
    discard: $('discard'),
    saveHint: $('saveHint'),
    saveError: $('saveError'),
    savedTitle: $('savedTitle'),
    savedSub: $('savedSub'),
    savedPreview: $('savedPreview'),
    postSaveActions: $('postSaveActions'),
    openGallery: $('openGallery'),
    openFiles: $('openFiles'),
    openHint: $('openHint'),
    retryDownload: $('retryDownload'),
    backToAsk: $('backToAsk'),
    galleryNotice: $('galleryNotice'),
    galleryNav: $('galleryNav'),
    galleryPrev: $('galleryPrev'),
    galleryCount: $('galleryCount'),
    galleryNext: $('galleryNext'),
    downloadAll: $('downloadAll'),
    savedGuide: $('savedGuide'),
    guideTitle: $('guideTitle'),
    guideSteps: $('guideSteps'),
    savedError: $('savedError'),
    savedHint: $('savedHint'),
    goneTitle: $('goneTitle'),
    goneSub: $('goneSub'),
    pinForm: $('pinForm'),
    pinInput: $('pinInput'),
    pinError: $('pinError'),
    lockedTitle: $('lockedTitle'),
    lockedSub: $('lockedSub'),
    pinAttempts: $('pinAttempts'),
  };

  const state = {
    files: [],
    saving: false,
    over: false,
    zip: false,
    shareState: 'unavailable',
    shareFiles: null,
    shareCheck: null,
    fetchPromise: null,
    download: null,
    galleryIndex: 0,
    galleryMode: 'gallery',
    preload: null,
    completed: false,
  };

  const SHARE_MAX_FILES = 10;
  const SHARE_MAX_BYTES = 32 * 1024 * 1024;
  // 5–12 originals become a guided one-at-a-time carousel; 13+ default to
  // one ZIP with a three-step extraction guide.
  const ZIP_OVER = 12;
  // Building the archive in the browser gives us one deterministic download,
  // but a 2 GB hand-off must not be copied into JS memory first. Larger
  // batches use the server's stored zip, still a single download.
  const CLIENT_ZIP_MAX = 96 * 1024 * 1024;
  const PREVIEW_MAX_FILES = 4;
  const PREVIEW_MAX_FILE = 3 * 1024 * 1024;
  const PREVIEW_MAX_BYTES = 6 * 1024 * 1024;
  // Four 48 MP originals can exceed what a phone browser will decode at once.
  // Above this the manual gallery shows one original at a time instead of
  // loading four full-size images into the same page.
  const GALLERY_MAX_BYTES = 24 * 1024 * 1024;

  const show = (name) => {
    for (const view of ['loading', 'ask', 'saved', 'locked', 'gone']) {
      el[view].hidden = view !== name;
    }
    window.scrollTo(0, 0);
  };

  // Tell the PC that the phone page has reached its delivery point. This is a
  // page acknowledgement, not a promise that a gallery indexed the files: iOS
  // share/Photos and Android's Downloads step still belong to the OS. The
  // request is deliberately fire-and-forget so a closed PC can never block
  // the phone's save screen.
  const markDone = () => {
    if (state.completed) return;
    state.completed = true;
    fetch(`${base}/done`, { method: 'POST', keepalive: true }).catch(() => {
      // The local PC is the only listener; an expired code simply stays over.
    });
  };

  // The gallery's visible image is the first full-size original on the page.
  // Wait for that request to settle before saying the phone page is ready;
  // the gallery itself still needs the person's Save step.
  const markDoneWhenGalleryReady = () => {
    const images = [...el.savedPreview.querySelectorAll('img')];
    if (images.length === 0) {
      markDone();
      return;
    }
    let settled = false;
    const settle = () => {
      if (settled) return;
      settled = true;
      markDone();
    };
    for (const img of images) {
      if (img.complete) {
        settle();
        return;
      }
      img.addEventListener('load', settle, { once: true });
      img.addEventListener('error', settle, { once: true });
    }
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
    if (!bytes) return '0 B';
    if (bytes < 1024) return `${bytes} B`;
    if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(0)} KB`;
    return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  };

  const isImage = (file) => (file.type || '').startsWith('image/');
  const isIOS = /iPad|iPhone|iPod/.test(navigator.userAgent) ||
    (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
  const isAndroid = /Android/i.test(navigator.userAgent);
  const canOpenPhoneApp = isIOS || isAndroid;
  const totalBytes = () => state.files.reduce((sum, file) => sum + (Number(file.size) || 0), 0);

  const mimeForName = (name) => {
    const ext = String(name || '').toLowerCase().split('.').pop();
    return {
      jpg: 'image/jpeg', jpeg: 'image/jpeg', png: 'image/png', gif: 'image/gif',
      webp: 'image/webp', heic: 'image/heic', heif: 'image/heif', avif: 'image/avif',
      mp4: 'video/mp4', mov: 'video/quicktime', pdf: 'application/pdf',
      zip: 'application/zip',
    }[ext] || 'application/octet-stream';
  };

  // These open the phone's own apps from a tap. They are best-effort: Safari
  // and Chrome intentionally keep some custom schemes behind a chooser or
  // ignore them. The hint below says so instead of pretending the hand-off is
  // guaranteed.
  const showPostSave = (gallery, files) => {
    const any = canOpenPhoneApp && (gallery || files);
    el.postSaveActions.hidden = !any;
    el.openGallery.hidden = !(any && gallery);
    el.openFiles.hidden = !(any && files);
    el.openHint.hidden = !any;
    if (!any) return;
    el.openHint.textContent = gallery && files
      ? 'Opens Photos or Files. If the browser stays here, use your app switcher.'
      : gallery
        ? 'Opens Photos. If the browser stays here, switch to your gallery app.'
        : 'Opens Files in Downloads. If the browser stays here, open your file manager.';
  };

  const openGalleryApp = () => {
    if (isIOS) {
      window.location.href = 'photos-redirect://';
      return;
    }
    if (isAndroid) {
      const fallback = encodeURIComponent(window.location.href);
      window.location.href = `intent://media/internal/images/media#Intent;scheme=content;action=android.intent.action.VIEW;type=image/*;S.browser_fallback_url=${fallback};end`;
    }
  };

  const openFilesApp = (name = '') => {
    if (isIOS) {
      // Files has no public per-file URL. This opens the app at its last
      // location; the hint points at Downloads when the file is not visible.
      window.location.href = 'shareddocuments://';
      return;
    }
    if (!isAndroid) return;
    const fallback = encodeURIComponent(window.location.href);
    const type = name
      ? encodeURIComponent(mimeForName(name))
      : encodeURIComponent('vnd.android.document/directory');
    const doc = name
      ? `primary%3ADownload%2F${encodeURIComponent(name)}`
      : 'primary%3ADownload';
    window.location.href = `intent://com.android.externalstorage.documents/document/${doc}#Intent;scheme=content;action=android.intent.action.VIEW;type=${type};S.browser_fallback_url=${fallback};end`;
  };
  const imagesOnly = () => state.files.every(isImage);
  // HEIC is converted on the PC to a full-resolution JPEG: phones cannot
  // display or reliably save HEIC, and an embedded thumbnail is what made
  // gallery copies look soft. Other formats keep their original URL.
  const imageUrl = (file) => file.jpeg || file.url;

  // Previews are a convenience, not a reason to make the phone download four
  // 25 MB originals before the person even taps Save. Skip oversized images
  // and still show the remaining count.
  const previewFiles = (files) => {
    const shown = [];
    let bytes = 0;
    for (const file of files) {
      if (shown.length >= PREVIEW_MAX_FILES) break;
      if (isImage(file) && !file.preview) {
        const size = Number(file.size) || 0;
        if (size > PREVIEW_MAX_FILE || bytes + size > PREVIEW_MAX_BYTES) continue;
        bytes += size;
      }
      shown.push(file);
    }
    return shown;
  };

  const canUseShareApi = () => window.isSecureContext &&
    typeof navigator.share === 'function' &&
    typeof navigator.canShare === 'function';

  const canConsiderShare = () => canUseShareApi() &&
    imagesOnly() &&
    state.files.length > 0 &&
    state.files.length <= SHARE_MAX_FILES &&
    totalBytes() <= SHARE_MAX_BYTES;

  // A stored ZIP (no compression) is enough here: photos and videos are
  // already compressed, and every browser can unpack it. Building it locally
  // means one download and no multi-download permission prompt.
  const crcTable = (() => {
    const table = new Uint32Array(256);
    for (let n = 0; n < 256; n++) {
      let c = n;
      for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
      table[n] = c >>> 0;
    }
    return table;
  })();

  const crc32 = (bytes) => {
    let crc = 0xffffffff;
    for (let i = 0; i < bytes.length; i++) crc = crcTable[(crc ^ bytes[i]) & 0xff] ^ (crc >>> 8);
    return (crc ^ 0xffffffff) >>> 0;
  };

  const safeName = (file, index, used) => {
    let name = String(file.name || '')
      .replace(/[\\/:*?"<>|\u0000-\u001f]/g, '_')
      .replace(/^\.+$/, '')
      .trim();
    if (!name) name = `photo-${index + 1}`;
    if (!used.has(name)) {
      used.add(name);
      return name;
    }
    const dot = name.lastIndexOf('.');
    const stem = dot > 0 ? name.slice(0, dot) : name;
    const ext = dot > 0 ? name.slice(dot) : '';
    let suffix = index + 1;
    let candidate = `${stem}-${suffix}${ext}`;
    while (used.has(candidate)) candidate = `${stem}-${++suffix}${ext}`;
    used.add(candidate);
    return candidate;
  };

  // A HEIC photo arrives as a JPEG, so its saved name must say .jpg too;
  // otherwise Android may hand a perfectly good JPEG to a HEIC-only viewer.
  const saveName = (file, index, used) => {
    if (!file.jpeg) return safeName(file, index, used);
    const stem = String(file.name || '').replace(/\.(heic|heif)$/i, '') || `photo-${index + 1}`;
    return safeName({ ...file, name: `${stem}.jpg` }, index, used);
  };

  const buildZip = async (files) => {
    const encoder = new TextEncoder();
    const parts = [];
    const central = [];
    const used = new Set();
    let offset = 0;

    for (let index = 0; index < files.length; index++) {
      const file = files[index];
      const data = new Uint8Array(await file.arrayBuffer());
      const name = encoder.encode(safeName(file, index, used));
      const crc = crc32(data);
      const local = new Uint8Array(30 + name.length);
      const localView = new DataView(local.buffer);
      localView.setUint32(0, 0x04034b50, true);
      localView.setUint16(4, 20, true);
      localView.setUint16(6, 0x0800, true);
      localView.setUint16(8, 0, true);
      localView.setUint16(10, 0, true);
      localView.setUint16(12, 0x0021, true);
      localView.setUint32(14, crc, true);
      localView.setUint32(18, data.length, true);
      localView.setUint32(22, data.length, true);
      localView.setUint16(26, name.length, true);
      localView.setUint16(28, 0, true);
      local.set(name, 30);
      parts.push(local, data);
      central.push({ name, crc, size: data.length, offset });
      offset += local.length + data.length;
    }

    const centralStart = offset;
    for (const entry of central) {
      const header = new Uint8Array(46 + entry.name.length);
      const view = new DataView(header.buffer);
      view.setUint32(0, 0x02014b50, true);
      view.setUint16(4, 20, true);
      view.setUint16(6, 20, true);
      view.setUint16(8, 0x0800, true);
      view.setUint16(10, 0, true);
      view.setUint16(12, 0, true);
      view.setUint16(14, 0x0021, true);
      view.setUint32(16, entry.crc, true);
      view.setUint32(20, entry.size, true);
      view.setUint32(24, entry.size, true);
      view.setUint16(28, entry.name.length, true);
      view.setUint16(30, 0, true);
      view.setUint16(32, 0, true);
      view.setUint16(34, 0, true);
      view.setUint16(36, 0, true);
      view.setUint32(38, 0, true);
      view.setUint32(42, entry.offset, true);
      header.set(entry.name, 46);
      parts.push(header);
      offset += header.length;
    }

    const centralSize = offset - centralStart;
    const end = new Uint8Array(22);
    const endView = new DataView(end.buffer);
    endView.setUint32(0, 0x06054b50, true);
    endView.setUint16(8, central.length, true);
    endView.setUint16(10, central.length, true);
    endView.setUint32(12, centralSize, true);
    endView.setUint32(16, centralStart, true);
    parts.push(end);

    return new Blob(parts, { type: 'application/zip' });
  };

  const fetchDropFiles = async () => {
    const used = new Set();
    const files = await Promise.all(state.files.map(async (file, index) => {
      const response = await fetch(imageUrl(file), { cache: 'default' });
      if (!response.ok) throw new Error('fetch failed');
      const blob = await response.blob();
      return new File([blob], saveName(file, index, used), {
        type: blob.type || file.type || 'application/octet-stream',
      });
    }));
    if (files.length !== state.files.length) throw new Error('incomplete batch');
    return files;
  };

  const ensureFetchedFiles = () => {
    if (state.shareFiles && state.shareFiles.length === state.files.length) {
      return Promise.resolve(state.shareFiles);
    }
    if (state.fetchPromise) return state.fetchPromise;
    state.fetchPromise = fetchDropFiles()
      .then((files) => {
        state.shareFiles = files;
        return files;
      })
      .finally(() => {
        state.fetchPromise = null;
      });
    return state.fetchPromise;
  };

  const deliveryMode = () => {
    if (state.shareState === 'checking') return 'checking';
    if (state.shareState === 'ready' && !state.zip) return 'share';
    if (state.zip) return 'zip';
    if (imagesOnly() && (isIOS || isAndroid)) {
      const count = state.files.length;
      // Android can download the original straight from a button, while iOS
      // still needs the inline original for its long-press menu.
      if (count === 1) return isAndroid ? 'android-single' : 'gallery';
      // 2–4 originals fit in one contact sheet. 5–12 use a guided carousel so
      // progress stays visible without decoding the whole batch at once.
      if (count <= 4) return 'gallery';
      if (count <= ZIP_OVER) return 'carousel';
    }
    if (state.files.length > 1) return 'zip';
    return 'single';
  };

  const oneAtATime = () => totalBytes() > GALLERY_MAX_BYTES;

  const saveLabel = (mode) => {
    const count = state.files.length;
    if (mode === 'checking') return 'Save';
    if (mode === 'share') return count === 1 ? 'Save to Photos' : `Save ${count} photos`;
    if (mode === 'zip') return 'Download ZIP';
    if (mode === 'android-single') return 'Save to Gallery';
    if (mode === 'carousel') return 'Show photos';
    if (mode === 'gallery') return count === 1 ? 'Show photo' : 'Show photos';
    return imagesOnly() ? 'Download photo' : 'Download file';
  };

  const hintFor = (mode) => {
    const count = state.files.length;
    const noun = count === 1 ? 'photo' : 'photos';
    if (mode === 'checking') {
      return count === 1 ? 'Checking how to save this photo…' : 'Checking how to save these photos…';
    }
    if (mode === 'share') {
      return 'Opens your phone’s share sheet. Choose Photos or Save to Photos there.';
    }
    if (mode === 'zip') {
      const thing = imagesOnly() ? 'photos' : 'files';
      const next = imagesOnly() ? 'add the photos to your gallery' : 'use the files';
      return `A ZIP file with ${count} ${thing} downloads to your Downloads folder. Open it in Files to ${next}.`;
    }
    if (mode === 'android-single') {
      return 'Downloads the original to your Downloads folder. Android adds it to your gallery in a second. You can also press and hold the photo above.';
    }
    if (mode === 'gallery') {
      if (isIOS) {
        const next = count === 1 ? '' : (oneAtATime() ? ' Use Next for the ones that follow.' : '');
        return count === 1
          ? 'Tap Show photo, then press and hold it and choose “Save to Photos”.'
          : `Tap Show photos, then press and hold each photo and choose “Save to Photos”.${next}`;
      }
      const next = oneAtATime() ? ' Use Next for the ones that follow.' : '';
      return `Tap Show photos, then tap Save to Gallery under each photo. Press and hold a photo → “Download image” also works.${next}`;
    }
    if (mode === 'carousel') {
      if (isIOS) {
        return 'Tap Show photos, then press and hold each photo and choose “Save to Photos”. Use Next to move through the batch.';
      }
      return 'Tap Show photos, then tap Save to Gallery under each photo. Use Next to move through the batch. Press and hold a photo → “Download image” also works.';
    }
    return imagesOnly()
      ? 'Downloads go to your Downloads folder. Open it from Files and move the photo into your gallery.'
      : 'Downloads go to your Downloads folder. Open it from Files to use the file.';
  };

  const syncFormat = () => {
    const count = state.files.length;
    const mode = deliveryMode();
    const shareChoices = count > 1 && state.shareState === 'ready';

    el.formatChoice.hidden = !shareChoices;
    el.formatZip.textContent = 'One ZIP file';
    el.formatLoose.textContent = `Share ${count} photos`;
    el.formatZip.setAttribute('aria-pressed', String(state.zip));
    el.formatLoose.setAttribute('aria-pressed', String(!state.zip));
    el.formatZip.classList.toggle('active', state.zip);
    el.formatLoose.classList.toggle('active', !state.zip);
    el.save.textContent = saveLabel(mode);
    el.saveHint.textContent = hintFor(mode);
    el.saveHint.hidden = false;
  };

  const startShareCheck = () => {
    if (!canConsiderShare()) {
      state.shareState = 'unavailable';
      syncFormat();
      return Promise.resolve(false);
    }
    state.shareState = 'checking';
    syncFormat();
    state.shareCheck = (async () => {
      let ok = false;
      try {
        const files = await ensureFetchedFiles();
        try {
          ok = files.length === state.files.length && navigator.canShare({ files }) === true;
        } catch {
          ok = false;
        }
      } catch {
        ok = false;
      }
      state.shareState = ok ? 'ready' : 'unavailable';
      syncFormat();
      return ok;
    })();
    return state.shareCheck;
  };

  const clearDownload = () => {
    if (state.download && state.download.revoke) {
      try { URL.revokeObjectURL(state.download.url); } catch { /* already gone */ }
    }
    state.download = null;
    if (el.retryDownload) el.retryDownload.hidden = true;
  };

  const setDownload = (url, name, revoke = false) => {
    clearDownload();
    state.download = { url, name, revoke };
    el.retryDownload.href = url;
    el.retryDownload.download = name;
    el.retryDownload.hidden = false;
  };

  const triggerDownload = (url, name) => {
    const link = document.createElement('a');
    link.href = url;
    link.download = name;
    link.rel = 'noopener';
    link.style.display = 'none';
    document.body.append(link);
    try {
      link.click();
      return true;
    } catch {
      return false;
    } finally {
      link.remove();
    }
  };

  const finishDownload = ({ url, name, kind, autoStarted, note }) => {
    state.over = true;
    state.saving = false;
    const count = state.files.length;
    setDownload(url, name, url.startsWith('blob:'));
    el.retryDownload.textContent = kind === 'zip'
      ? 'Download ZIP again'
      : (imagesOnly() ? 'Download photo again' : 'Download file again');

    // 13+ photos get the extraction guide immediately, not behind a link.
    // The archive is prepared, so the steps and the retry can share the page.
    const showGuide = kind === 'zip' && imagesOnly() && count > ZIP_OVER && (isIOS || isAndroid);
    const thing = imagesOnly() ? (count === 1 ? 'photo' : 'photos') : (count === 1 ? 'file' : 'files');
    el.savedTitle.textContent = 'Ready to save';
    el.savedSub.textContent = kind === 'zip'
      ? `A ZIP file with ${count} ${thing} is ready.${showGuide ? ' The steps are below.' : ''}`
      : (imagesOnly() ? 'The photo is ready to save.' : 'The file is ready to save.');
    const retry = kind === 'zip'
      ? 'Download ZIP again'
      : (imagesOnly() ? 'Download photo again' : 'Download file again');
    const stateHint = autoStarted
      ? `If it did not start, tap ${retry}. Check Downloads or Files.`
      : `Your browser did not start it. Tap ${retry}.`;
    el.savedHint.textContent = note ? `${note} ${stateHint}` : stateHint;
    el.backToAsk.hidden = true;
    clearSavedImages();
    el.galleryNotice.hidden = true;
    el.galleryNav.hidden = true;
    el.downloadAll.hidden = true;
    el.savedError.hidden = true;
    clearGuide();
    // A downloaded photo belongs in Photos; only files need Files. A ZIP
    // stays a file even when it contains photos, so it still opens Downloads.
    showPostSave(imagesOnly() && kind !== 'zip', !imagesOnly() || kind === 'zip');
    if (showGuide) {
      el.savedGuide.hidden = false;
      el.guideTitle.textContent = `Save ${count} photos on ${isIOS ? 'iPhone' : 'Android'}`;
      const steps = isIOS
        ? [
            'Open Downloads in Safari (or the Files app).',
            `Tap ${name} to unpack it.`,
            'Select the photos, tap Share, then Save Images.',
          ]
        : [
            'Open the finished download (or the Files app).',
            `Tap Extract on ${name}.`,
            'The extracted photos appear in your gallery.',
          ];
      for (const step of steps) {
        const item = document.createElement('li');
        item.textContent = step;
        el.guideSteps.append(item);
      }
    }
    show('saved');
    markDone();
    if (navigator.vibrate) navigator.vibrate(14);
  };

  const clearGuide = () => {
    el.savedGuide.hidden = true;
    el.guideSteps.textContent = '';
  };

  const finishShared = () => {
    state.over = true;
    state.saving = false;
    clearDownload();
    el.savedTitle.textContent = 'Shared';
    el.savedSub.textContent = state.files.length === 1
      ? 'Your phone chose where to save it.'
      : 'Your phone chose where to save them.';
    el.savedHint.textContent = state.files.length === 1
      ? 'The share sheet decides where the photo goes — Photos, Files or another app.'
      : 'The share sheet decides where the photos go — Photos, Files or another app.';
    el.backToAsk.hidden = true;
    clearSavedImages();
    el.galleryNotice.hidden = true;
    el.galleryNav.hidden = true;
    el.downloadAll.hidden = true;
    el.savedError.hidden = true;
    clearGuide();
    // The share sheet chose the destination; a Files button would point at
    // Downloads even when the file went somewhere else, so do not show one.
    showPostSave(imagesOnly(), false);
    show('saved');
    markDone();
    if (navigator.vibrate) navigator.vibrate(14);
  };

  const finishGallery = (mode = 'gallery') => {
    state.over = true;
    state.saving = false;
    state.galleryIndex = 0;
    state.galleryMode = mode;
    clearDownload();
    clearGuide();
    const count = state.files.length;
    const action = isIOS ? 'Save to Photos' : 'Download image';
    const one = mode === 'carousel' || oneAtATime();
    const converted = state.files.some((file) => file.jpeg);
    el.savedTitle.textContent = count === 1 ? 'Save your photo' : 'Save your photos';
    el.savedSub.textContent = count === 1
      ? 'The full-size photo is ready below.'
      : (mode === 'carousel' ? `${count} photos are ready, one at a time.` : 'The full-size photos are ready below.');
    if (isIOS) {
      el.savedHint.textContent = count === 1
        ? `Press and hold the photo, then choose “${action}”.${converted ? ' HEIC was converted to a full-resolution JPEG.' : ''}`
        : `Press and hold each photo, then choose “${action}”.${one ? ' Use Next for the ones that follow.' : ''}${converted ? ' HEIC photos are full-resolution JPEGs.' : ''}`;
    } else {
      el.savedHint.textContent = `Tap Save to Gallery under each photo. Press and hold a photo → “${action}” also works.${one ? ' Use Next for the ones that follow.' : ''}${converted ? ' HEIC was converted to a full-resolution JPEG.' : ''}`;
    }
    el.backToAsk.hidden = false;
    el.downloadAll.textContent = count === 1 ? 'Download photo instead' : 'Download all (ZIP)';
    el.downloadAll.disabled = false;
    el.downloadAll.hidden = false;
    el.savedError.hidden = true;
    showPostSave(true, false);
    renderSavedPreview();
    show('saved');
    markDoneWhenGalleryReady();
    if (navigator.vibrate) navigator.vibrate(14);
  };

  const downloadUrlFor = (file) => {
    const url = imageUrl(file);
    return `${url}${url.includes('?') ? '&' : '?'}download=1`;
  };

  const deliverDownload = async (note) => {
    const count = state.files.length;

    if (count === 1 && !state.zip) {
      const file = state.files[0];
      const name = saveName(file, 0, new Set());
      const url = downloadUrlFor(file);
      const started = triggerDownload(url, name);
      finishDownload({ url, name, kind: 'single', autoStarted: started, note });
      return;
    }

    const noun = imagesOnly() ? 'photos' : 'files';
    let url = null;
    let name = `handdrop-${count}-${noun}.zip`;

    if (totalBytes() <= CLIENT_ZIP_MAX) {
      try {
        const files = await ensureFetchedFiles();
        const blob = await buildZip(files);
        url = URL.createObjectURL(blob);
      } catch {
        // The PC already knows how to assemble the same archive. For a batch
        // small enough to build locally, fetch and verify that response too;
        // then a failure is reported instead of silently starting a broken
        // download.
        url = null;
      }
    }

    if (!url) {
      if (totalBytes() <= CLIENT_ZIP_MAX) {
        const response = await fetch(`${base}/zip`);
        if (!response.ok) throw new Error('server zip failed');
        url = URL.createObjectURL(await response.blob());
      } else {
        // Huge batches cannot be copied into JS memory; the served zip is
        // already a single download and still has the retry link.
        url = `${base}/zip`;
      }
    }
    const started = triggerDownload(url, name);
    finishDownload({ url, name, kind: 'zip', autoStarted: started, note });
  };

  const clearSavedImages = () => {
    // Clearing the source before removing the node lets the browser release
    // the decoded image when the viewer moves to the next large original.
    for (const img of el.savedPreview.querySelectorAll('img')) img.src = '';
    if (state.preload) {
      state.preload.src = '';
      state.preload = null;
    }
    el.savedPreview.textContent = '';
    el.savedPreview.hidden = true;
  };

  const renderSavedPreview = () => {
    clearSavedImages();
    const count = state.files.length;
    if (state.galleryIndex >= count) state.galleryIndex = 0;
    const carousel = state.galleryMode === 'carousel';
    const large = oneAtATime();
    const one = carousel || large;
    const visible = one ? [state.files[state.galleryIndex]] : state.files;
    el.savedPreview.classList.toggle('single', visible.length === 1);
    el.savedPreview.classList.toggle('carousel', carousel);
    const used = new Set();

    // These images are handed to iOS/Android to save, so they must be the
    // full-resolution files, not the small preview derivatives.
    for (const file of visible) {
      const figure = document.createElement('figure');
      const img = document.createElement('img');
      img.src = imageUrl(file);
      img.alt = file.name || 'Photo';
      img.loading = 'eager';
      img.decoding = 'async';
      let retried = false;
      img.addEventListener('error', () => {
        // A full-size image can still fail on a very old browser; the preview
        // proves the photo is there and keeps the save link usable.
        if (!retried && file.preview) {
          retried = true;
          img.src = file.preview;
          return;
        }
        img.hidden = true;
        const note = document.createElement('p');
        note.className = 'galleryFallback';
        note.textContent = 'This browser cannot preview the photo. Use the download button below.';
        figure.append(note);
        if (el.galleryNotice.hidden) {
          el.galleryNotice.hidden = false;
          el.galleryNotice.textContent = 'One photo cannot be shown here. The download button below keeps the full file.';
        }
      });
      figure.append(img);

      // Android's one-tap path: a real same-origin download link under the
      // original. iOS would send this to Files, so it stays long-press only.
      if (isAndroid) {
        const link = document.createElement('a');
        link.className = 'gallerySaveOne';
        link.href = downloadUrlFor(file);
        link.download = saveName(file, state.files.indexOf(file), used);
        link.textContent = 'Save to Gallery';
        link.setAttribute('aria-label', `Save ${file.name || 'photo'} to Gallery`);
        figure.append(link);
      }
      el.savedPreview.append(figure);
    }

    el.savedPreview.hidden = false;
    el.galleryNotice.hidden = !large;
    if (large) {
      el.galleryNotice.textContent = count === 1
        ? 'This original is large. It is shown alone so the page stays open.'
        : 'Large originals are shown one at a time so the page stays open.';
    }
    el.galleryNav.hidden = !one || count < 2;
    el.galleryCount.textContent = `Photo ${state.galleryIndex + 1} of ${count}`;
    el.galleryPrev.disabled = state.galleryIndex <= 0;
    el.galleryNext.disabled = state.galleryIndex >= count - 1;

    // Preload only the next original, and only while the whole batch stays
    // inside the memory budget. A carousel must not decode every photo ahead.
    if (carousel && !large && state.galleryIndex + 1 < count) {
      state.preload = new Image();
      state.preload.decoding = 'async';
      state.preload.src = imageUrl(state.files[state.galleryIndex + 1]);
    }
  };

  const downloadGallery = async () => {
    if (state.saving) return;
    const label = el.downloadAll.textContent;
    state.saving = true;
    state.over = false;
    el.downloadAll.disabled = true;
    el.downloadAll.textContent = 'Preparing…';
    el.savedError.hidden = true;
    try {
      await deliverDownload();
    } catch {
      state.saving = false;
      state.over = true;
      el.downloadAll.disabled = false;
      el.downloadAll.textContent = label;
      el.savedError.textContent = 'Could not prepare the download. You can still press and hold each photo.';
      el.savedError.hidden = false;
    }
  };

  const gone = (title, sub) => {
    if (state.over) return;
    state.over = true;
    el.goneTitle.textContent = title;
    el.goneSub.textContent = sub;
    show('gone');
  };

  const render = (data) => {
    state.files = Array.isArray(data.files) && data.files.length
      ? data.files
      : [{
          index: 0,
          name: data.name || 'photo',
          size: data.size || 0,
          type: data.type || '',
          url: `${base}/photo`,
        }];

    const count = state.files.length;
    const total = totalBytes();
    const pc = data.pc || 'the PC';

    clearDownload();
    clearSavedImages();
    state.shareFiles = null;
    state.shareCheck = null;
    state.fetchPromise = null;
    state.saving = false;
    state.over = false;
    state.galleryIndex = 0;
    state.galleryMode = 'gallery';
    el.saveError.hidden = true;
    el.savedError.hidden = true;
    el.galleryNotice.hidden = true;
    el.galleryNav.hidden = true;
    el.downloadAll.hidden = true;
    el.backToAsk.hidden = true;
    el.postSaveActions.hidden = true;
    el.openHint.hidden = true;
    clearGuide();

    el.pcName.textContent = pc;
    el.fromPc.textContent = pc;
    el.title.textContent = count === 1 ? '1 photo' : `${count} photos`;
    el.sub.textContent = count === 1
      ? 'Save it on this phone.'
      : 'Save them on this phone.';
    el.meta.textContent = `${count === 1 ? '1 photo' : `${count} photos`} · ${formatSize(total)}`;

    el.preview.textContent = '';
    el.preview.classList.toggle('single', count === 1);
    // One photo is small enough to show at full resolution. That is the image
    // people pinch-zoom before saving, so it must be the original, not the
    // preview derivative. Android also needs this for its long-press save.
    const directOriginal = imagesOnly() && count === 1;
    el.preview.classList.toggle('original', directOriginal);

    const shown = directOriginal ? state.files : previewFiles(state.files);
    for (const file of shown) {
      const figure = document.createElement('figure');
      if (isImage(file)) {
        const img = document.createElement('img');
        img.src = directOriginal ? imageUrl(file) : (file.preview || imageUrl(file));
        img.alt = file.name || 'Photo';
        img.loading = 'eager';
        img.addEventListener('error', () => {
          img.hidden = true;
          const note = document.createElement('p');
          note.className = 'galleryFallback';
          note.textContent = directOriginal
            ? 'This browser cannot show the original. Save to Gallery downloads the full file.'
            : 'This browser cannot preview this file. Continue to see the original.';
          figure.append(note);
        });
        figure.append(img);
      } else {
        const tag = document.createElement('span');
        tag.className = 'fileTag';
        tag.textContent = (file.type || '').startsWith('video/') ? 'VID' : 'FILE';
        figure.append(tag);
      }
      el.preview.append(figure);
    }
    if (count > shown.length) {
      const more = document.createElement('figure');
      more.className = 'more';
      more.textContent = `+${count - shown.length}`;
      el.preview.append(more);
    }

    state.zip = count > ZIP_OVER;
    state.shareState = canConsiderShare() ? 'checking' : 'unavailable';
    syncFormat();
    show('ask');
    if (state.shareState === 'checking') startShareCheck();
  };

  const save = async () => {
    if (state.saving || state.over) return;

    state.saving = true;
    el.save.disabled = true;
    el.saveError.hidden = true;
    el.save.textContent = 'Preparing…';

    // Claim before delivering so an expired link or a newly enabled PIN is
    // reported instead of pretending a download was prepared. The claim
    // stays small and loopback-fast, well inside the tap's activation window.
    let claim = null;
    try {
      claim = await fetch(`${base}/claim`, { method: 'POST' });
    } catch {
      claim = null;
    }
    if (claim && claim.status === 429) {
      state.saving = false;
      blocked();
      return;
    }
    if (claim && claim.status === 401) {
      state.saving = false;
      const gate = await claim.json().catch(() => ({}));
      if (gate.blocked) blocked();
      else showPIN(gate.attempts_left);
      return;
    }
    if (claim && (claim.status === 410 || claim.status === 404)) {
      state.saving = false;
      gone('This code expired', 'On the PC, choose the photos again to create a new code.');
      return;
    }

    try {
      if (state.shareCheck) await state.shareCheck;

      if (state.shareState === 'ready' && !state.zip) {
        const files = state.shareFiles || await ensureFetchedFiles();
        let shareable = false;
        try {
          shareable = files.length === state.files.length &&
            navigator.canShare({ files }) === true;
        } catch {
          shareable = false;
        }
        if (!shareable) {
          state.shareState = 'unavailable';
          syncFormat();
          await deliverDownload('The share sheet is not available. Your download is ready instead.');
          return;
        }

        el.save.textContent = 'Opening share sheet…';
        try {
          await navigator.share({ files, title: 'HandDrop' });
          finishShared();
          return;
        } catch (error) {
          if (error && error.name === 'AbortError') {
            state.saving = false;
            el.save.disabled = false;
            syncFormat();
            el.saveHint.textContent = 'Share cancelled. Nothing was saved.';
            return;
          }
          await deliverDownload('The share sheet did not open. Your download is ready instead.');
          return;
        }
      }

      const mode = deliveryMode();
      if (mode === 'android-single' && !state.zip) {
        await deliverDownload('Android adds the photo to your gallery from Downloads in a second.');
        return;
      }
      if (mode === 'gallery' || mode === 'carousel') {
        finishGallery(mode);
        return;
      }

      await deliverDownload();
    } catch {
      state.saving = false;
      el.save.disabled = false;
      syncFormat();
      el.saveError.textContent = 'Could not prepare the download. Nothing was saved. Check the Wi-Fi and try again.';
      el.saveError.hidden = false;
    }
  };

  const discard = async () => {
    if (state.over) return;
    state.over = true;
    el.discard.disabled = true;
    clearDownload();

    try {
      await fetch(`${base}/discard`, { method: 'POST' });
    } catch {
      // The link dies on the PC when its five minutes end.
    }

    el.goneTitle.textContent = 'Not saved';
    el.goneSub.textContent = 'Nothing was saved. The code on the PC is no longer valid.';
    show('gone');
  };

  const load = async () => {
    let response;
    try {
      response = await fetch(`${base}/state`, { cache: 'no-store' });
    } catch {
      gone('The PC is not responding', 'Check that HandDrop is open on the PC and that this phone is on the same Wi-Fi.');
      return;
    }

    if (response.status === 410 || response.status === 404) {
      gone('This code expired', 'On the PC, choose the photos again to create a new code.');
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
      gone('The PC is not responding', 'Check that HandDrop is open on the PC and that this phone is on the same Wi-Fi.');
      return;
    }

    const data = await response.json();
    el.save.disabled = false;
    render(data);
  };

  el.backToAsk.addEventListener('click', () => {
    if (state.saving) return;
    state.over = false;
    state.saving = false;
    el.save.disabled = false;
    el.backToAsk.hidden = true;
    el.postSaveActions.hidden = true;
    el.openHint.hidden = true;
    clearSavedImages();
    syncFormat();
    show('ask');
  });
  el.save.addEventListener('click', save);
  el.discard.addEventListener('click', discard);
  el.downloadAll.addEventListener('click', downloadGallery);
  el.openGallery.addEventListener('click', openGalleryApp);
  el.openFiles.addEventListener('click', () => openFilesApp(state.download && state.download.name));
  el.galleryPrev.addEventListener('click', () => {
    if (state.galleryIndex > 0) {
      state.galleryIndex--;
      renderSavedPreview();
    }
  });
  el.galleryNext.addEventListener('click', () => {
    if (state.galleryIndex < state.files.length - 1) {
      state.galleryIndex++;
      renderSavedPreview();
    }
  });

  el.formatZip.addEventListener('click', () => {
    if (state.saving) return;
    state.zip = true;
    syncFormat();
  });
  el.formatLoose.addEventListener('click', () => {
    if (state.saving) return;
    state.zip = false;
    syncFormat();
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
        // Keep the counter and the error in agreement: one says what went
        // wrong, the other how many tries this phone still has.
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
