import { h, icon } from './dom.js';
import { anim, glide, leave } from './motion.js';

const box = () => document.getElementById('toasts');

export function toast(message, kind = 'good') {
  const shown = [...box().children].filter(el => !el._leaving);
  shown.slice(0, -1).forEach(dismiss);
  const before = shown.map(el => [el, el.getBoundingClientRect().top]);
  const el = h(
    'div.toast',
    { class: kind },
    icon(kind === 'bad' ? 'circle-alert' : 'check'),
    h('span', {}, message),
  );
  box().append(el);
  for (const [other, top] of before) {
    if (!other._leaving) glide(other, 0, top - other.getBoundingClientRect().top, 300);
  }
  anim(
    el,
    [
      { opacity: 0, transform: 'translateY(16px)' },
      { opacity: 1, transform: 'none' },
    ],
    320,
  );
  setTimeout(dismiss, kind === 'bad' ? 4200 : 2200, el);
}

function dismiss(el) {
  if (el._leaving) return;
  el._leaving = true;
  leave(el, { transform: 'translateY(8px)' });
}

export const clearToasts = () => box().replaceChildren();
