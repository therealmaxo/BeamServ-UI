import { command, ofServer, post } from '../lib/api.js';
import { hold, iconButton } from '../lib/buttons.js';
import { h, icon, text } from '../lib/dom.js';
import { duration } from '../lib/format.js';
import { decimal, plural, t, translate } from '../lib/i18n.js';
import { field } from '../lib/inputs.js';
import { renderList } from '../lib/list.js';
import { nameOfMap } from '../lib/maps.js';
import { countTo, setIcon, startCountAt } from '../lib/motion.js';
import { empty, groupIcon, groupName } from '../lib/parts.js';
import { can, list, live } from '../lib/state.js';
import { toast } from '../lib/toast.js';
import { gauge, showStartLights } from './gauges.js';
import { playersOver } from './stats.js';
import { showPlayer } from './player.js';

const HOLD_POWER = 1100;
const FULL_CPU = 200; // percent of one core
const FULL_MEMORY = 8e9;

const STATUS = {
  running: t('Running'),
  starting: t('Starting'),
  stopping: t('Stopping'),
  offline: t('Off'),
};

let welcomed = false;
let lastShown = null; // numbers go on from here when the page opens again

const sendSignal = (signal, done) => post(ofServer('power'), { signal }, done);

export default {
  id: 'cockpit',
  title: t('Cockpit'),
  icon: 'gauge',
  mount(root) {
    const gauges = {
      players: gauge('main', 25, 0.84),
      cpu: gauge('side', 20, 0.8),
      memory: gauge('side', 20, 0.8),
    };
    const sweep = () => Object.values(gauges).forEach(g => g.sweep());
    const players = h('span.big');
    const slots = h('span.of');
    const cpu = h('span.big');
    const memory = h('span.big');
    const memoryUnit = h('small');
    const state = h('span.state');

    const power = h('button.engine', { type: 'button', disabled: true }, icon('power'));
    hold(
      power,
      () => {
        const isOff = live.power?.status === 'offline';
        if (isOff) sweep();
        return isOff ? sendSignal('start', t('Starting')) : sendSignal('stop', t('Stopping'));
      },
      HOLD_POWER,
    );
    const restart = iconButton('rotate-cw', t('Restart'), null, 'big');
    hold(restart, () => sendSignal('restart', t('Restarting')), HOLD_POWER);

    const countdown = iconButton(
      'traffic-cone',
      t('Countdown of 5 s'),
      async () => {
        if (await command('countdown')) showStartLights(5);
      },
      'big',
    );
    const race = iconButton(
      'flag',
      t('Race start: cars are held, then a countdown of 15 s'),
      async () => {
        if (!(await command('race'))) return;
        toast(t('Race is starting'));
        showStartLights(5, 10000);
      },
      'big',
    );
    const announce = field(
      t('Message to everyone'),
      { icon: 'megaphone', go: 'chevron-right', maxlength: 200 },
      line => command('say', [line], t('Sent')),
    );

    const uptime = h('span.num');
    const map = h('span.num');
    const modCount = h('span.num');
    const fact = (symbol, tip, value) => h('div.chip', { 'data-tip': tip }, icon(symbol), value);
    const crew = h('div.crew');
    const nobody = empty('car-front', t('Nobody here'));
    const lastDay = playersOver('day', t('Last 24 hours'));

    root.append(
      h(
        'section.cluster',
        {},
        h('div.side', {}, gauges.cpu, h('div.read', {}, icon('cpu'), cpu, h('small', {}, '% CPU'))),
        h('div.center', {}, gauges.players, h('div.read', {}, power, state, h('div', {}, players, slots))),
        h('div.side', {}, gauges.memory, h('div.read', {}, icon('memory-stick'), memory, memoryUnit)),
      ),
      h(
        'section.facts',
        {},
        fact('clock', t('Running for'), uptime),
        fact('map', t('Map'), map),
        fact('package', t('Mods'), modCount),
      ),
      h('section.controls', {}, restart, ...(can('players') ? [countdown, race, announce] : [])),
      h(
        'section.deck',
        {},
        h('div.here', {}, h('header', {}, icon('gauge'), h('h2', {}, t('Here right now'))), crew, nobody),
        lastDay.el,
      ),
    );

    let measured = { power: null, at: 0 };
    const showUptime = () => {
      const { status, uptime: seconds } = live.power || {};
      text(uptime, status === 'running' ? duration(seconds + (Date.now() - measured.at) / 1000) : '–');
    };
    const timer = setInterval(showUptime, 1000);

    function showNumbers(isRunning, online, maxPlayers) {
      const cpuNow = isRunning ? live.power.cpu : 0;
      const memoryNow = isRunning ? live.power.memory : 0;
      gauges.players.set(maxPlayers ? online / maxPlayers : 0);
      gauges.cpu.set(cpuNow / FULL_CPU);
      gauges.memory.set(memoryNow / FULL_MEMORY);
      if (lastShown) {
        startCountAt(players, lastShown.online);
        startCountAt(cpu, lastShown.cpuNow);
        startCountAt(memory, lastShown.memoryNow);
        lastShown = null;
      }
      const inGigabytes = memoryNow >= 1e9;
      countTo(players, online);
      countTo(cpu, cpuNow);
      countTo(memory, memoryNow, v => (inGigabytes ? decimal((v / 1e9).toFixed(1)) : Math.round(v / 1e6)));
      text(memoryUnit, `${inGigabytes ? t('GB') : t('MB')} RAM`);
      text(slots, maxPlayers ? '/ ' + maxPlayers : '');
      shown = { online, cpuNow, memoryNow };
    }
    let shown = null;

    function showPower(status) {
      const isOff = status === 'offline';
      const isLoading = status === 'running' && !live.game;
      text(
        state,
        isLoading ? t('Loading mods') : STATUS[status] || translate(live.power.error) || t('Not reachable'),
      );
      root.querySelector('.cluster').dataset.status = status;
      power.disabled = !can(isOff ? 'start' : 'stop') || !['offline', 'running', 'starting'].includes(status);
      power.setAttribute(
        'aria-label',
        isOff ? t('Start server, press and hold') : t('Stop server, press and hold'),
      );
      restart.disabled = !can('restart') || !['running', 'starting'].includes(status);
    }

    return {
      destroy() {
        clearInterval(timer);
        lastDay.destroy();
        lastShown = shown;
      },
      update() {
        if (!live.power) return;
        if (live.power !== measured.power) measured = { power: live.power, at: Date.now() };
        const online = list(live.game?.players);
        const { status } = live.power;
        showNumbers(status === 'running', online.length, live.game?.server.maxPlayers);
        showPower(status);
        showUptime();
        countdown.disabled = race.disabled = !online.length;
        for (const el of announce.querySelectorAll('input, button')) el.disabled = !live.game;
        text(map, nameOfMap(live.game?.server.map) || '–');
        text(modCount, live.mods?.length ?? '–');
        nobody.hidden = online.length > 0;
        renderList(crew, online, player => player.id, makeMate, showMate);
        if (!welcomed) {
          welcomed = true;
          sweep();
        }
      },
    };
  },
};

const makeMate = player =>
  h(
    'button.mate',
    { type: 'button', onclick: () => showPlayer(player.name) },
    h('i.ava', {}, icon(groupIcon(player.group))),
    h('b', {}, player.name),
    h('span.meta'),
    h('i.load'),
  );

function showMate(el, player) {
  const cars = list(player.vehicles).length;
  const joined = cars ? plural(cars, '{n} car', '{n} cars') : groupName(player.group);
  const stages = { connected: joined, downloading: t('loading mods') };
  el.dataset.stage = player.stage;
  setIcon(el.querySelector('.ava'), groupIcon(player.group));
  text(el.querySelector('.meta'), stages[player.stage] || t('joining'));
}
