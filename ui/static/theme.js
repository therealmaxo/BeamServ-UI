// Runs before the first paint, so that the chosen colours do not flash in later.
(() => {
  const KEY = 'look';
  const root = document.documentElement;

  const stored = () => {
    try {
      return JSON.parse(localStorage.getItem(KEY)) || {};
    } catch {
      return {};
    }
  };

  // Relative luminance as defined by WCAG, to decide between dark and light text on the accent colour
  const luminance = hex => {
    const [r, g, b] = [1, 3, 5]
      .map(i => parseInt(hex.slice(i, i + 2), 16) / 255)
      .map(v => (v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
    return 0.2126 * r + 0.7152 * g + 0.0722 * b;
  };

  const theme = (window.theme = {
    now: {},
    apply(prefs) {
      theme.now = prefs;
      const accent = /^#[0-9a-f]{6}$/.test(prefs.accent) ? prefs.accent : '#ff1f2d';
      root.style.setProperty('--accent', accent);
      root.style.setProperty('--on-accent', luminance(accent) > 0.36 ? '#0b0b0d' : '#fff');
      root.dataset.tone = prefs.tone || 'black';
      root.dataset.motion = prefs.motion || 'full';
      root.dataset.corners = prefs.corners || 'round';
      dispatchEvent(new Event('theme'));
    },
    keep(prefs) {
      try {
        localStorage.setItem(KEY, JSON.stringify(prefs));
      } catch {
        // storage is blocked
      }
      theme.apply(prefs);
    },
  });
  theme.apply(stored());
})();
