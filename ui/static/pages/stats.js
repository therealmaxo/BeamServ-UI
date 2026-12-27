// What happened on the server so far
import { api, ofServer } from '../lib/api.js';
import { iconButton } from '../lib/buttons.js';
import { lineChart, pointTime, ranking } from '../lib/chart.js';
import { add, h, icon, text } from '../lib/dom.js';
import { ago, dateText, duration, now, readable, size } from '../lib/format.js';
import { decimal, locale, plural, t } from '../lib/i18n.js';
import { nameOfMap } from '../lib/maps.js';
import { countTo } from '../lib/motion.js';
import { empty } from '../lib/parts.js';
import { openSheet } from '../lib/sheet.js';
import { segment, tabs, textOptions } from '../lib/tabs.js';
import { showPlayer } from './player.js';

const REFRESH = 60_000;
const SHOWN_NAMES = 8;
const DAY = 86400;

const one = value => decimal((Math.round(value * 10) / 10).toFixed(value < 10 && value % 1 ? 1 : 0));
const percent = value => Math.round(value) + ' %';
const share = value =>
  decimal((Math.floor(value * 1000) / 10).toFixed(value > 0.9 && value < 1 ? 1 : 0)) + ' %';
const gigabytes = bytes => decimal((bytes / 1e9).toFixed(1)) + ' ' + t('GB');
const hoursOf = seconds => (seconds >= DAY ? `${Math.round(seconds / 3600)} ${t('h')}` : duration(seconds));
const mapName = id => nameOfMap(`/levels/${id}/info.json`);

let period = 'week'; // stays while the website is open

const PERIODS = [
  ['day', t('Day')],
  ['week', t('Week')],
  ['month', t('Month')],
  ['year', t('Year')],
];

const EVENTS = {
  start: ['power', () => t('Server started')],
  stop: ['square', () => t('Server stopped')],
  map: ['map', id => t('Map changed to {x}', { x: mapName(id) })],
  mods: ['package', n => (n > 0 ? t('Mods added: {n}', { n: +n }) : t('Mods removed: {n}', { n: -n }))],
  slots: ['users', n => t('Slots changed to {n}', { n })],
  record: ['trophy', n => t('New record, players at once: {n}', { n })],
};

const PLAYERS = {
  icon: 'users',
  whole: true,
  atLeast: 4,
  format: one,
  value: p => p.playersMax,
  columns: [t('at most'), t('on average')],
  read: p => [
    [p.playersMax, t('at most')],
    [one(p.players), t('on average')],
  ],
};

const loadStats = of => api(ofServer(`stats?period=${of}&shift=${-new Date().getTimezoneOffset()}`));

// The players of a period on their own, for the cockpit
export function playersOver(of, title) {
  const plot = lineChart({ label: title, ...PLAYERS });
  const el = h('section.board', {}, h('header', {}, icon('users'), h('h2', {}, title)), plot);
  let isNew = true;
  const load = async () => {
    if (document.hidden || !el.offsetWidth) return;
    const data = await loadStats(of).catch(() => null);
    if (data) plot.set({ ...data, gap: data.step * 1.6 }, isNew);
    if (data) isNew = false;
  };
  const timer = setInterval(load, REFRESH);
  const onSize = new ResizeObserver(() => isNew && load()); // it is hidden where there is no room
  onSize.observe(el);
  return {
    el,
    destroy() {
      clearInterval(timer);
      onSize.disconnect();
      plot.destroy();
    },
  };
}

