(() => {
  'use strict';

  const $ = (name) => document.getElementById(name);
  const el = {
    loading: $('loading'),
    viewer: $('viewer'),
    empty: $('empty'),
    stage: $('stage'),
    video: $('video'),
    image: $('image'),
    controls: $('controls'),
    playBig: $('playBig'),
    playSmall: $('playSmall'),
    seek: $('seek'),
    cur: $('cur'),
    dur: $('dur'),
    fullBtn: $('fullBtn'),
    counter: $('counter'),
    prevBtn: $('prevBtn'),
    nextBtn: $('nextBtn'),
    rail: $('rail'),
    spinner: $('spinner'),
    title: $('title'),
    meta: $('meta'),
    download: $('download'),
    openBtn: $('openBtn'),
    revealBtn: $('revealBtn'),
    status: $('status'),
    error: $('error'),
  };

  const state = {
    videos: [],
    index: 0,
    seeking: false,
    resumeAfterSeek: false,
    switching: false,
  };

  const VIDEO_EXT = /\.(mp4|m4v|mov|webm|mkv|avi|ogv|mpe?g)$/i;
  const IMAGE_EXT = /\.(jpe?g|png|gif|webp|heic|heif|avif|bmp|tiff?)$/i;

  const isVideo = (file) => {
    const type = String(file.type || '').toLowerCase();
    if (type.startsWith('video/')) return true;
    return VIDEO_EXT.test(String(file.name || ''));
  };

  const isImage = (file) => {
    const type = String(file.type || '').toLowerCase();
    if (type.startsWith('image/')) return true;
    return IMAGE_EXT.test(String(file.name || ''));
  };

  const formatTime = (seconds) => {
    let value = Number(seconds);
    if (!Number.isFinite(value) || value < 0) value = 0;
    const total = Math.floor(value);
    const h = Math.floor(total / 3600);
    const m = Math.floor((total % 3600) / 60);
    const s = total % 60;
    const two = (n) => String(n).padStart(2, '0');
    return h > 0 ? `${h}:${two(m)}:${two(s)}` : `${m}:${two(s)}`;
  };

  const formatSize = (bytes) => {
    let value = Number(bytes) || 0;
    const units = ['B', 'KB', 'MB', 'GB', 'TB'];
    let unit = 0;
    while (value >= 1024 && unit < units.length - 1) {
      value /= 1024;
      unit += 1;
    }
    const shown = unit === 0 ? String(Math.round(value)) : value.toFixed(value >= 10 ? 1 : 2).replace(/\.?0+$/, '');
    return `${shown} ${units[unit]}`;
  };

  const formatDate = (raw) => {
    const date = new Date(raw);
    if (Number.isNaN(date.getTime())) return '';
    try {
      return date.toLocaleString(undefined, {
        month: 'short', day: 'numeric', year: 'numeric', hour: 'numeric', minute: '2-digit',
      });
    } catch {
      return date.toISOString();
    }
  };

  const current = () => state.videos[state.index];

  const say = (message) => {
    el.status.textContent = message || '';
  };

  const showError = (message) => {
    el.error.textContent = message || '';
    el.error.hidden = !message;
  };

  const syncPlayButton = () => {
    const playing = !el.video.paused && !el.video.ended;
    el.stage.classList.toggle('isPlaying', playing);
    const label = playing ? 'Pause video' : 'Play video';
    el.playBig.setAttribute('aria-label', label);
    el.playSmall.setAttribute('aria-label', label);
  };

  const syncSeek = () => {
    const duration = el.video.duration;
    if (!Number.isFinite(duration) || duration <= 0) return;
    const ratio = Math.min(1, Math.max(0, el.video.currentTime / duration));
    const seekValue = Math.round(ratio * 1000);
    if (!state.seeking) el.seek.value = String(seekValue);
    el.seek.style.setProperty('--seek', `${ratio * 100}%`);
    el.cur.textContent = formatTime(el.video.currentTime);
    el.dur.textContent = formatTime(duration);
  };

  const togglePlay = () => {
    if (!el.video.src) return;
    if (el.video.paused || el.video.ended) {
      const started = el.video.play();
      if (started && typeof started.catch === 'function') started.catch(() => {});
    } else {
      el.video.pause();
    }
  };

  // Switching videos keeps the scrubbing controls, filename, size, date and
  // download/destination actions in lockstep with the one element on stage.
  const showCurrent = (autoplay) => {
    const file = current();
    if (!file) return;
    const photo = isImage(file);
    const noun = photo ? 'photo' : 'video';
    const fallback = photo ? 'Photo' : 'Video';
    showError('');
    say('');
    state.switching = !photo;
    el.stage.classList.toggle('isImage', photo);
    el.playBig.hidden = photo;
    el.spinner.hidden = true;
    if (photo) {
      el.video.pause();
      el.video.removeAttribute('src');
      el.video.hidden = true;
      el.image.hidden = false;
      // The large preview covers HEIC and very large photos; Download still
      // hands over the original file byte for byte.
      el.image.src = file.preview || file.url;
      el.image.alt = file.name || 'Photo';
    } else {
      el.image.hidden = true;
      el.image.removeAttribute('src');
      el.image.alt = '';
      el.video.hidden = false;
      el.spinner.hidden = false;
      el.video.src = file.url;
      el.video.load();
      el.seek.value = '0';
      el.seek.style.setProperty('--seek', '0%');
      el.seek.disabled = true;
      el.cur.textContent = '0:00';
      el.dur.textContent = '0:00';
    }
    el.title.textContent = file.name || fallback;
    const parts = [];
    const when = formatDate(file.at);
    if (when) parts.push(when);
    if (file.size) parts.push(formatSize(file.size));
    if (!photo) parts.push('Original quality');
    el.meta.textContent = parts.join('  ·  ');
    document.title = `${file.name || fallback} — HandDrop`;
    el.download.href = file.url;
    el.download.setAttribute('download', file.name || noun);
    el.download.setAttribute('aria-label', `Download ${file.name || noun}`);
    el.prevBtn.disabled = false;
    el.nextBtn.disabled = false;
    el.prevBtn.setAttribute('aria-label', `Previous ${noun}`);
    el.nextBtn.setAttribute('aria-label', `Next ${noun}`);

    const multiple = state.videos.length > 1;
    el.counter.hidden = !multiple;
    el.prevBtn.hidden = !multiple;
    el.nextBtn.hidden = !multiple;
    el.rail.hidden = !multiple;
    if (multiple) {
      el.counter.textContent = `${state.index + 1} / ${state.videos.length} ${noun}s`;
      el.rail.querySelectorAll('.railChip').forEach((chip, index) => {
        chip.setAttribute('aria-current', index === state.index ? 'true' : 'false');
      });
      const active = el.rail.querySelectorAll('.railChip')[state.index];
      if (active && typeof active.scrollIntoView === 'function') {
        active.scrollIntoView({ block: 'nearest', inline: 'nearest' });
      }
    }
    if (autoplay && !photo) {
      const started = el.video.play();
      if (started && typeof started.catch === 'function') started.catch(() => {});
    }
    if (!photo) syncPlayButton();
  };

  const selectVideo = (index, keepPlaying) => {
    if (!state.videos.length) return;
    const count = state.videos.length;
    const next = ((index % count) + count) % count;
    const playing = keepPlaying || (!el.video.paused && !el.video.ended && !isImage(current()));
    state.index = next;
    showCurrent(playing);
  };

  const buildRail = () => {
    el.rail.textContent = '';
    state.videos.forEach((file, index) => {
      const chip = document.createElement('button');
      chip.type = 'button';
      chip.className = 'railChip';
      chip.title = file.name || 'Video';
      const icon = document.createElement('span');
      icon.className = 'railPlay';
      icon.innerHTML = '<svg viewBox="0 0 24 24" width="11" height="11" fill="currentColor" aria-hidden="true"><path d="M8 5.5v13a1 1 0 0 0 1.5.86l11-6.5a1 1 0 0 0 0-1.72l-11-6.5A1 1 0 0 0 8 5.5Z"/></svg>';
      const name = document.createElement('span');
      name.className = 'railName';
      name.textContent = file.name || `Video ${index + 1}`;
      chip.append(icon, name);
      chip.addEventListener('click', () => {
        if (index === state.index) return;
        selectVideo(index);
      });
      el.rail.append(chip);
    });
  };

  const postAction = (action, doneText) => {
    const file = current();
    if (!file) return;
    say('');
    fetch(`/api/received/${encodeURIComponent(file.id)}/${action}`, { method: 'POST' })
      .then((response) => response.json().catch(() => ({})).then((body) => ({ ok: response.ok, body })))
      .then(({ ok, body }) => {
        if (!ok || body.ok === false) {
          showError(body.error || 'Could not use this video.');
          return;
        }
        say(doneText);
      })
      .catch(() => showError('HandDrop is not answering on this PC.'));
  };

  el.video.addEventListener('loadedmetadata', () => {
    el.seek.disabled = false;
    syncSeek();
  });
  el.video.addEventListener('durationchange', syncSeek);
  el.video.addEventListener('timeupdate', syncSeek);
  el.video.addEventListener('play', syncPlayButton);
  el.video.addEventListener('pause', syncPlayButton);
  el.video.addEventListener('ended', () => {
    syncPlayButton();
    if (state.videos.length > 1) {
      // A finished video offers the next one without a click; the rail and
      // the arrows still let the person stay and scrub back.
      el.playBig.hidden = false;
    }
  });
  el.video.addEventListener('waiting', () => { el.spinner.hidden = false; });
  el.video.addEventListener('canplay', () => { el.spinner.hidden = true; });
  el.video.addEventListener('playing', () => {
    el.spinner.hidden = true;
    state.switching = false;
    syncPlayButton();
  });
  el.video.addEventListener('error', () => {
    // A codec the browser cannot decode still has Download and the system
    // player; explain it once instead of leaving a black rectangle.
    if (!el.video.currentSrc) return;
    el.spinner.hidden = true;
    state.switching = false;
    const file = current();
    showError(`This browser cannot play ${file ? file.name : 'this video'}. Use Download or Open in player; the original file is unchanged.`);
    el.stage.classList.remove('isPlaying');
  });

  el.video.addEventListener('click', togglePlay);
  el.playBig.addEventListener('click', togglePlay);
  el.playSmall.addEventListener('click', togglePlay);

  el.seek.addEventListener('pointerdown', () => {
    if (el.seek.disabled) return;
    state.seeking = true;
    state.resumeAfterSeek = !el.video.paused && !el.video.ended;
    el.video.pause();
  });
  const finishSeek = () => {
    if (!state.seeking) return;
    state.seeking = false;
    if (state.resumeAfterSeek) {
      state.resumeAfterSeek = false;
      const started = el.video.play();
      if (started && typeof started.catch === 'function') started.catch(() => {});
    }
  };
  el.seek.addEventListener('input', () => {
    const duration = el.video.duration;
    if (!Number.isFinite(duration) || duration <= 0) return;
    const ratio = Number(el.seek.value) / 1000;
    el.video.currentTime = Math.min(Math.max(0, ratio), 0.999) * duration;
    el.seek.style.setProperty('--seek', `${Math.min(100, Math.max(0, ratio * 100))}%`);
    el.cur.textContent = formatTime(el.video.currentTime);
  });
  el.seek.addEventListener('change', finishSeek);
  el.seek.addEventListener('pointerup', finishSeek);
  el.seek.addEventListener('pointercancel', finishSeek);
  el.seek.addEventListener('blur', finishSeek);

  el.prevBtn.addEventListener('click', () => selectVideo(state.index - 1));
  el.nextBtn.addEventListener('click', () => selectVideo(state.index + 1));

  const toggleFullscreen = () => {
    if (document.fullscreenElement) {
      document.exitFullscreen().catch(() => {});
      return;
    }
    if (typeof el.stage.requestFullscreen === 'function') {
      el.stage.requestFullscreen().catch(() => {});
    }
  };
  el.fullBtn.addEventListener('click', toggleFullscreen);
  el.image.addEventListener('click', toggleFullscreen);

  el.openBtn.addEventListener('click', () => postAction('open', 'Opened in your player.'));
  el.revealBtn.addEventListener('click', () => postAction('reveal', 'Shown in its folder.'));

  document.addEventListener('keydown', (event) => {
    if (event.defaultPrevented || event.altKey || event.ctrlKey || event.metaKey) return;
    const tag = (event.target && event.target.tagName) || '';
    if (tag === 'INPUT' && event.target !== el.seek) return;
    if (isImage(current())) {
      if (event.key === ' ' || event.key === 'f') {
        if (tag === 'BUTTON' || tag === 'A') return;
        event.preventDefault();
        toggleFullscreen();
        return;
      }
      if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
        if (state.videos.length < 2) return;
        event.preventDefault();
        selectVideo(state.index + (event.key === 'ArrowRight' ? 1 : -1));
        return;
      }
      if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
        if (state.videos.length < 2) return;
        event.preventDefault();
        selectVideo(state.index + (event.key === 'ArrowDown' ? 1 : -1));
        return;
      }
      if (event.key === 'Home') {
        selectVideo(0);
        return;
      }
    }
    if (event.key === ' ' || event.key === 'k') {
      if (tag === 'BUTTON' || tag === 'A') return;
      event.preventDefault();
      togglePlay();
      return;
    }
    if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
      if (tag === 'INPUT') return;
      event.preventDefault();
      const step = event.key === 'ArrowRight' ? 5 : -5;
      const duration = el.video.duration;
      if (!Number.isFinite(duration) || duration <= 0) return;
      el.video.currentTime = Math.min(Math.max(0, el.video.currentTime + step), Math.max(0, duration - 0.05));
      syncSeek();
      return;
    }
    if (event.key === 'ArrowUp' || event.key === 'ArrowDown') {
      if (state.videos.length < 2 || tag === 'INPUT') return;
      event.preventDefault();
      selectVideo(state.index + (event.key === 'ArrowDown' ? 1 : -1));
      return;
    }
    if (event.key === 'Home') {
      if (!Number.isFinite(el.video.duration)) return;
      el.video.currentTime = 0;
      syncSeek();
    }
  });

  const load = () => {
    fetch('/api/received', { cache: 'no-store' })
      .then((response) => response.json())
      .then((data) => {
        const all = Array.isArray(data.received) ? data.received : [];
        const wanted = new URLSearchParams(window.location.search).get('id') || '';
        const target = all.find((file) => file.id === wanted);
        // Photos and videos are separate carousels: opening a video never
        // walks into photos by accident, and a photo batch stays photos.
        const photo = Boolean(target && isImage(target));
        state.videos = all.filter(photo ? isImage : isVideo);
        el.loading.hidden = true;
        if (!state.videos.length) {
          el.empty.hidden = false;
          return;
        }
        const found = state.videos.findIndex((file) => file.id === wanted);
        state.index = found >= 0 ? found : 0;
        el.viewer.hidden = false;
        buildRail();
        showCurrent(false);
      })
      .catch(() => {
        el.loading.hidden = true;
        el.empty.hidden = false;
      });
  };

  load();
})();
