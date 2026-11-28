(() => {
  'use strict';

  const KEY = 'fotoshare.theme';
  const root = document.documentElement;
  const media = window.matchMedia('(prefers-color-scheme: dark)');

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

    const light = document.querySelector('meta[name="theme-color"][media*="light"]');
    const dark = document.querySelector('meta[name="theme-color"][media*="dark"]');
    const color = theme === 'dark' ? '#0E1310' : '#EFEDE6';
    if (light) light.content = color;
    if (dark) dark.content = color;

    for (const button of document.querySelectorAll('[data-theme-toggle]')) {
      const next = theme === 'dark' ? 'light' : 'dark';
      button.setAttribute('aria-label', `Switch to ${next} theme`);
      button.setAttribute('title', `Switch to ${next} theme`);
    }
  };

  apply(saved || (media.matches ? 'dark' : 'light'));

  if (typeof media.addEventListener === 'function') {
    media.addEventListener('change', () => {
      if (!saved) apply(media.matches ? 'dark' : 'light');
    });
  } else if (typeof media.addListener === 'function') {
    media.addListener(() => {
      if (!saved) apply(media.matches ? 'dark' : 'light');
    });
  }

  window.addEventListener('storage', (event) => {
    if (event.key !== KEY) return;
    saved = event.newValue === 'light' || event.newValue === 'dark' ? event.newValue : null;
    apply(saved || (media.matches ? 'dark' : 'light'));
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
    apply(root.dataset.theme || (saved || (media.matches ? 'dark' : 'light')));
  });
})();
