// A line over time: hover, touch or the arrow keys read single points.
import { h, text } from './dom.js';
import { locale } from './i18n.js';
import { anim, calm, SOFT } from './motion.js';

const SVG = 'http://www.w3.org/2000/svg';
const DAY = 86400;
const LEFT = 46; // room for the numbers
const RIGHT = 10;
const TOP = 10;
const BOTTOM = 24;

const shape = (name, attributes = {}) => {
  const el = document.createElementNS(SVG, name);
  for (const [key, value] of Object.entries(attributes)) el.setAttribute(key, value);
  return el;
};

// 0, 5, 10 or 0, 200, 400: clean numbers up to the highest value
function ticksFor(highest, whole) {
  const rough = Math.max(highest, whole ? 1 : 1e-9) / 3.4;
  const power = 10 ** Math.floor(Math.log10(rough));
  let step = [1, 2, 2.5, 5, 10].map(n => n * power).find(n => n >= rough);
  if (whole) step = Math.max(1, Math.ceil(step));
  const ticks = [0];
  while (ticks.at(-1) < highest) ticks.push(ticks.at(-1) + step);
  if (ticks.length < 2) ticks.push(step);
  return ticks;
}

const formatter = options => {
  const format = new Intl.DateTimeFormat(locale, options);
  return at => format.format(at * 1000);
};
const hourText = formatter({ hour: '2-digit', minute: '2-digit' });
const weekdayText = formatter({ weekday: 'short' });
const dayText = formatter({ day: 'numeric', month: 'short' });
const monthText = formatter({ month: 'short' });
const fullText = formatter({
  weekday: 'short',
  day: 'numeric',
  month: 'short',
  hour: '2-digit',
  minute: '2-digit',
});
const fullDay = formatter({ weekday: 'short', day: 'numeric', month: 'long' });

export const pointTime = (at, step) => (step >= DAY ? fullDay(at) : fullText(at));

// Places on the time axis where something new begins: an hour, a day or a month
function marksBetween(from, to, room) {
  const span = to - from;
  const marks = [];
  const date = new Date(from * 1000);
  if (span <= 2 * DAY) {
    const hours = [1, 2, 3, 6, 12].find(n => span / 3600 / n <= room) || 24;
    date.setMinutes(0, 0, 0);
    for (; date / 1000 <= to; date.setHours(date.getHours() + 1))
      if (date.getHours() % hours === 0 && date / 1000 >= from)
        marks.push([date / 1000, hourText(date / 1000)]);
    return marks;
  }
  if (span > 100 * DAY) {
    const months = Math.max(1, Math.ceil(12 / room));
    date.setHours(0, 0, 0, 0);
    date.setDate(1);
    for (; date / 1000 <= to; date.setMonth(date.getMonth() + 1))
      if (date.getMonth() % months === 0 && date / 1000 >= from)
        marks.push([date / 1000, monthText(date / 1000)]);
    return marks;
  }
  const days = Math.max(1, Math.ceil(span / DAY / room));
  date.setHours(0, 0, 0, 0);
  for (let i = 0; date / 1000 <= to; date.setDate(date.getDate() + 1), i++)
    if (i % days === 0 && date / 1000 >= from)
      marks.push([date / 1000, (span <= 8 * DAY ? weekdayText : dayText)(date / 1000)]);
  return marks;
}

