// Theme selection: Auto (follow the system), Light or Dark.
//
// The choice is stored per browser in localStorage. "Auto" is the default and
// needs no script: the dark styles apply through the prefers-color-scheme
// media query (see scss/_dark.scss). An explicit choice is applied as
// <html data-theme="light|dark">. Each page also applies the stored choice in
// a small inline <head> script, so a page never flashes in the wrong theme
// while loading.

const STORAGE_KEY = 'pat_theme';
const THEMES = ['auto', 'light', 'dark'];

export function getTheme() {
  try {
    const theme = localStorage.getItem(STORAGE_KEY);
    return THEMES.includes(theme) ? theme : 'auto';
  } catch (e) {
    return 'auto'; // Storage unavailable (e.g. sandboxed page)
  }
}

export function applyTheme(theme) {
  const root = document.documentElement;
  if (theme === 'light' || theme === 'dark') {
    root.setAttribute('data-theme', theme);
  } else {
    root.removeAttribute('data-theme');
  }
}

export function setTheme(theme) {
  if (!THEMES.includes(theme)) {
    return;
  }
  try {
    if (theme === 'auto') {
      localStorage.removeItem(STORAGE_KEY);
    } else {
      localStorage.setItem(STORAGE_KEY, theme);
    }
  } catch (e) {
    // Storage unavailable: apply for this page only.
  }
  applyTheme(theme);
}

// Keeps this page in sync when the theme is changed in another tab or window.
export function watchTheme(onChange) {
  applyTheme(getTheme());
  window.addEventListener('storage', (e) => {
    if (e.key === STORAGE_KEY || e.key === null) {
      applyTheme(getTheme());
      if (onChange) {
        onChange();
      }
    }
  });
}

// Wires up the theme choices in the Action menu: links with a
// data-theme-choice attribute, each holding a check-mark icon.
export class ThemeMenu {
  init() {
    $('[data-theme-choice]').on('click', (e) => {
      e.preventDefault();
      setTheme($(e.currentTarget).data('theme-choice'));
      this.update();
    });
    watchTheme(() => this.update());
    this.update();
  }

  update() {
    const current = getTheme();
    $('[data-theme-choice]').each((_, el) => {
      const selected = $(el).data('theme-choice') === current;
      $(el)
        .attr('aria-checked', selected ? 'true' : 'false')
        .find('.glyphicon')
        .css('visibility', selected ? 'visible' : 'hidden');
    });
  }
}
