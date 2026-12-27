import { icon, text } from './dom.js';

export const SOFT = 'cubic-bezier(.22, .8, .28, 1)';

// calm: things only fade. instant: no motion at all.
export let calm, instant;

const systemPrefersLess = matchMedia('(prefers-reduced-motion: reduce)');
const readPreference = () => {
  const { motion } = window.theme.now;
  instant = motion === 'none';
  calm = instant || motion === 'calm' || systemPrefersLess.matches;
};
addEventListener('theme', readPreference);
systemPrefersLess.addEventListener('change', readPreference);
readPreference();

export const wait = ms => new Promise(resolve => setTimeout(resolve, ms));

// Nothing stays behind after the end, so hover effects and transitions of the stylesheet keep working.
export function anim(el, frames, ms = 300, easing = SOFT, options = {}) {
  if (calm) frames = frames.map(({ opacity }) => (opacity == null ? {} : { opacity }));
  const duration = instant ? 1 : calm ? Math.min(ms, 140) : ms;
  return el.animate(frames, { duration, easing: calm ? 'linear' : easing, fill: 'backwards', ...options });
}

// Fades out where the element is right now and removes it.
export function leave(el, to = {}, ms = 200, easing = 'ease-in') {
  anim(el, [{ opacity: 0, ...to }], ms, easing, { fill: 'forwards' }).onfinish = () => el.remove();
}

// At most one movement per element. A new one replaces the old one.
const moving = new WeakMap();
export function move(el, ...args) {
  stopMoving(el);
  moving.set(el, anim(el, ...args));
}
export const stopMoving = el => moving.get(el)?.cancel();

// Glides from where the element was to where it is now.
export function glide(el, dx, dy, ms = 320) {
  move(el, [{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'none' }], ms);
}

export function shake(el) {
  const frames = [0, -6, 5, -3, 0].map(x => ({ transform: `translateX(${x}px)` }));
  anim(el, frames, 360, 'ease');
}

// Elements come in one shortly after the other.
export function enter(elements, { step = 24, x = 0, y = 10 } = {}) {
  [...elements].forEach((el, i) => {
    const frames = [
      { opacity: 0, transform: `translate(${x}px, ${y}px)` },
      { opacity: 1, transform: 'none' },
    ];
    move(el, frames, 380, SOFT, { delay: calm ? 0 : Math.min(i * step, 240) });
  });
}

// What is set in the same turn shows up right away instead of sliding there.
export function still(el) {
  el.classList.add('still');
  requestAnimationFrame(() => requestAnimationFrame(() => el.classList.remove('still')));
}

const TURN = 1400; // ms

// Turns an icon until the work is done. The last turn always ends where it began.
export async function turnDuring(el, work) {
  if (calm) return work;
  const turn = el.animate([{ transform: 'none' }, { transform: 'rotate(1turn)' }], {
    duration: TURN,
    iterations: Infinity,
  });
  try {
    return await work;
  } finally {
    const part = turn.effect.getComputedTiming().progress || 0;
    turn.cancel();
    const rest = part > 0.65 ? 2 - part : 1 - part; // enough room to slow down
    // Twice as long as at full speed, so it goes on at the speed it had
    el.animate([{ transform: `rotate(${part}turn)` }, { transform: `rotate(${part + rest}turn)` }], {
      duration: rest * TURN * 2,
      easing: 'cubic-bezier(.33, .667, .667, 1)',
    });
  }
}

export function setIcon(holder, name) {
  const old = holder.querySelector('svg.i');
  if (!old || old.dataset.name === name) return;
  const next = icon(name, old.getAttribute('class').replace(/^i ?/, ''));
  old.replaceWith(next);
  anim(
    next,
    [
      { transform: 'scale(.8)', opacity: 0 },
      { transform: 'none', opacity: 1 },
    ],
    240,
  );
}

// ---------------------------------------------------------------- Numbers that count up

const counters = new WeakMap();

export const startCountAt = (el, value) => counters.set(el, { value });

export function countTo(el, target, format = Math.round) {
  const from = counters.get(el)?.value ?? 0;
  if (counters.get(el)?.target === target) return;
  const counter = { value: from, target };
  counters.set(el, counter);
  if (calm || document.hidden) {
    counter.value = target;
    text(el, format(target));
    return;
  }
  const start = performance.now();
  const frame = now => {
    if (counters.get(el) !== counter) return;
    const progress = Math.min(1, (now - start) / 700);
    counter.value = from + (target - from) * (1 - (1 - progress) ** 4);
    text(el, format(counter.value));
    if (progress < 1) requestAnimationFrame(frame);
  };
  frame(start);
}