export default {
  id: 'stats',
  title: t('Statistics'),
  icon: 'chart-line',
  mount(root) {
    let data = null;
    let isGone = false;

    const periods = segment(
      textOptions(PERIODS),
      value => {
        period = value;
        load(true);
      },
      { label: t('Period') },
    );
    periods.set(period);

    const charts = [];
    const chart = options => {
      const plot = lineChart({ label: options.title, ...options });
      const symbol = options.icon;
      const asTable = iconButton('table', t('As a table'), () => showTable(options, data), 'small');
      const board = h(
        'section.board',
        {},
        h('header', {}, icon(symbol), h('h2', {}, options.title), h('span.sum.num'), asTable),
        plot,
      );
      charts.push({ ...options, plot, board });
      return board;
    };
    const playersChart = chart({ title: t('Players'), ...PLAYERS });
    const processor = chart({
      title: 'CPU',
      icon: 'cpu',
      atLeast: 20,
      format: percent,
      value: p => p.cpu,
      columns: [t('on average'), t('at most')],
      read: p => [
        [percent(p.cpu), t('on average')],
        [percent(p.cpuMax), t('at most')],
      ],
    });
    const memory = chart({
      title: 'RAM',
      icon: 'memory-stick',
      atLeast: 1e9,
      format: v => decimal(+(v / 1e9).toFixed(1)) + (v ? ' ' + t('GB') : ''),
      value: p => p.memory,
      columns: [t('on average')],
      read: p => [[gigabytes(p.memory), t('on average')]],
    });
    const uptime = chart({
      title: t('Uptime'),
      icon: 'power',
      atLeast: 1,
      format: v => percent(v * 100),
      value: p => p.up,
      columns: [t('Uptime')],
      read: p => [[share(p.up), t('of the time')]],
    });
    const cars = chart({
      title: t('Cars'),
      icon: 'car-front',
      whole: true,
      atLeast: 4,
      format: one,
      value: p => p.cars,
      columns: [t('on average')],
      read: p => [[one(p.cars), t('on average')]],
    });
    const room = chart({
      title: t('Size of the mods'),
      icon: 'hard-drive',
      of: 'storage',
      atLeast: 1e9,
      format: v => decimal(+(v / 1e9).toFixed(1)) + (v ? ' ' + t('GB') : ''),
      value: p => p.size,
      columns: [t('Size'), t('Mods'), t('free')],
      read: p => [
        [gigabytes(p.size), plural(p.mods, '{n} mod', '{n} mods')],
        ...(p.free > 0 ? [[size(p.free), t('free')]] : []),
      ],
    });

    // ---------------------------------------------------------------- Numbers

    const tile = (symbol, label, format) => {
      const value = h('b.big');
      const change = h('small.change');
      const el = h('div.figure', {}, h('small', {}, icon(symbol), label), value, change);
      return Object.assign(el, {
        set(number, before, comparable) {
          countTo(value, number, format);
          const by = comparable && before > 0 ? Math.round((number / before - 1) * 100) : null;
          text(
            change,
            by === null ? '' : by === 0 ? t('as before') : `${by > 0 ? '+' : '−'}${Math.abs(by)} %`,
          );
          change.classList.toggle('up', by > 0);
        },
        note: line => text(change, line),
      });
    };
    const playtime = tile('clock', t('Time played'), hoursOf);
    const visitors = tile('users', t('Different players'), Math.round);
    const visits = tile('log-in', t('Visits'), Math.round);
    const most = tile('trophy', t('Most at once'), Math.round);
    const online = tile('power', t('Uptime'), v => share(v));
    const tiles = h('section.figures', {}, playtime, visitors, visits, most, online);

    // ---------------------------------------------------------------- Lists

    const list = (symbol, title, more) => {
      const rows = h('div.rows');
      const all = iconButton('ellipsis', t('Show all'), () => more?.(), 'small');
      const el = h(
        'section.board.names',
        {},
        h('header', {}, icon(symbol), h('h2', {}, title), more && all),
        rows,
      );
      return Object.assign(el, {
        set(items, line) {
          all.hidden = items.length <= SHOWN_NAMES;
          rows.replaceChildren(
            items.length
              ? ranking(items.slice(0, SHOWN_NAMES).map(line))
              : empty(symbol, t('Nothing recorded yet')),
          );
        },
      });
    };
    const byTime = (x, name = x.name) => ({ name, amount: x.seconds, detail: hoursOf(x.seconds) });
    const playerLine = x =>
      byTime(x, h('button', { type: 'button', onclick: () => showPlayer(x.name) }, x.name));
    const topPlayers = list('trophy', t('Most time on the server'), () => showVisitors(data));
    const topCars = list('car-front', t('Favourite cars'), () =>
      showShares(t('Favourite cars'), data.cars, readable),
    );
    const topMaps = list('map', t('Maps'), () => showShares(t('Maps'), data.maps, mapName));

    const week = weekMap();
    const events = h('ol.events');
    const noEvents = empty('clock', t('Nothing recorded yet'));

    const view = (id, symbol, label, ...content) => ({
      id,
      icon: symbol,
      label,
      el: h('div.boards', {}, ...content),
    });
    playersChart.classList.add('full');
    const views = [
      view('players', 'users', t('Players'), tiles, playersChart, topPlayers, week.el),
      view('machine', 'cpu', t('Server'), processor, memory, uptime, room),
      view('cars', 'car-front', t('Cars and maps'), cars, topCars, topMaps),
      view('history', 'clock', t('History'), h('section.board.full', {}, events, noEvents)),
    ];
    views[2].el.firstChild.classList.add('full');

    const hint = h('p.hint', { hidden: true });
    const body = h('div.statsbody', {}, ...views.map(v => v.el));
    root.append(h('section.bar', {}, tabs('stats', views), periods), hint, body);

    // ---------------------------------------------------------------- Loading

    let asked = 0;
    async function load(isNew = false) {
      const mine = ++asked;
      if (isNew) body.classList.add('waiting');
      const answer = await loadStats(period).catch(error => ({ error }));
      if (isGone || mine !== asked) return;
      body.classList.remove('waiting');
      if (answer.error) {
        hint.hidden = false;
        text(hint, answer.error.message);
        return;
      }
      draw(answer, isNew || !data);
    }

    function draw(answer, isNew) {
      data = answer;
      const { totals, before, points, from, to, step } = data;
      const isYoung = !totals.since || now() - totals.since < 2 * 3600;
      hint.hidden = !data.off && !isYoung;
      text(
        hint,
        data.off
          ? t('Recording is switched off')
          : t('Recording has just begun. This page fills up by itself.'),
      );
      // Without a whole period before this one there is nothing to compare with
      const comparable = totals.since > 0 && totals.since <= from - (to - from);
      playtime.set(totals.seconds, before.seconds, comparable);
      visitors.set(totals.visitors, before.visitors, comparable);
      if (totals.new) visitors.note(t('{n} of them new', { n: totals.new }));
      visits.set(totals.visits, before.visits, comparable);
      most.set(totals.playersMax, before.playersMax, comparable);
      online.set(totals.up, 0, false);

      for (const { plot, of } of charts) {
        // The storage is looked at less often than the rest
        const rows = of ? data[of] : points;
        plot.set({ points: rows, from, to, step, gap: of ? 2 * DAY : step * 1.6 }, isNew);
      }
      topPlayers.set(data.visitors, playerLine);
      topCars.set(data.cars, x => byTime(x, readable(x.name)));
      topMaps.set(data.maps, x => byTime(x, mapName(x.name)));
      week.set(data.week);
      noEvents.hidden = data.events.length > 0;
      events.replaceChildren(
        ...data.events
          .filter(event => EVENTS[event.kind])
          .map(({ at, kind, detail }) => {
            const [symbol, line] = EVENTS[kind];
            return h(
              'li',
              { 'data-kind': kind },
              icon(symbol),
              h('span', {}, line(detail)),
              h('small.num', { 'data-tip': ago(at) }, dateText(at)),
            );
          }),
      );
    }

    load(true);
    const timer = setInterval(() => document.hidden || load(), REFRESH);
    return {
      destroy() {
        isGone = true;
        clearInterval(timer);
        charts.forEach(({ plot }) => plot.destroy());
      },
    };
  },
};

