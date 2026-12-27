// The picture of the sky as a control: dragging the sun sets the time of day.
import { h } from '../lib/dom.js';
import { t } from '../lib/i18n.js';
import { calm } from '../lib/motion.js';
import { can, live } from '../lib/state.js';
import { Landscape, rgba } from './landscape.js';

const HOURS_BY_KEY = {
  ArrowRight: 0.25,
  ArrowUp: 0.25,
  ArrowLeft: -0.25,
  ArrowDown: -0.25,
  PageUp: 2,
  PageDown: -2,
};
const TINT_EVERY = 120; // ms

const around = hour => ((hour % 24) + 24) % 24;

// onhour gets the hour while somebody drags, ontint the colour of the light.
export function skyScene(onhour, ontint) {
  const right = can('sky');
  const canvas = h('canvas', {
    role: 'slider',
    tabindex: right ? 0 : null,
    'aria-label': t('Time of day'),
    'aria-valuemin': 0,
    'aria-valuemax': 1439,
  });
  const context = canvas.getContext('2d', { alpha: false });
  const landscape = new Landscape(context);
  const wanted = { hour: 12, rain: 0, snow: 0, fog: 0, cloud: 0.2, wind: 0 };
  const shown = { ...wanted };
  let isFirst = true;
  let dragging = null; // where it started
  let mouse = 0;
  let pointer = 0;
  let grabbed = 0;
  let lastFrame = performance.now();
  let lastTint = 0;
  let request = 0;

  // Everything glides to its new value, the sun on the shorter way around midnight.
  function approach(seconds) {
    for (const key in wanted) {
      let distance = wanted[key] - shown[key];
      if (key === 'hour') distance = around(distance + 12) - 12;
      const pace = dragging && key === 'hour' ? 22 : 2.6;
      shown[key] += calm || isFirst ? distance : distance * Math.min(1, seconds * pace);
    }
    shown.hour = around(shown.hour);
    pointer += (mouse - pointer) * Math.min(1, seconds * 3);
    grabbed += ((dragging ? 1 : 0) - grabbed) * Math.min(1, seconds * 9);
  }

  function paint(time) {
    if (!landscape.width) return;
    const seconds = Math.max(0, Math.min(0.05, (time - lastFrame) / 1000));
    lastFrame = time;
    approach(seconds);
    const tint = landscape.paint(shown, { time, seconds, moving: !calm, pointer, grabbed });
    if (isFirst || time - lastTint > TINT_EVERY) {
      lastTint = time;
      ontint(rgba(tint));
    }
  }

  const loop = time => {
    paint(time);
    request = requestAnimationFrame(loop);
  };
  if (!calm) request = requestAnimationFrame(loop);

  // Browsers clear a canvas when its size changes, so it has to be painted again at once.
  const onSize = new ResizeObserver(([{ contentRect, devicePixelContentBoxSize }]) => {
    const { width, height } = contentRect;
    if (!width) return;
    const scale = devicePixelRatio || 1;
    const [exact] = devicePixelContentBoxSize || [];
    const fewer = Math.min(1, 2 / scale); // no more than two pixels per point
    canvas.width = Math.round((exact?.inlineSize || width * scale) * fewer);
    canvas.height = Math.round((exact?.blockSize || height * scale) * fewer);
    // The picture fills the pixels exactly. A part of one would show as a line at the edge.
    Object.assign(landscape, { width, height });
    context.setTransform(canvas.width / width, 0, 0, canvas.height / height, 0, 0);
    paint(lastFrame);
  });
  try {
    onSize.observe(canvas, { box: 'device-pixel-content-box' }); // also when the window moves to another screen
  } catch {
    onSize.observe(canvas); // Safari
  }

  function goTo(hour) {
    wanted.hour = around(hour);
    if (calm) paint(lastFrame);
    onhour(wanted.hour);
  }

  canvas.onpointermove = event => {
    const rect = canvas.getBoundingClientRect();
    mouse = (event.clientX - rect.left) / rect.width - 0.5;
    if (dragging) goTo(dragging.hour + ((event.clientX - dragging.x) / rect.width) * 24);
  };
  if (right) {
    canvas.onpointerdown = event => {
      if (!live.game || event.button > 0) return;
      dragging = { x: event.clientX, hour: wanted.hour };
      canvas.setPointerCapture(event.pointerId);
      canvas.classList.add('drag');
    };
    canvas.onpointerup = canvas.onpointercancel = () => {
      dragging = null;
      canvas.classList.remove('drag');
    };
    canvas.onkeydown = event => {
      const by = HOURS_BY_KEY[event.key];
      if (!by || !live.game) return;
      event.preventDefault();
      goTo(wanted.hour + by);
    };
  }

  return {
    el: canvas,
    isDragging: () => dragging !== null,
    set(values) {
      Object.assign(wanted, values);
      if (isFirst || calm) paint(lastFrame);
      if (landscape.width) isFirst = false;
    },
    destroy() {
      cancelAnimationFrame(request);
      onSize.disconnect();
    },
  };
}