// read(point) gives the lines of the box beside the pointer: [[value, name], …], the first one is the most important.
export function lineChart({ label, value, read, format = String, whole = false, atLeast = 0 }) {
  const svg = shape('svg', { class: 'plot', 'aria-hidden': 'true' });
  const box = h('div.readout', { hidden: true });
  const el = h('div.chart', { tabindex: 0, role: 'img', 'aria-label': label }, svg, box);
  const spoken = h('span.spoken', { 'aria-live': 'polite' });
  el.append(spoken);
  let data = null;
  let chosen = -1;
  let toX;
  let toY;
  let cross;
  let dot;

  function draw() {
    const width = el.clientWidth;
    const height = el.clientHeight;
    if (!data || !width || !height) return;
    const { points, from, to, step, gap } = data;
    const values = points.map(value);
    const ticks = ticksFor(Math.max(atLeast, ...values), whole);
    const bottom = height - BOTTOM;
    toX = at => LEFT + ((at - from) / (to - from)) * (width - LEFT - RIGHT);
    toY = v => bottom - (v / ticks.at(-1)) * (bottom - TOP);
    svg.setAttribute('viewBox', `0 0 ${width} ${height}`);
    const grid = shape('g', { class: 'grid' });
    for (const tick of ticks) {
      grid.append(shape('line', { x1: LEFT, x2: width - RIGHT, y1: toY(tick), y2: toY(tick) }));
      const name = shape('text', { x: LEFT - 9, y: toY(tick) + 4, 'text-anchor': 'end' });
      name.textContent = format(tick);
      grid.append(name);
    }
    for (const [at, words] of marksBetween(from, to, Math.max(2, Math.floor((width - LEFT) / 62)))) {
      const x = toX(at);
      if (x > width - RIGHT - 12 || x < LEFT + 8) continue;
      const name = shape('text', { x, y: height - 5, 'text-anchor': 'middle' });
      name.textContent = words;
      grid.append(name);
    }

    // Where nothing was recorded, the line has a gap
    const runs = [];
    points.forEach((point, i) => {
      if (!i || point.at - points[i - 1].at > gap) runs.push([]);
      runs.at(-1).push([toX(Math.min(to, Math.max(from, point.at + step / 2))), toY(values[i])]);
    });
    const line = runs
      .map(
        run =>
          'M' +
          (run.length > 1 ? run : [run[0], [run[0][0] + 1.5, run[0][1]]])
            .map(([x, y]) => `${x.toFixed(1)} ${y.toFixed(1)}`)
            .join('L'),
      )
      .join('');
    const area = runs
      .map(
        run =>
          `M${run[0][0].toFixed(1)} ${bottom}L` +
          run.map(([x, y]) => `${x.toFixed(1)} ${y.toFixed(1)}`).join('L') +
          `L${run.at(-1)[0].toFixed(1)} ${bottom}Z`,
      )
      .join('');
    const marks = shape('g', { class: 'marks' });
    marks.append(shape('path', { class: 'area', d: area }), shape('path', { class: 'line', d: line }));
    cross = shape('line', { class: 'cross', y1: TOP, y2: bottom, visibility: 'hidden' });
    dot = shape('circle', { class: 'dot', r: 4.5, visibility: 'hidden' });
    svg.replaceChildren(grid, cross, marks, dot);
    if (chosen >= 0) choose(Math.min(chosen, points.length - 1));
  }

  function choose(index, aloud = false) {
    chosen = index;
    const point = data?.points[index];
    const isOn = !!point;
    box.hidden = !isOn;
    for (const mark of [cross, dot]) mark?.setAttribute('visibility', isOn ? 'visible' : 'hidden');
    if (!isOn) return;
    const x = toX(Math.min(data.to, Math.max(data.from, point.at + data.step / 2)));
    const y = toY(value(point));
    cross.setAttribute('x1', x);
    cross.setAttribute('x2', x);
    dot.setAttribute('cx', x);
    dot.setAttribute('cy', y);
    const lines = read(point);
    const when = pointTime(point.at, data.step);
    box.replaceChildren(
      ...lines.map(([number, name], i) =>
        h('div', { class: i ? '' : 'main' }, h('b', {}, number), h('span', {}, name)),
      ),
      h('small', {}, when),
    );
    const isRight = x > el.clientWidth / 2;
    box.style.transform = `translate(${isRight ? x - box.offsetWidth - 14 : x + 14}px, ${Math.max(0, Math.min(y - 24, el.clientHeight - BOTTOM - box.offsetHeight))}px)`;
    if (aloud) text(spoken, `${when}: ${lines.map(([number, name]) => `${number} ${name}`).join(', ')}`);
  }

  function chooseAt(event) {
    if (!data?.points.length || !toX) return;
    const x = event.clientX - el.getBoundingClientRect().left;
    let nearest = 0;
    data.points.forEach((point, i) => {
      if (
        Math.abs(toX(point.at + data.step / 2) - x) <
        Math.abs(toX(data.points[nearest].at + data.step / 2) - x)
      )
        nearest = i;
    });
    choose(nearest);
  }
  el.addEventListener('pointermove', chooseAt);
  el.addEventListener('pointerdown', chooseAt);
  el.addEventListener('pointerleave', () => choose(-1));
  el.addEventListener('pointercancel', () => choose(-1));
  el.addEventListener('blur', () => choose(-1));
  el.addEventListener('keydown', event => {
    const by = { ArrowLeft: -1, ArrowRight: 1 }[event.key];
    if (!by || !data?.points.length) return;
    event.preventDefault();
    event.stopPropagation(); // the pages of a list listen to these keys as well
    const last = data.points.length - 1;
    choose(chosen < 0 ? last : Math.min(last, Math.max(0, chosen + by)), true);
  });
  const onSize = new ResizeObserver(draw);
  onSize.observe(el);

  // { points, from, to, step, gap }: seconds between two points and from when on the line is broken. A new period is uncovered from the left, a refresh just appears.
  el.set = (next, isNew = false) => {
    data = next;
    if (isNew) chosen = -1;
    box.hidden = chosen < 0;
    draw();
    const marks = svg.querySelector('.marks');
    if (isNew && marks && !calm)
      anim(marks, [{ clipPath: 'inset(-10px 100% 0 0)' }, { clipPath: 'inset(-10px 0 0 0)' }], 900, SOFT);
  };
  el.destroy = () => onSize.disconnect();
  return el;
}

// Bars from the longest to the shortest: [{ name, amount, detail }]
export function ranking(rows) {
  const most = Math.max(...rows.map(row => row.amount), 1e-9);
  return h(
    'ol.ranking',
    {},
    rows.map(({ name, amount, detail }) =>
      h(
        'li',
        {},
        h('span.name', {}, name),
        h('span.num', {}, detail),
        h('i.bar-rail', {}, h('i', { style: { width: Math.max(0.6, (amount / most) * 100) + '%' } })),
      ),
    ),
  );
}
