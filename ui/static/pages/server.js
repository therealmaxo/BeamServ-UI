import { api, command, ofServer, post, remove } from '../lib/api.js';
import { hold, wideButton } from '../lib/buttons.js';
import { h, icon, text } from '../lib/dom.js';
import { readable } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { infoButton, paragraphs } from '../lib/info.js';
import { field, stepper, toggle } from '../lib/inputs.js';
import { pager } from '../lib/pager.js';
import { current, live, me, servers } from '../lib/state.js';
import { tabs } from '../lib/tabs.js';
import { consoleView } from './console.js';
import { ceiLevelInfo } from './levels.js';
import { notificationsView } from './notifications.js';
import { websiteView } from './website.js';

// Maps that come with the game
const GAME_MAPS = {
  snowy_mountain: 'Snowy Mountain',
  gridmap_v2: 'Grid Map',
  west_coast_usa: 'West Coast',
  east_coast_usa: 'East Coast',
  italy: t('Italy'),
  utah: 'Utah',
  johnson_valley: 'Johnson Valley',
  hirochi_raceway: 'Hirochi Raceway',
  automation_test_track: t('Test Track'),
  industrial: t('Industrial'),
  jungle_rock_island: 'Jungle Rock',
  small_island: 'Small Island',
  driver_training: t('Driver Training'),
  derby: 'Derby',
};

// Parts of the CEI window in the game, each with its own level
const CEI_PARTS = {
  playerPermissions: t('Players'),
  playerPermissionsPlus: t('Players, advanced'),
  database: t('Player database'),
  config: t('Settings'),
  cobaltEssentials: 'Cobalt',
  server: t('Server'),
  interface: t('These levels'),
  nametags: t('Name tags'),
  restrictions: t('Restrictions'),
  extras: t('Extras'),
  environment: t('Sky'),
  environmentAdmin: t('Reset sky'),
  sun: t('Sun'),
  weather: t('Weather'),
  gravity: t('Gravity'),
  temperature: t('Temperature'),
  race: t('Race start'),
  voteKick: t('Vote kick'),
};

const change = key => value => command('setcfg', [key, value], t('Saved'));

export default {
  id: 'server',
  title: t('Server'),
  icon: 'server',
  right: 'settings',
  mount(root) {
    const views = [mapView(), generalView(), inGameView()];
    if (me.owner) {
      const view = (id, symbol, label, { el, load, destroy }) => ({
        id,
        icon: symbol,
        label,
        el,
        onshow: load,
        destroy,
      });
      if (current.console) views.push(view('console', 'terminal', t('Console'), consoleView()));
      views.push(view('notifications', 'bell', t('Notifications|tab'), notificationsView()));
      views.push(view('website', 'globe', t('Website'), websiteView()));
    }
    root.append(tabs('server', views), ...views.map(view => view.el));
    return {
      destroy: () => views.forEach(view => view.destroy?.()),
      update() {
        root.classList.toggle('dead', !live.game);
        if (live.game) views.forEach(view => view.update?.(live.game));
      },
    };
  },
};

// ---------------------------------------------------------------- Map

function mapView() {
  const tiles = h('div.maps');
  const pages = pager(tiles, {
    key: map => map.id,
    spare: 20,
    make: map =>
      h(
        'button.map',
        {
          type: 'button',
          style: map.thumb ? { 'background-image': `url(/api/${ofServer('thumbs/' + map.thumb)})` } : {},
          onclick: () =>
            command(
              'setcfg',
              ['Map', `/levels/${map.id}/info.json`],
              t('{x} for everybody who joins from now on', { x: map.name }),
            ),
        },
        !map.thumb && icon('mountain'),
        h('b', {}, map.name),
        h('i.tick', {}, icon('check')),
      ),
    patch: (tile, map) => tile.setAttribute('aria-pressed', String(map.chosen)),
  });
  let turnedToChosen = false;
  return {
    id: 'map',
    icon: 'map',
    label: t('Map'),
    el: h('section.panel', {}, tiles, pages.nav),
    destroy: pages.destroy,
    update({ server }) {
      const chosen = server.map?.split('/')[2];
      pages.set(allMaps(chosen));
      if (turnedToChosen || !tiles.children.length) return;
      turnedToChosen = true;
      pages.goTo(chosen);
    },
  };
}

function allMaps(chosen) {
  const maps = new Map();
  for (const mod of live.mods || []) {
    for (const path of mod.ids.filter(id => id.startsWith('levels/'))) {
      const id = path.slice('levels/'.length);
      maps.set(id, { id, name: mod.title || id, thumb: mod.thumb });
    }
  }
  for (const [id, name] of Object.entries(GAME_MAPS)) if (!maps.has(id)) maps.set(id, { id, name });
  const unknown = chosen && !maps.has(chosen) ? [{ id: chosen, name: readable(chosen) }] : [];
  return [...unknown, ...maps.values()].map(map => ({ ...map, chosen: map.id === chosen }));
}

// ---------------------------------------------------------------- General

