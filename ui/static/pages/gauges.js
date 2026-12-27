// The drawings of the cockpit: round gauges and the lights of a race start
import { h, layer, svg } from '../lib/dom.js';
import { anim, calm, leave } from '../lib/motion.js';

const CENTRE = 200;
const HALF_TURN = 125; // a gauge goes from -125° to 125°

const angleOf = part => -HALF_TURN + 2 * HALF_TURN * part;

function pointAt(radius, angle) {
  const radians = (angle * Math.PI) / 180;
  return [CENTRE + radius * Math.sin(radians), CENTRE - radius * Math.cos(radians)];
}

function arc(radius) {
  const [x1, y1] = pointAt(radius, -HALF_TURN);
  const [x2, y2] = pointAt(radius, HALF_TURN);
  return `M${x1} ${y1}A${radius} ${radius} 0 1 1 ${x2} ${y2}`;
}

function scale(steps, hotFrom) {
  let lines = '';
  for (let i = 0; i <= steps; i++) {
    const isBig = i % 5 === 0;
    const [x1, y1] = pointAt(182, angleOf(i / steps));
    const [x2, y2] = pointAt(isBig ? 160 : 170, angleOf(i / steps));
    const cls = `${isBig ? 'big' : ''} ${i / steps >= hotFrom ? 'hot' : ''}`;
    lines += `<line x1="${x1}" y1="${y1}" x2="${x2}" y2="${y2}" class="${cls}"/>`;
  }
  return lines;
}

// set() takes a value from 0 to 1, sweep() moves the needle all the way once like an ignition.
export function gauge(cls, steps, hotFrom) {
  const el = svg(
    '0 0 400 345',
    'dial ' + cls,
    `<path class="rail" d="${arc(192)}" pathLength="100"/>
     <path class="fill" d="${arc(192)}" pathLength="100"/>
     ${scale(steps, hotFrom)}
     <g class="needle"><path d="M197 92 200 24 203 92Z"/></g>`,
  );
  const needle = el.querySelector('.needle');
  const fill = el.querySelector('.fill');
  let value = 0;

  el.set = next => {
    value = Math.min(1, Math.max(0, next || 0));
    needle.style.transform = `rotate(${angleOf(value)}deg)`;
    fill.style.strokeDashoffset = 100 - 100 * value;
    fill.style.opacity = value > 0.004 ? 1 : 0;
  };

  el.sweep = () => {
    if (calm) return;
    const ms = 2400;
    const up = 'cubic-bezier(.45, 0, .25, 1)';
    const down = 'cubic-bezier(.5, 0, .2, 1)';
    const through = (rest, full) => [{ ...rest, easing: up }, { ...full, offset: 0.45, easing: down }, rest];
    needle.animate(
      through({ transform: `rotate(${angleOf(value)}deg)` }, { transform: `rotate(${HALF_TURN}deg)` }),
      ms,
    );
    fill.animate(through({ strokeDashoffset: 100 - 100 * value }, { strokeDashoffset: 0 }), ms);
    if (value <= 0.004) {
      const visible = { opacity: 1 };
      fill.animate(
        [{ opacity: 0 }, { ...visible, offset: 0.08 }, { ...visible, offset: 0.92 }, { opacity: 0 }],
        ms,
      );
    }
    el.querySelectorAll('line').forEach((line, i, all) => {
      const delay = (i / all.length) * 900;
      line.animate([{ opacity: 0.2 }, { opacity: 1 }], {
        duration: 500,
        delay,
        fill: 'backwards',
        easing: 'ease-out',
      });
    });
  };

  el.set(0);
  return el;
}

// Five pairs of red lights like in Formula 1. They go out when the countdown ends.
let endLights = null;

export function showStartLights(seconds, delay = 0) {
  endLights?.();
  const pairs = Array.from({ length: 5 }, () => h('i', {}, h('b'), h('b')));
  const box = h('div.lights', { 'aria-hidden': 'true' }, pairs);
  const hidden = { opacity: 0, transform: 'translateY(-140%)' };
  const timers = [];
  const at = (ms, action) => timers.push(setTimeout(action, ms));
  const finish = () => {
    timers.forEach(clearTimeout);
    endLights = null;
    leave(box, hidden, 420);
  };
  endLights = finish;
  layer().append(box);
  anim(box, [hidden, { opacity: 1, transform: 'none' }], 520);
  pairs.forEach((pair, i) => at(delay + i * seconds * 200, () => pair.classList.add('lit')));
  const end = delay + seconds * 1000;
  at(end, () => box.classList.add('go'));
  at(end + 1300, finish);
}
