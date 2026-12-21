// Shows the text of data-tip next to whatever the mouse or the keyboard points at.
import { h, layer } from './dom.js';
import { anim, leave } from './motion.js';

const GAP = 8;
let pointedAt = null;
let timer = 0;
let tip = null;
let hiddenAt = 0;

export function hideTooltip() {
  clearTimeout(timer);
  if (!tip) return;
  leave(tip, {}, 100);
  tip = null;
  hiddenAt = Date.now();
}

function show(el) {
  const label = el.getAttribute('data-tip');
  const nav = el.closest('.nav');
  const namesVisible = nav?.parentElement.classList.contains('open');
  if (!label || !el.isConnected || namesVisible) return;
  tip = h('div.tip', { 'aria-hidden': 'true' }, label);
  layer().append(tip);
  const { x, y, from } = nav ? besides(el) : aboveOrBelow(el);
  tip.style.left = Math.round(x) + 'px';
  tip.style.top = Math.round(y) + 'px';
  anim(
    tip,
    [
      { opacity: 0, transform: from },
      { opacity: 1, transform: 'none' },
    ],
    140,
  );
}

function besides(el) {
  const r = el.getBoundingClientRect();
  return { x: r.right + 14, y: r.top + (r.height - tip.offsetHeight) / 2, from: 'translateX(-4px)' };
}

function aboveOrBelow(el) {
  const r = el.getBoundingClientRect();
  const centred = r.left + (r.width - tip.offsetWidth) / 2;
  const x = Math.max(GAP, Math.min(innerWidth - tip.offsetWidth - GAP, centred));
  const fitsAbove = r.top > tip.offsetHeight + 2 * GAP;
  return fitsAbove
    ? { x, y: r.top - tip.offsetHeight - GAP, from: 'translateY(4px)' }
    : { x, y: r.bottom + GAP, from: 'translateY(-4px)' };
}

addEventListener('pointerover', event => {
  const el = event.pointerType === 'touch' ? null : event.target.closest?.('[data-tip]');
  if (el === pointedAt) return;
  hideTooltip();
  pointedAt = el;
  const justSawOne = Date.now() - hiddenAt < 250;
  if (el) timer = setTimeout(show, justSawOne ? 40 : 380, el);
});
addEventListener('focusin', event => {
  hideTooltip();
  if (event.target.matches('[data-tip]:focus-visible')) timer = setTimeout(show, 250, event.target);
});
addEventListener('focusout', hideTooltip);
addEventListener('pointerdown', hideTooltip, true);
addEventListener('scroll', hideTooltip, true);
