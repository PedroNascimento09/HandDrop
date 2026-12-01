(() => {
  'use strict';

  const KEY = 'handdrop.theme';
  const root = document.documentElement;
  const media = window.matchMedia('(prefers-color-scheme: dark)');
  // The desktop injects its current mode before this file. That pairing is the
  // default for every visit; a tap on the page toggle still overrides it until
  // the next reload.
  const host = window.HANDDROP_THEME === 'light' || window.HANDDROP_THEME === 'dark'
    ? window.HANDDROP_THEME
    : null;

  let saved = null;
  try {
    const value = localStorage.getItem(KEY);
    if (value === 'light' || value === 'dark') saved = value;
  } catch {
    saved = null;
  }

  const apply = (theme) => {
    root.dataset.theme = theme;
    root.style.colorScheme = theme;

    // The status bar takes the page's own background, read from the token that
    // was just switched. A hard-coded pair drifted from tokens.css once
    // already; this cannot.
    const background = getComputedStyle(root).getPropertyValue('--bg').trim();
    const color = background || (theme === 'dark' ? '#12110E' : '#F6F0E4');
    const light = document.querySelector('meta[name="theme-color"][media*="light"]');
    const dark = document.querySelector('meta[name="theme-color"][media*="dark"]');
    if (light) light.content = color;
    if (dark) dark.content = color;

    for (const button of document.querySelectorAll('[data-theme-toggle]')) {
      const next = theme === 'dark' ? 'light' : 'dark';
      button.setAttribute('aria-label', `Switch to ${next} theme`);
      button.setAttribute('title', `Switch to ${next} theme`);
    }
  };

  apply(host || saved || (media.matches ? 'dark' : 'light'));

  if (typeof media.addEventListener === 'function') {
    media.addEventListener('change', () => {
      if (!host && !saved) apply(media.matches ? 'dark' : 'light');
    });
  } else if (typeof media.addListener === 'function') {
    media.addListener(() => {
      if (!host && !saved) apply(media.matches ? 'dark' : 'light');
    });
  }

  window.addEventListener('storage', (event) => {
    if (event.key !== KEY) return;
    saved = event.newValue === 'light' || event.newValue === 'dark' ? event.newValue : null;
    apply(host || saved || (media.matches ? 'dark' : 'light'));
  });

  document.addEventListener('DOMContentLoaded', () => {
    for (const button of document.querySelectorAll('[data-theme-toggle]')) {
      button.addEventListener('click', () => {
        const next = root.dataset.theme === 'dark' ? 'light' : 'dark';
        saved = next;
        try { localStorage.setItem(KEY, next); } catch { /* storage may be disabled */ }
        apply(next);
      });
    }
    apply(host || root.dataset.theme || (saved || (media.matches ? 'dark' : 'light')));
  });
})();