// ---------------------------------------------------------------- When people play

// A row for every weekday, a column for every hour. The fuller, the brighter.
function weekMap() {
  const readout = h('span.sum.num');
  const grid = h('div.weekmap', { role: 'img', 'aria-label': t('When most people play') });
  const el = h(
    'section.board',
    {},
    h('header', {}, icon('clock'), h('h2', {}, t('When most people play')), readout),
    grid,
  );
  const weekday = new Intl.DateTimeFormat(locale, { weekday: 'short', timeZone: 'UTC' });
  const nameOf = day => weekday.format(new Date(Date.UTC(2024, 0, 7 + day))); // a Sunday
  const hour = n => `${String(n).padStart(2, '0')}:00`;
  const show = cell => text(readout, cell?.dataset.read || '');
  grid.addEventListener('pointerover', event => show(event.target.closest('[data-read]')));
  grid.addEventListener('pointerleave', () => show(null));

  return {
    el,
    set(week) {
      const most = Math.max(0.5, ...week.flat());
      const cells = [];
      for (let i = 0; i < 7; i++) {
        const day = (i + 1) % 7; // the week begins on Monday
        cells.push(h('small', {}, nameOf(day)));
        week[day].forEach((players, at) => {
          const known = players >= 0;
          cells.push(
            h('i', {
              class: known ? '' : 'none',
              style: { '--part': known ? Math.sqrt(players / most) : 0 },
              'data-read': `${nameOf(day)} ${hour(at)} · ${known ? t('{n} on average', { n: one(players) }) : '–'}`,
            }),
          );
        });
      }
      cells.push(
        h('small'),
        ...[0, 6, 12, 18].map(n =>
          h('small.hour', { style: { 'grid-column': `${n + 2} / span 6` } }, hour(n)),
        ),
      );
      grid.replaceChildren(...cells);
    },
  };
}

