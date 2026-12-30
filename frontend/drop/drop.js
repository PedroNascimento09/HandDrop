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
    meta: $('meta'),
    photoCount: $('photoCount'),
    photoPrev: $('photoPrev'),
    photoNext: $('photoNext'),
    photoFrame: $('photoFrame'),
    photoHint: $('photoHint'),
    oneByOne: $('oneByOne'),
    oneByOneRow: $('oneByOneRow'),
    save: $('save'),
    discard: $('discard'),
    finish: $('finish'),
    finishSaved: $('finishSaved'),
    saveHint: $('saveHint'),
    saveError: $('saveError'),
    savedTitle: $('savedTitle'),
    savedSub: $('savedSub'),
    retryDownload: $('retryDownload'),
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
    batchBar: $('batchBar'),
    batchBarText: $('batchBarText'),
    batchSheet: $('batchSheet'),
    batchTitle: $('batchTitle'),
    batchSub: $('batchSub'),
    batchList: $('batchList'),
    batchClose: $('batchClose'),
    batchZip: $('batchZip'),
    batchShare: $('batchShare'),
    openFile: $('openFile'),
    copyFile: $('copyFile'),
    saveAll: $('saveAll'),
    originalFile: $('originalFile'),
  };

  const state = {
    files: [],
    saving: false,
    over: false,
    zip: false,
    shareFiles: null,
    fetchPromise: null,
    download: null,
    galleryIndex: 0,
    stageMotion: '',
    completed: false,
  };

  // 13+ originals are one ZIP with a three-step extraction guide; anything
  // smaller is saved one photo at a time on the stage below.
  const ZIP_OVER = 12;
  // Building the archive in the browser gives us one deterministic download,
  // but a 32 GB hand-off must not be copied into JS memory first. Larger
  // batches use the server's stored zip, still a single download.
  const CLIENT_ZIP_MAX = 96 * 1024 * 1024;

  // Moving between views also moves the keyboard's place. Without this the
  // focus stays on a control that is now hidden, and a screen reader keeps
  // announcing the card the person just left.
  const viewFocus = {
    ask: () => el.save,
    saved: () => (el.retryDownload.hidden ? el.finishSaved : el.retryDownload),
    locked: () => el.pinInput,
  };

  const show = (name) => {
    for (const view of ['loading', 'ask', 'saved', 'locked', 'gone']) {
      el[view].hidden = view !== name;
    }
    window.scrollTo(0, 0);
    const target = viewFocus[name] ? viewFocus[name]() : null;
    if (target && typeof target.focus === 'function') {
      try {
        target.focus({ preventScroll: true });
      } catch {
        target.focus();
      }
    }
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
  const isText = (file) => /^text\//i.test(file.type || '') || /\.(txt|md|csv|json|log|srt)$/i.test(file.name || '');
  const extensionOf = (file) => {
    const match = /\.([a-z0-9]{1,5})$/i.exec(file.name || '');
    return match ? match[1].toUpperCase() : 'FILE';
  };

  // A mixed batch has no single noun. "1 photo · 2 documents" tells the phone
  // what it is carrying and where each one will go, which "4 files" does not.
  const kindOf = (file) => {
    const type = (file.type || '').toLowerCase();
    if (type.startsWith('image/')) return 'photo';
    if (type.startsWith('video/')) return 'video';
    if (type.startsWith('audio/')) return 'audio';
    if (type === 'application/pdf') return 'document';
    if (/\.(zip|rar|7z|tar|gz)$/i.test(file.name || '')) return 'archive';
    if (type.startsWith('text/') || /\.(docx?|xlsx?|pptx?|odt|ods|odp|rtf|csv|json|md)$/i.test(file.name || '')) return 'document';
    return 'file';
  };
  const KIND_LABEL = { photo: 'Photo', video: 'Video', audio: 'Audio', document: 'Document', archive: 'Archive', file: 'File' };
  const KIND_PLURAL = { photo: 'photos', video: 'videos', audio: 'audio', document: 'documents', archive: 'archives', file: 'files' };
  const KIND_ORDER = ['photo', 'video', 'audio', 'document', 'archive', 'file'];

  const breakdown = () => {
    const counts = new Map();
    for (const file of state.files) {
      const kind = kindOf(file);
      counts.set(kind, (counts.get(kind) || 0) + 1);
    }
    return KIND_ORDER
      .filter((kind) => counts.get(kind))
      .map((kind) => `${counts.get(kind)} ${KIND_PLURAL[kind]}`)
      .join(' · ');
  };

  // What the phone can show without leaving HandDrop. Everything else is one
  // Save away, which is still the honest answer for a ZIP or a DOCX.
  const previewable = (file) => {
    const type = (file.type || '').toLowerCase();
    if (type.startsWith('image/')) return type !== 'image/svg+xml';
    if (type.startsWith('video/') || type.startsWith('audio/')) return true;
    return type === 'application/pdf' || type.startsWith('text/');
  };

  const badgeFor = (file) => {
    const kind = kindOf(file);
    if (kind === 'photo') return 'IMG';
    if (kind === 'video') return 'VID';
    if (kind === 'audio') return 'AUD';
    return extensionOf(file);
  };

  const DEFAULT_SUB = {
    photo: 'Save each one to your gallery.',
    video: 'Play one here, or save them to your phone.',
    audio: 'Play one here, or save it to your phone.',
    document: 'Save each one to Files (iPhone) or Downloads (Android).',
    archive: 'Save the archives, then unzip them in Files.',
    file: 'Save each one where it belongs.',
  };

  // A batch of three videos is "3 videos", not "3 files / 3 videos". The
  // composition is only spelled out when the kinds actually differ.
  const composition = () => {
    const count = state.files.length;
    const kinds = new Set(state.files.map(kindOf));
    if (count === 1) {
      const kind = kinds.values().next().value || 'file';
      return { title: `1 ${kind}`, sub: 'Save it on this phone.' };
    }
    if (kinds.size === 1) {
      const kind = kinds.values().next().value;
      return { title: `${count} ${KIND_PLURAL[kind]}`, sub: DEFAULT_SUB[kind] };
    }
    return { title: `${count} files`, sub: breakdown() };
  };
  const isIOS = /iPad|iPhone|iPod/.test(navigator.userAgent) ||
    (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1);
  const isAndroid = /Android/i.test(navigator.userAgent);
  const totalBytes = () => state.files.reduce((sum, file) => sum + (Number(file.size) || 0), 0);
  const imagesOnly = () => state.files.every(isImage);
  // HEIC is converted on the PC to a full-resolution JPEG: phones cannot
  // display or reliably save HEIC, and an embedded thumbnail is what made
  // gallery copies look soft. Other formats keep their original URL.
  const imageUrl = (file) => file.jpeg || file.url;
  // An iPhone gallery opens HEIC natively, so there the untouched original is
  // the better save; Android gets the full-resolution JPEG the stage shows.
  const preferOriginal = (file) => isIOS && Boolean(file.original);
  const urlFor = (file) => (preferOriginal(file) ? file.original : imageUrl(file));
  const sourceFor = (file) => (preferOriginal(file) ? { ...file, jpeg: '' } : file);

  const canUseShareApi = () => window.isSecureContext &&
    typeof navigator.share === 'function' &&
    typeof navigator.canShare === 'function';

  // The ZIP writer and the name rules live in dropzip.js so they can be
  // tested with node --test; the page loads that file before this one.
  const { saveName, buildZip } = window.HandDropZip;

  const fetchDropFiles = async () => {
    const used = new Set();
    const files = await Promise.all(state.files.map(async (file, index) => {
      const source = sourceFor(file);
      const response = await fetch(urlFor(file), { cache: 'default' });
      if (!response.ok) throw new Error('fetch failed');
      const blob = await response.blob();
      return new File([blob], saveName(source, index, used), {
        type: blob.type || source.type || 'application/octet-stream',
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

  // One photo at a time is the whole flow: the stage shows the original, Save
  // hands that one to the phone and the arrows move on. Only a batch too large
  // to save by hand falls back to one ZIP.
  const deliveryMode = () => {
    if (state.zip) return 'zip';
    return state.files.length > 1 ? 'multi' : 'single';
  };

  // In a mixed batch the label follows the file on screen, not the batch: the
  // photo says "Save this photo" even when three documents travel with it.
  const SAVE_NOUN = { photo: 'photo', video: 'video', audio: 'audio', document: 'file', archive: 'archive', file: 'file' };

  const saveLabel = (mode) => {
    if (mode === 'zip') return 'Download all (ZIP)';
    const file = state.files[state.galleryIndex];
    const noun = SAVE_NOUN[file ? kindOf(file) : 'file'];
    return state.files.length > 1 ? `Save this ${noun}` : `Save ${noun}`;
  };

  const hintFor = (mode) => {
    const count = state.files.length;
    const current = state.files[state.galleryIndex];
    const kind = current ? kindOf(current) : (imagesOnly() ? 'photo' : 'file');
    if (mode === 'zip') {
      const photos = imagesOnly();
      const thing = photos ? 'photos' : 'files';
      const next = photos ? 'add the photos to your gallery' : 'open them';
      return `A ZIP file with ${count} ${thing} downloads to your Downloads folder. Open it in Files to ${next}.`;
    }
    switch (kind) {
      case 'photo':
        if (isIOS) {
          return 'Tap Save to open your share sheet, or press and hold the photo and choose “Save to Photos”.';
        }
        if (isAndroid) {
          return 'Saves the photo on screen to your gallery, then the next one appears.';
        }
        return 'Downloads the photo on screen, then the next one appears.';
      case 'video':
        return canUseShareApi()
          ? 'Tap play to watch it here. Save sends the video to Files, Photos or another app.'
          : 'Tap play to watch it here, then Save to download the video.';
      case 'audio':
        return canUseShareApi()
          ? 'Tap play to listen. Save sends the audio file to Files or another app.'
          : 'Tap play to listen, then Save to download the audio file.';
      case 'archive':
        return isIOS
          ? 'Save puts the archive in Files; open it there to unzip.'
          : 'Save downloads the archive; open it in Files to unzip.';
      default:
        // The share sheet is the only door to Files on iOS; Android can also
        // take a plain download, so both paths are named rather than one forced.
        if (canUseShareApi()) {
          return isIOS
            ? 'Tap Save, then choose “Save to Files” to keep this file in iCloud Drive or On My iPhone.'
            : 'Tap Save to choose where this file goes: Downloads, Drive or another app.';
        }
        return isIOS
          ? 'Tap Save to download it, then keep it from the Downloads list in Files.'
          : 'Tap Save to download the file, then the next one appears.';
    }
  };

  const syncFormat = () => {
    const mode = deliveryMode();
    el.save.textContent = saveLabel(mode);
    el.saveHint.textContent = hintFor(mode);
    el.saveHint.hidden = false;
    // A batch above the ZIP threshold is one archive by default. This is the
    // way back to saving the photos one at a time, which some phones and some
    // galleries prefer even when the batch is large.
    if (el.oneByOneRow) el.oneByOneRow.hidden = !(mode === 'zip' && state.files.length > 1);

    // A file the phone can render gets its own door: Open reads it in the
    // browser, Save puts it in Files. The bar only appears for a batch, where
    // choosing the right file is the whole problem.
    const file = state.files[state.galleryIndex];
    el.openFile.hidden = mode === 'zip' || !file || !previewable(file);
    el.copyFile.hidden = mode === 'zip' || !file || !isText(file) || Number(file.size) > 2 * 1024 * 1024;
    // One tap for the whole batch: the share sheet when the browser can take
    // it, the ZIP otherwise. Saying which one it will be is the honest label.
    const multi = state.files.length > 1 && mode !== 'zip';
    el.saveAll.hidden = !multi;
    if (multi) {
      el.saveAll.textContent = shareAllAvailable()
        ? `Save all ${state.files.length} at once…`
        : `Download all ${state.files.length} as one ZIP`;
    }
    // HEIC arrives as a JPEG so galleries can open it; the untouched original
    // is one tap away for anyone who wants the exact bytes.
    el.originalFile.hidden = mode === 'zip' || !file || !file.original || preferOriginal(file);
    el.batchBar.hidden = state.files.length < 2;
    if (state.files.length > 1) {
      const kinds = new Set(state.files.map(kindOf));
      const noun = kinds.size === 1 ? KIND_PLURAL[kinds.values().next().value] : 'files';
      el.batchBarText.textContent = `See all ${state.files.length} ${noun}`;
    }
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
    el.savedError.hidden = true;
    clearGuide();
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

  // The end of a batch with nothing left in it, reached either by discarding
  // the last photo or by reloading a code the person already emptied. Both
  // paths say the same thing and neither invents a photo that is not there.
  const nothingLeft = () => {
    state.over = true;
    state.saving = false;
    markDone();
    clearDownload();
    clearGuide();
    el.savedTitle.textContent = 'Nothing left to save';
    el.savedSub.textContent = 'You discarded every file in this transfer.';
    el.savedHint.textContent = 'Tap Finish and this tab closes. The code on your PC stops waiting.';
    el.savedError.hidden = true;
    show('saved');
  };

  const downloadUrlFor = (file) => {
    const url = urlFor(file);
    return `${url}${url.includes('?') ? '&' : '?'}download=1`;
  };

  const deliverDownload = async (note) => {
    const count = state.files.length;

    if (count === 1 && !state.zip) {
      const file = state.files[0];
      const source = sourceFor(file);
      const name = saveName(source, 0, new Set());
      const url = downloadUrlFor(source);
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

  const gone = (title, sub) => {
    if (state.over) return;
    state.over = true;
    el.goneTitle.textContent = title;
    el.goneSub.textContent = sub;
    show('gone');
  };

  // A scanned code opens on the same photo stage the phone page uses: a
  // counter, two arrows and one photo at the size it will be saved at. The
  // image is the original, because a long press is how it reaches the gallery
  // on iOS; only one is decoded at a time, so a long batch costs no more than
  // a single photo.
  // A document is a card, not a broken picture: badge, kind, name and size.
  const stageCard = (file) => {
    const card = document.createElement('div');
    card.className = 'stageCard';
    const tag = document.createElement('span');
    tag.className = 'fileTag';
    tag.textContent = badgeFor(file);
    const kind = document.createElement('span');
    kind.className = 'stageKind';
    kind.textContent = KIND_LABEL[kindOf(file)];
    const name = document.createElement('p');
    name.className = 'fileName';
    name.textContent = file.name || 'File';
    const size = document.createElement('p');
    size.className = 'stageSize';
    size.textContent = formatSize(file.size);
    card.append(tag, kind, name, size);
    return card;
  };

  // The next original is fetched while the current one is on screen, so the
  // arrow or Save shows it at once. One image at a time, and only while the
  // whole batch fits inside the memory budget the stage already assumes.
  const PRELOAD_MAX = 24 * 1024 * 1024;
  let preloadedSrc = '';
  let preloadedImg = null;
  const preloadNext = () => {
    const next = state.files[state.galleryIndex + 1];
    if (!next || !isImage(next) || totalBytes() > PRELOAD_MAX) return;
    const src = imageUrl(next);
    if (src === preloadedSrc && preloadedImg) return;
    preloadedSrc = src;
    preloadedImg = new Image();
    preloadedImg.decoding = 'async';
    preloadedImg.src = src;
  };

  const renderSource = () => {
    const count = state.files.length;
    if (state.galleryIndex >= count) state.galleryIndex = count - 1;
    if (state.galleryIndex < 0) state.galleryIndex = 0;
    const file = state.files[state.galleryIndex];
    el.photoFrame.textContent = '';

    // Set by whoever changed the photo: the arrow direction, or a plain
    // settle when the list or a discard jumped somewhere else.
    const motion = state.stageMotion;
    state.stageMotion = '';
    const stage = document.createElement('figure');
    stage.className = motion ? `photoStage enter-${motion}` : 'photoStage';
    if (isImage(file)) {
      const img = document.createElement('img');
      img.className = 'photoImage';
      img.src = imageUrl(file);
      img.alt = file.name || 'Photo';
      img.loading = 'eager';
      img.decoding = 'async';
      img.addEventListener('load', preloadNext, { once: true });
      img.addEventListener('error', () => {
        img.hidden = true;
        const note = document.createElement('p');
        note.className = 'galleryFallback';
        note.textContent = 'This browser cannot show this photo. The button below still downloads the full file.';
        stage.append(note);
      });
      stage.append(img);
    } else {
      const kind = kindOf(file);
      if (kind === 'video' || kind === 'audio') {
        // The phone can play it right there: watching or listening is the
        // quickest way to confirm the right file arrived, and Save still keeps
        // the original bytes.
        const media = document.createElement(kind === 'video' ? 'video' : 'audio');
        media.className = 'stageMedia';
        media.controls = true;
        media.preload = 'metadata';
        media.src = imageUrl(file);
        if (kind === 'video') media.playsInline = true;
        media.addEventListener('error', () => {
          // A codec the phone cannot decode still has a Save button; show the
          // card instead of a black rectangle, once.
          stage.textContent = '';
          stage.append(stageCard(file));
        });
        stage.append(media);
        const name = document.createElement('p');
        name.className = 'fileName';
        name.textContent = `${file.name || 'File'} · ${formatSize(file.size)}`;
        stage.append(name);
      } else {
        stage.append(stageCard(file));
      }
    }
    el.photoFrame.append(stage);

    el.photoCount.hidden = count < 2;
    el.photoCount.textContent = `${state.galleryIndex + 1} / ${count}`;
    el.photoPrev.hidden = count < 2;
    el.photoNext.hidden = count < 2;
    // A direction that does not exist is hidden rather than dimmed: a grey
    // disc over the photo reads as a smudge on the image.
    el.photoPrev.disabled = state.galleryIndex <= 0;
    el.photoNext.disabled = state.galleryIndex >= count - 1;
    el.photoPrev.classList.toggle('isOff', state.galleryIndex <= 0);
    el.photoNext.classList.toggle('isOff', state.galleryIndex >= count - 1);
    if (el.photoHint) {
      const kind = kindOf(file);
      el.photoHint.textContent = kind === 'photo'
        ? (isIOS
          ? 'Press and hold the photo, then choose “Save to Photos”.'
          : (isAndroid
            ? 'Tap Save to keep this photo in your gallery; the next one appears after it.'
            : 'Save downloads this photo; the next one appears after it.'))
        : kind === 'video'
          ? 'Tap play above; Save keeps the original video.'
          : kind === 'audio'
            ? 'Tap play above; Save keeps the original audio file.'
            : 'Save keeps this file; Open reads it in the browser when it can.';
    }
  };

  // The state payload hands out /photo?i=N per position. After one photo is
  // discarded the rest move up, so their URLs are rebuilt from where they are
  // now rather than from where they were when the page loaded.
  const reindexFiles = () => {
    state.files.forEach((file, index) => {
      const at = `${base}/photo?i=${index}`;
      file.preview = `${at}&preview=1`;
      if (file.jpeg) {
        file.jpeg = `${at}&jpeg=1`;
        file.url = file.jpeg;
        file.original = at;
      } else {
        file.url = at;
      }
    });
  };

  const stepPhoto = (delta) => {
    const next = state.galleryIndex + delta;
    if (next < 0 || next >= state.files.length) return;
    state.galleryIndex = next;
    state.stageMotion = delta > 0 ? 'next' : 'prev';
    renderSource();
  };

  const render = (data) => {
    // An older server answers without a files list, and that means one photo.
    // An empty list is a different answer: every photo was already discarded,
    // and inventing one would point the phone at a /photo that no longer
    // exists.
    state.files = Array.isArray(data.files)
      ? data.files
      : [{
          index: 0,
          name: data.name || 'photo',
          size: data.size || 0,
          type: data.type || '',
          url: `${base}/photo`,
        }];
    if (state.files.length === 0) {
      nothingLeft();
      return;
    }

    const count = state.files.length;
    const total = totalBytes();
    const pc = data.pc || 'the PC';

    clearDownload();
    state.shareFiles = null;
    state.fetchPromise = null;
    state.saving = false;
    state.over = false;
    state.galleryIndex = 0;
    el.saveError.hidden = true;
    el.savedError.hidden = true;
    clearGuide();

    el.pcName.textContent = pc;
    el.fromPc.textContent = pc;
    const heading = composition();
    el.title.textContent = heading.title;
    el.sub.textContent = heading.sub;
    el.meta.textContent = formatSize(total);

    state.stageMotion = 'in';
    renderSource();

    state.zip = count > ZIP_OVER;
    el.discard.disabled = false;
    syncFormat();
    show('ask');
  };

  // Saving the photo on screen. Android takes a real download, iOS gets the
  // share sheet because Downloads is not the camera roll there, and a browser
  // without either still has the long-press menu on the original.
  const saveCurrent = async () => {
    const file = state.files[state.galleryIndex];
    if (!file) return false;
    const source = sourceFor(file);

    if (canUseShareApi()) {
      try {
        const response = await fetch(urlFor(file), { cache: 'default' });
        if (response.ok) {
          const blob = await response.blob();
          const name = saveName(source, state.galleryIndex, new Set());
          const entry = new File([blob], name, { type: blob.type || source.type || 'application/octet-stream' });
          if (navigator.canShare({ files: [entry] }) === true) {
            await navigator.share({ files: [entry], title: 'HandDrop' });
            return true;
          }
        }
      } catch (error) {
        if (error && error.name === 'AbortError') {
          el.saveHint.textContent = `Share cancelled. This ${isImage(file) ? 'photo' : 'file'} is still here.`;
          return false;
        }
      }
    }

    // iOS sends a plain download to Files, not to Photos, so the long-press
    // menu on the original is the honest path when the share sheet is absent.
    if (isIOS && isImage(file)) {
      el.saveHint.textContent = 'Press and hold the photo, then choose “Save to Photos”.';
      return false;
    }
    triggerDownload(downloadUrlFor(source), saveName(source, state.galleryIndex, new Set()));
    return true;
  };

  // One tap saves one photo and moves the stage to the next, so a batch is a
  // rhythm of save, next, save instead of a page that ends on the first tap.
  const noteSaved = () => {
    const savedFile = state.files[state.galleryIndex];
    const count = state.files.length;
    const next = state.galleryIndex + 1;
    if (next < count) state.galleryIndex = next;
    state.stageMotion = next < count ? 'next' : 'fade';
    renderSource();
    syncFormat();
    const thing = isImage(savedFile) ? 'Photo' : 'File';
    const last = isImage(savedFile) ? 'photo' : 'file';
    el.saveHint.textContent = next < count
      ? `Saved. ${thing} ${next + 1} of ${count} is on screen now.`
      : `Saved.${count > 1 ? ` That was the last ${last}.` : ''} Tap Finish to go back to your browser.`;
    if (navigator.vibrate) navigator.vibrate(14);
  };

  const save = async () => {
    if (state.saving || state.over) return;

    state.saving = true;
    el.save.disabled = true;
    el.saveError.hidden = true;
    el.save.textContent = 'Preparing…';

    // Claim before delivering so an expired link or a newly enabled PIN is
    // reported instead of pretending a download was prepared. The claim stays
    // small and loopback-fast, well inside the tap's activation window.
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
      if (deliveryMode() === 'zip') {
        await deliverDownload();
        return;
      }
      const saved = await saveCurrent();
      state.saving = false;
      el.save.disabled = false;
      if (!saved) {
        const hint = el.saveHint.textContent;
        syncFormat();
        el.saveHint.textContent = hint;
        return;
      }
      noteSaved();
    } catch {
      state.saving = false;
      el.save.disabled = false;
      syncFormat();
      el.saveError.textContent = 'Could not prepare the download. Nothing was saved. Check the Wi-Fi and try again.';
      el.saveError.hidden = false;
    }
  };

  // Discard throws away the photo on screen only. The batch, its code and the
  // next photo stay exactly where they were.
  const discard = async () => {
    if (state.saving || state.over) return;
    const index = state.galleryIndex;
    if (!state.files[index]) return;

    state.saving = true;
    el.discard.disabled = true;
    el.saveError.hidden = true;
    let result = null;
    try {
      const response = await fetch(`${base}/discard`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ index }),
      });
      if (response.ok) result = await response.json().catch(() => null);
    } catch {
      result = null;
    }
    state.saving = false;
    el.discard.disabled = false;

    if (!result || result.ok !== true) {
      el.saveError.textContent = 'The PC could not discard this photo. Try again.';
      el.saveError.hidden = false;
      return;
    }

    state.files.splice(index, 1);
    // Every URL carries the photo's position, so the ones behind the discarded
    // photo must point at their new index or they answer 404.
    reindexFiles();
    if (state.files.length === 0) {
      nothingLeft();
      return;
    }
    if (state.galleryIndex >= state.files.length) state.galleryIndex = state.files.length - 1;
    const left = state.files.length;
    const heading = composition();
    el.title.textContent = heading.title;
    el.sub.textContent = heading.sub;
    const noun = imagesOnly() ? 'photo' : 'file';
    el.meta.textContent = formatSize(totalBytes());
    state.stageMotion = 'fade';
    renderSource();
    syncFormat();
    el.saveHint.textContent = left === 1
      ? `Discarded. One ${noun} is still here.`
      : `Discarded. ${left} files are still here.`;
  };


  // A batch of 1,000 is possible and a list of 1,000 rows is not worth
  // building on a phone; the first slice is enough to choose from.
  const BATCH_ROWS = 200;

  // One share sheet for the whole batch: iOS and Android both offer "Save to
  // Files" there, which is one tap for a mixed batch instead of N taps. It is
  // only offered when the browser can actually take several files.
  const shareAllAvailable = () => canUseShareApi() &&
    state.files.length > 1 &&
    totalBytes() <= CLIENT_ZIP_MAX;

  const shareAll = async () => {
    if (!shareAllAvailable()) return;
    closeBatch();
    el.saveHint.textContent = 'Preparing the batch for your share sheet…';
    try {
      const files = await ensureFetchedFiles();
      if (navigator.canShare({ files }) !== true) {
        el.saveHint.textContent = 'This browser cannot share the batch at once. Use the ZIP instead.';
        return;
      }
      await navigator.share({ files, title: 'HandDrop' });
      el.saveHint.textContent = 'Handed to the share sheet. Choose Files, Photos or another app there.';
    } catch (error) {
      if (error && error.name === 'AbortError') {
        el.saveHint.textContent = 'Share cancelled. Nothing was lost.';
        return;
      }
      el.saveHint.textContent = 'The share sheet could not take the batch. Use the ZIP instead.';
    }
  };

  const renderBatch = () => {
    el.batchList.textContent = '';
    const shown = state.files.slice(0, BATCH_ROWS);
    shown.forEach((file, index) => {
      const row = document.createElement('li');
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'sheetRow';
      button.classList.toggle('isCurrent', index === state.galleryIndex);

      let badge;
      if (kindOf(file) === 'photo' && file.preview) {
        // A photo is recognised by its pixels, not by "IMG". The preview is a
        // small JPEG the PC already cached, so the list costs no full decode.
        badge = document.createElement('img');
        badge.className = 'sheetThumb';
        badge.alt = '';
        badge.loading = 'lazy';
        badge.src = file.preview;
      } else {
        badge = document.createElement('span');
        badge.className = 'sheetBadge';
        badge.textContent = badgeFor(file);
      }

      const text = document.createElement('span');
      text.className = 'sheetText';
      const name = document.createElement('span');
      name.className = 'sheetName';
      name.textContent = file.name || 'File';
      const meta = document.createElement('span');
      meta.className = 'sheetMeta';
      meta.textContent = `${KIND_LABEL[kindOf(file)]} · ${formatSize(file.size)}`;
      text.append(name, meta);

      button.append(badge, text);
      button.addEventListener('click', () => {
        state.stageMotion = index > state.galleryIndex ? 'next' : (index < state.galleryIndex ? 'prev' : 'fade');
        state.galleryIndex = index;
        closeBatch();
        renderSource();
        syncFormat();
      });
      row.append(button);
      el.batchList.append(row);
    });
    if (state.files.length > shown.length) {
      const more = document.createElement('li');
      more.className = 'sheetMore';
      more.textContent = `+${state.files.length - shown.length} more in this transfer`;
      el.batchList.append(more);
    }

    const count = state.files.length;
    el.batchTitle.textContent = count === 1 ? '1 file' : `${count} files`;
    el.batchSub.textContent = breakdown();
    el.batchShare.hidden = !shareAllAvailable();
    if (!el.batchShare.hidden) {
      el.batchShare.textContent = `Save all ${count} at once…`;
    }
  };

  const openBatch = () => {
    if (state.files.length < 2) return;
    renderBatch();
    el.batchSheet.hidden = false;
    document.body.classList.add('sheetOpen');
    el.batchClose.focus();
  };

  const closeBatch = () => {
    el.batchSheet.hidden = true;
    document.body.classList.remove('sheetOpen');
    if (el.batchBar) el.batchBar.focus();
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

  // Finish is the end of the phone's part: the PC learns the code is done, and
  // the page leaves the site so the phone is back in its browser.
  const finish = () => {
    el.finish.disabled = true;
    el.finishSaved.disabled = true;
    el.finish.textContent = 'Closing…';
    markDone();
    closePage();
  };

  // iOS only paints :active while the page listens for touchstart; this
  // empty listener keeps the press feedback instant on every button.
  document.addEventListener('touchstart', () => {}, { passive: true });

  el.save.addEventListener('click', save);
  el.discard.addEventListener('click', discard);
  el.batchBar.addEventListener('click', openBatch);
  el.batchClose.addEventListener('click', closeBatch);
  el.batchSheet.addEventListener('click', (event) => {
    // The backdrop closes; the card itself must keep its taps.
    if (event.target === el.batchSheet) closeBatch();
  });
  document.addEventListener('keydown', (event) => {
    if (event.key === 'Escape' && !el.batchSheet.hidden) closeBatch();
  });
  el.saveAll.addEventListener('click', async () => {
    if (shareAllAvailable()) {
      await shareAll();
      return;
    }
    state.zip = true;
    syncFormat();
    await save();
  });
  el.originalFile.addEventListener('click', () => {
    const file = state.files[state.galleryIndex];
    if (!file || !file.original) return;
    const url = file.original;
    triggerDownload(`${url}${url.includes('?') ? '&' : '?'}download=1`, file.name || 'original.heic');
  });
  el.copyFile.addEventListener('click', async () => {
    const file = state.files[state.galleryIndex];
    if (!file) return;
    try {
      const response = await fetch(file.url, { cache: 'default' });
      const text = await response.text();
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(text);
      } else {
        // Plain http has no async clipboard; the old selection copy still works.
        const area = document.createElement('textarea');
        area.value = text;
        area.setAttribute('readonly', '');
        area.style.position = 'fixed';
        area.style.opacity = '0';
        document.body.append(area);
        area.select();
        document.execCommand('copy');
        area.remove();
      }
      el.saveHint.textContent = 'Text copied — paste it wherever you need.';
      el.saveHint.hidden = false;
    } catch {
      el.saveHint.textContent = 'Could not copy the text. Open it instead.';
      el.saveHint.hidden = false;
    }
  });
  el.batchShare.addEventListener('click', shareAll);
  el.batchZip.addEventListener('click', async () => {
    closeBatch();
    state.zip = true;
    syncFormat();
    await save();
  });
  el.openFile.addEventListener('click', () => {
    const file = state.files[state.galleryIndex];
    if (!file) return;
    const url = imageUrl(file);
    window.open(`${url}${url.includes('?') ? '&' : '?'}view=1`, '_blank', 'noopener');
  });
  if (el.oneByOne) {
    el.oneByOne.addEventListener('click', () => {
      state.zip = false;
      syncFormat();
      state.stageMotion = 'fade';
      renderSource();
      el.saveHint.textContent = 'One photo at a time. Save puts the photo on screen in your gallery, then the next one appears.';
    });
  }
  el.photoPrev.addEventListener('click', () => stepPhoto(-1));
  el.photoNext.addEventListener('click', () => stepPhoto(1));
  el.finish.addEventListener('click', finish);
  el.finishSaved.addEventListener('click', finish);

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
