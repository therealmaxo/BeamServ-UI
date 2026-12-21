import { app, tick } from './app.js';
import { h, icon } from './dom.js';
import { t } from './i18n.js';
import { anim } from './motion.js';

export const iconButton = (name, label, onclick, cls = '') =>
  h('button.ib', { type: 'button', 'aria-label': label, 'data-tip': label, class: cls, onclick }, icon(name));

export const wideButton = (name, label, onclick, cls = '') =>
  h('button.wide', { type: 'button', class: cls, onclick }, icon(name), h('span', {}, label));

// For what cannot be undone: the button has to be held down until it has filled up.
export function hold(button, done, ms = 850) {
  const fill = h('i.holdfill');
  let filling = null;
  button.classList.add('hold');
  button.prepend(fill);

  const start = event => {
    const otherKey = event.type === 'keydown' && (event.repeat || !['Enter', ' '].includes(event.key));
    if (button.disabled || filling || event.button > 0 || otherKey) return;
    event.preventDefault();
    button.classList.add('holding');
    filling = fill.animate([{ '--p': 0 }, { '--p': 1 }], {
      duration: ms,
      fill: 'forwards',
      easing: 'linear',
    });
    filling.onfinish = () => {
      filling.cancel();
      filling = null;
      button.classList.remove('holding');
      anim(button, [{ transform: 'scale(.97)' }, { transform: 'none' }], 320);
      tick(true);
      done();
    };
  };

  const stop = () => {
    if (!filling) return;
    const reached = getComputedStyle(fill).getPropertyValue('--p') || 0;
    filling.onfinish = null;
    filling.cancel();
    filling = null;
    button.classList.remove('holding');
    fill.animate([{ '--p': reached }, { '--p': 0 }], { duration: 260, easing: 'ease-out' });
  };

  button.addEventListener('pointerdown', event => {
    button.setPointerCapture(event.pointerId);
    start(event);
  });
  button.addEventListener('keydown', start);
  for (const end of ['pointerup', 'pointercancel', 'lostpointercapture', 'keyup', 'blur']) {
    button.addEventListener(end, stop);
  }
  button.addEventListener('contextmenu', event => event.preventDefault());
  const x = button.getAttribute('data-tip');
  if (x) {
    button.setAttribute('data-tip', t('{x} · hold', { x }));
    button.setAttribute('aria-label', t('{x}, press and hold', { x }));
  }
  return button;
}

// Leads to the first page of the apps. In a browser there is none.
export const otherAddressButton = () =>
  app && iconButton('chevron-left', t('Another address'), () => app.start(), 'corner back');