function generalView() {
  const name = field(t('Name'), { icon: 'tag', maxlength: 100, keep: true }, change('Name'));
  const description = field(
    t('Description'),
    { icon: 'message-square', maxlength: 250, keep: true },
    change('Description'),
  );
  const listed = toggle(t('In the public server list'), on => change('Private')(!on), { icon: 'globe' });
  const debug = toggle(t('Detailed log'), change('Debug'), { icon: 'bug' });
  const slots = stepper(t('Slots'), { icon: 'users', min: 1, max: 200 }, change('MaxPlayers'));
  const activeInfo = infoButton(t('Players who may drive'), () =>
    paragraphs(t('If more players are online, the others watch and wait until somebody leaves.')),
  );
  const active = stepper(
    t('Players who may drive'),
    { icon: 'gauge', min: 1, max: 200, info: activeInfo },
    value => command('CEISetMaxActivePlayers', [value], t('Saved')),
  );
  const carsInfo = infoButton(t('Cars per player, at most'), () =>
    paragraphs(
      t('The limit of BeamMP for everybody. Under Rules, Limits you can set lower numbers by level.'),
    ),
  );
  const cars = stepper(
    t('Cars per player, at most'),
    { icon: 'car', min: 1, max: 1000, info: carsInfo },
    change('MaxCars'),
  );
  return {
    id: 'general',
    icon: 'sliders-horizontal',
    label: t('General'),
    el: h(
      'div.duo',
      {},
      h(
        'section.panel',
        {},
        h('h2', {}, icon('tag'), t('In the server list')),
        name,
        description,
        listed,
        debug,
      ),
      h('section.panel', {}, h('h2', {}, icon('users'), t('Room')), slots, active, cars),
      me.owner && (current.kind === 'local' || servers.length > 1) && managementPanel(),
    ),
    update({ server, maxActive }) {
      name.set(server.name);
      description.set(server.description);
      listed.set(!server.private);
      debug.set(server.debug);
      slots.set(server.maxPlayers);
      cars.set(server.maxCars);
      active.set(maxActive);
    },
  };
}

function managementPanel() {
  const isOwnProgram = current.kind === 'local';
  const removeServer = async () => {
    if (await remove('servers/' + current.id, t('Removed'))) dispatchEvent(new Event('serverschanged'));
  };
  const removeInfo = infoButton(t('Remove from this website'), () =>
    paragraphs(
      t(
        'The website forgets the server, its log and its settings here. The server itself, its mods and its players stay where they are.',
      ),
    ),
  );
  return h(
    'section.panel.always',
    {},
    h('h2', {}, icon('wrench'), t('Management'), servers.length > 1 && removeInfo),
    isOwnProgram && programRow(),
    servers.length > 1 &&
      hold(wideButton('unplug', t('Remove from this website'), null, 'danger'), removeServer),
  );
}

// The version of BeamMP, for servers that BeamServ-UI runs itself
function programRow() {
  const version = h('span.lbl', {}, 'BeamMP');
  const update = wideButton('circle-arrow-up', '', async () => {
    update.disabled = true;
    await post(ofServer('program'), {}, t('BeamMP is up to date'));
    update.disabled = false;
    load();
  });
  update.hidden = true;
  const load = async () => {
    const answer = await api(ofServer('program')).catch(error => ({ error }));
    if (answer.error) {
      text(version, `BeamMP · ${answer.error.message}`);
      return;
    }
    const isOld = answer.installed !== answer.latest;
    text(version, `BeamMP ${answer.installed}${isOld ? '' : ' · ' + t('Up to date')}`);
    text(update.querySelector('span'), t('Install version {x}', { x: answer.latest }));
    update.hidden = !isOld;
  };
  load();
  return [h('div.row', {}, icon('badge-check'), version), update];
}

// ---------------------------------------------------------------- What players see of CEI

function inGameView() {
  const greeting = toggle(t('Greeting of CEI in the chat'), on => command('CEISetWelcome', [on]), {
    icon: 'megaphone',
  });
  const open = toggle(t('CEI window is open for new players'), on => command('CEISetDefaultState', [on]), {
    icon: 'monitor',
  });
  const levels = {};
  for (const [key, name] of Object.entries(CEI_PARTS)) {
    levels[key] = stepper(name, { max: 5 }, value => command('CEISetInterface', [key, value]));
  }
  const rows = h('div.opts.tight');
  const pages = pager(rows, { key: key => key, spare: 20, make: key => levels[key] });
  return {
    id: 'ingame',
    icon: 'monitor',
    label: t('In game'),
    el: h(
      'section.panel',
      {},
      h('div.opts.two', {}, greeting, open),
      h('h3', {}, t('Visible from CEI level'), ceiLevelInfo()),
      rows,
      pages.nav,
    ),
    destroy: pages.destroy,
    update({ interface: values }) {
      greeting.set(values.welcome);
      open.set(values.defaultState);
      pages.set(Object.keys(CEI_PARTS));
      for (const [key, level] of Object.entries(levels)) level.set(values[key]);
    },
  };
}
