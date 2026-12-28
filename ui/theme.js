'use strict';

// Тема оформления: auto (как в Windows) | light | dark. Скрипт стоит в <head>
// без defer, чтобы цвета встали до первой отрисовки; выбор хранится в
// настройках программы, а здесь - его копия в localStorage.
(function () {
  const mq = window.matchMedia('(prefers-color-scheme: light)');
  const initial = new URLSearchParams(location.hash.slice(1)).get('theme');
  let pref = 'auto';
  if (['auto', 'light', 'dark'].includes(initial)) {
    pref = initial;
    try { localStorage.setItem('theme', pref); } catch (e) { /* без хранилища */ }
  } else {
    try { pref = localStorage.getItem('theme') || 'auto'; } catch (e) { /* без хранилища */ }
  }

  function syncCaption(theme) {
    if (typeof window.mejSetCaption !== 'function') return;
    const css = getComputedStyle(document.documentElement);
    const bg = css.getPropertyValue('--bg').trim();
    const text = css.getPropertyValue('--text').trim();
    if (![bg, text].every(c => /^#[0-9a-f]{6}$/i.test(c))) return;
    window.mejSetCaption(theme === 'dark', parseInt(bg.slice(1), 16), parseInt(text.slice(1), 16));
  }

  function apply() {
    const t = pref === 'light' || pref === 'dark' ? pref : (mq.matches ? 'light' : 'dark');
    document.documentElement.setAttribute('data-theme', t);
    syncCaption(t);
  }

  window.mejTheme = {
    set(p) {
      pref = p === 'light' || p === 'dark' ? p : 'auto';
      try { localStorage.setItem('theme', pref); } catch (e) { /* без хранилища */ }
      apply();
    },
  };
  mq.addEventListener('change', apply);
  // на случай, если окно в фоне не получило смену темы Windows
  window.addEventListener('focus', apply);
  document.addEventListener('visibilitychange', apply);
  apply();
})();