// ---------------------------------------------------------------- Everything in rows

const table = (names, rows) =>
  h(
    'div.tablebox',
    {},
    h(
      'table',
      {},
      h(
        'thead',
        {},
        h(
          'tr',
          {},
          names.map(name => h('th', {}, name)),
        ),
      ),
      h(
        'tbody',
        {},
        rows.map(row =>
          h(
            'tr',
            {},
            row.map(cell => h('td', {}, cell)),
          ),
        ),
      ),
    ),
  );

function showTable({ title, icon: symbol, of, columns, read }, data) {
  if (!data) return;
  const { step } = data;
  openSheet(title, body => {
    const rows = [...data[of || 'points']].reverse().map(p => {
      const values =
        of === 'storage'
          ? [gigabytes(p.size), p.mods, p.free > 0 ? size(p.free) : '–']
          : read(p).map(([value]) => value);
      return [pointTime(p.at, step), ...values];
    });
    add(
      body,
      h('h2', {}, icon(symbol), title),
      rows.length ? table([t('Time|when'), ...columns], rows) : empty(symbol, t('Nothing recorded yet')),
    );
  });
}

function showVisitors({ visitors }) {
  openSheet(t('Most time on the server'), body => {
    const rows = visitors.map(x => [
      h('button', { type: 'button', onclick: () => showPlayer(x.name) }, x.name),
      hoursOf(x.seconds),
      x.visits,
      hoursOf(x.longest),
      x.car ? readable(x.car) : '–',
      ago(x.last),
    ]);
    add(
      body,
      h('h2', {}, icon('trophy'), t('Most time on the server')),
      table(
        [t('Player'), t('Time played'), t('Visits'), t('Longest visit'), t('Favourite car'), t('Last here')],
        rows,
      ),
    );
  });
}

function showShares(title, shares, nameOf) {
  openSheet(title, body => {
    add(
      body,
      h('h2', {}, icon('chart-line'), title),
      ranking(shares.map(x => ({ name: nameOf(x.name), amount: x.seconds, detail: hoursOf(x.seconds) }))),
    );
  });
}
