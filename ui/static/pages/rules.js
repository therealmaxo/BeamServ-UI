import { command } from '../lib/api.js';
import { hold, iconButton, wideButton } from '../lib/buttons.js';
import { add, h, icon, text } from '../lib/dom.js';
import { readable } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { infoButton, paragraphs } from '../lib/info.js';
import { field, pill, searchField, slider, stepper, toggle } from '../lib/inputs.js';
import { renderList } from '../lib/list.js';
import { pager } from '../lib/pager.js';
import { empty, groupIcon, groupName } from '../lib/parts.js';
import { closeSheet, openSheet } from '../lib/sheet.js';
import { can, groupNamed, list, live } from '../lib/state.js';
import { tabs } from '../lib/tabs.js';
import { ceiLevelInfo, levelInfo, stepInfo } from './levels.js';

const BUILT_IN_GROUPS = ['default', 'guest', 'inactive', 'mod', 'admin', 'owner'];

// Keys of the game that can be blocked while somebody has to wait for the next reset
const RESET_ACTIONS = {
  recover_vehicle: [t('Flip upright'), 'car'],
  recover_vehicle_alt: [t('Flip upright (alt.)'), 'car'],
  recover_to_last_road: [t('Back to the road'), 'route'],
  reset_physics: [t('Reset'), 'undo-2'],
  reset_all_physics: [t('Reset for all'), 'users'],
  reload_vehicle: [t('Reload'), 'refresh-cw'],
  reload_all_vehicles: [t('Reload all'), 'refresh-cw'],
  loadHome: [t('To the start point'), 'house'],
  saveHome: [t('Set start point'), 'save'],
  dropPlayerAtCamera: [t('To the camera'), 'camera'],
  dropPlayerAtCameraNoReset: [t('To the camera, no reset'), 'camera'],
  goto_checkpoint: [t('To the checkpoint'), 'flag'],
};

// Tools of the game that could be used to cheat
const TOOLS = {
  toggleConsoleNG: [t('Console'), 'terminal'],
  editorToggle: [t('World editor'), 'pencil'],
  editorSafeModeToggle: [t('Editor (safe mode)'), 'shield'],
  objectEditorToggle: [t('Object editor'), 'package'],
  nodegrabberRender: [t('Grabbing cars'), 'hand'],
};

const restrict = (key, kind) => value => command('CEISetRestrictions', [key, value, kind]);
const fromLevel = level => t('From level {n}', { n: level });

export default {
  id: 'rules',
  title: t('Rules'),
  icon: 'shield',
  mount(root) {
    const right = can('rules');
    const views = [
      groupsView(right),
      limitsView(right),
      carsView(right),
      resetsView(right),
      blocksView(right),
    ];
    root.append(tabs('rules', views), ...views.map(view => view.el));
    return {
      destroy: () => views.forEach(view => view.destroy?.()),
      update() {
        root.classList.toggle('dead', !live.game);
        if (live.game) views.forEach(view => view.update(live.game));
      },
    };
  },
};

// ---------------------------------------------------------------- Groups

function groupsView(right) {
  const tiles = h('div.tiles');
  const create = field(
    t('New group'),
    { icon: 'plus', maxlength: 40, pattern: '[A-Za-z0-9_\\-]+', title: t('Only letters, digits, _ and -') },
    name => command('CEISetNewGroup', [name], t('Created')),
  );
  const makeTile = group =>
    h(
      'button.tile',
      { type: 'button', onclick: () => showGroup(group.name, right) },
      icon(groupIcon(group.name)),
      h('b', {}, groupName(group.name)),
      h('small'),
    );
  return {
    id: 'groups',
    icon: 'users',
    label: t('Groups'),
    el: h(
      'section.panel',
      {},
      h(
        'div.lead',
        {},
        h('p.hint.lbl', {}, t('A group gives all its players the same rights.')),
        levelInfo(),
      ),
      tiles,
      right && h('div.side-field', {}, create),
    ),
    update: ({ groups }) =>
      renderList(
        tiles,
        list(groups).filter(group => group.name !== 'inactive'),
        group => group.name,
        makeTile,
        (tile, group) => text(tile.querySelector('small'), t('Level {n}', { n: group.level ?? 0 })),
      ),
  };
}

export function showGroup(name, right) {
  openSheet(groupName(name), (body, foot) => {
    const change = key => value => command('CEISetGroupPerms', [name, key, value]);
    const level = stepper(t('Level'), { icon: 'badge-check', right, info: levelInfo() }, change('level'));
    const ceiLevel = stepper(
      t('CEI level'),
      { icon: 'sliders-horizontal', max: 4, right, info: ceiLevelInfo() },
      change('UI'),
    );
    const whitelisted = toggle(t('On the whitelist'), change('whitelisted'), { icon: 'user-check', right });
    const muted = toggle(t('Muted'), change('muted'), { icon: 'mic-off', right });
    const banned = toggle(t('Banned'), change('banned'), { icon: 'ban', right });
    add(
      body,
      h('h2', {}, icon(groupIcon(name)), groupName(name)),
      level,
      ceiLevel,
      whitelisted,
      muted,
      banned,
    );
    if (right && !BUILT_IN_GROUPS.includes(name)) {
      const deleteGroup = async () => {
        if (await command('delgroup', [name], t('Deleted'))) closeSheet();
      };
      add(foot, hold(wideButton('trash-2', t('Delete group'), null, 'danger'), deleteGroup));
    }
    const update = () => {
      const group = groupNamed(name) || {};
      level.set(group.level ?? 0);
      ceiLevel.set(group.UI ?? 1);
      whitelisted.set(group.whitelisted);
      muted.set(group.muted);
      banned.set(group.banned);
    };
    update();
    return update;
  });
}

// ---------------------------------------------------------------- What is allowed from which level

function limitsView(right) {
  const nobodySpawns = toggle(t('Nobody may spawn'), () => command('CEIToggleSpawn'), {
    icon: 'lock',
    right,
  });
  const carsPerPlayer = stepsPanel({
    title: t('Cars per player'),
    symbol: 'car',
    right,
    info: stepInfo(
      t('Cars per player'),
      t('Example: “From level 1: 1” and “From level 5: 5” give mods five cars and everybody else one.'),
    ),
    add: level => command('CEISetNewVehiclePermsLevel', [level]),
    remove: level => command('CEIRemoveVehiclePermsLevel', [level]),
    makeRow: level =>
      stepper(fromLevel(level), { right }, cars => command('CEISetVehiclePerms', [level, cars])),
  });
  const spawning = stepsPanel({
    title: t('Spawning'),
    symbol: 'car-front',
    right,
    info: stepInfo(
      t('Spawning'),
      t('Example: off from level 0 and on from level 5 means that only mods can get cars out.'),
    ),
    lead: nobodySpawns,
    add: level => command('CEISetNewSpawnPerm', [level]),
    remove: level => command('CEIRemoveSpawnPerm', [level]),
    makeRow: level => toggle(fromLevel(level), on => command('CEISetSpawnPerm', [level, on]), { right }),
  });
  const chatting = stepsPanel({
    title: t('Chat'),
    symbol: 'message-square',
    right,
    info: stepInfo(
      t('Chat'),
      t('Example: off from level 0 and on from level 1 keeps players without a level from writing.'),
    ),
    add: level => command('CEISetNewSendMessagePerm', [level]),
    remove: level => command('CEIRemoveSendMessagePerm', [level]),
    makeRow: level =>
      toggle(fromLevel(level), on => command('CEISetSendMessagePerm', [level, on]), { right }),
  });
  return {
    id: 'limits',
    icon: 'gauge',
    label: t('Limits'),
    el: h('div.trio', {}, carsPerPlayer, spawning, chatting),
    update({ caps, spawn, chat, spawnLocked }) {
      carsPerPlayer.update(caps);
      spawning.update(spawn);
      chatting.update(chat);
      nobodySpawns.set(spawnLocked);
    },
  };
}

// A panel with one row per level: [{ level, value }]
function stepsPanel({ title, symbol, info, right, lead, add: addStep, remove, makeRow }) {
  const rows = h('div.list');
  const create = field(t('Level'), { icon: 'plus', inputmode: 'numeric', pattern: '[0-9]{1,4}' }, level =>
    addStep(Number(level)),
  );
  create.input.setAttribute('aria-label', t('{x}: new level', { x: title }));
  const makeStep = ({ level }) => {
    const row = makeRow(level);
    if (right) {
      const removable = level > 1;
      row.append(
        removable ? hold(iconButton('trash-2', t('Remove'), null, 'small'), () => remove(level)) : h('i.gap'),
      );
    }
    return row;
  };
  const el = h('section.panel', {}, h('h2', {}, icon(symbol), title, info, right && create), lead, rows);
  el.update = steps =>
    renderList(
      rows,
      list(steps),
      step => step.level,
      makeStep,
      (row, step) => row.set(step.value),
    );
  return el;
}

// ---------------------------------------------------------------- Rules for single cars

function carsView(right) {
  const tiles = h('div.tiles.small');
  const nothing = empty('car-front', t('Nothing found'));
  let wanted = '';
  let all = [];
  const search = searchField(t('Search cars'), name => {
    wanted = name.replaceAll('_', ' ');
    draw(true);
  });
  const create = field(t('Add car'), { icon: 'plus', go: 'plus', maxlength: 80 }, name =>
    command('CEISetNewVehiclePerm', [name]),
  );
  const pages = pager(tiles, {
    key: car => car.name,
    minRows: 3,
    spare: 20,
    make: car =>
      h(
        'button.tile',
        { type: 'button', onclick: () => showCar(car.name, right) },
        h('b', {}, car.name === 'default' ? t('All others') : readable(car.name)),
        h('small'),
      ),
    patch(tile, car) {
      const parts = list(car.parts).length;
      const blocked = parts ? ' · ' + t('{n} parts', { n: parts }) : '';
      text(tile.querySelector('small'), fromLevel(car.level) + blocked);
      tile.classList.toggle('on', car.level > 1 || parts > 0);
    },
  });
  function draw(reset = false) {
    const found = all.filter(car => readable(car.name).toLowerCase().includes(wanted));
    nothing.hidden = found.length > 0;
    pages.set(found, { reset });
  }
  const isDefault = car => car.name === 'default';
  const isLimited = car => car.level > 1;
  return {
    id: 'cars',
    icon: 'car-front',
    label: t('Cars'),
    el: h(
      'section.panel',
      {},
      h('div.bar', {}, search, carInfo(), right && create),
      tiles,
      pages.nav,
      nothing,
    ),
    destroy: pages.destroy,
    update({ vehicles }) {
      all = list(vehicles).toSorted(
        (a, b) => isDefault(b) - isDefault(a) || isLimited(b) - isLimited(a) || a.name.localeCompare(b.name),
      );
      draw();
    },
  };
}

const carInfo = () =>
  infoButton(t('Cars'), () =>
    paragraphs(
      t('A car with “From level 5” can only be driven by players with level 5 or higher.'),
      t('“All others” counts for every car that is not in this list.'),
      t('Single parts can have a level too. Somebody below it cannot spawn a car with this part.'),
      t('Names are the internal ones, such as pickup or etk800.'),
    ),
  );

export function showCar(name, right) {
  const title = name === 'default' ? t('All other cars') : name;
  openSheet(title, (body, foot) => {
    const parts = h('div.list');
    const level = stepper(t('From level'), { icon: 'badge-check', right, info: levelInfo() }, value =>
      command('CEISetVehiclePermLevel', [name, value]),
    );
    const addPart = field(t('Part (internal name)'), { icon: 'puzzle', go: 'plus', maxlength: 80 }, part =>
      command('CEISetNewVehiclePart', [name, part]),
    );
    const makePart = part => {
      const row = stepper(part.name, { icon: 'puzzle', right }, value =>
        command('CEISetVehiclePartLevel', [name, part.name, value]),
      );
      const removePart = () => command('CEIRemoveVehiclePart', [name, part.name]);
      if (right) row.append(hold(iconButton('trash-2', t('Remove'), null, 'small'), removePart));
      return row;
    };
    add(
      body,
      h('h2', {}, icon('car-front'), title),
      level,
      h('h3', {}, t('Parts from a level')),
      parts,
      right && addPart,
    );
    if (right && name !== 'default') {
      const deleteRule = async () => {
        if (await command('delvehicle', [name], t('Deleted'))) closeSheet();
      };
      add(foot, hold(wideButton('trash-2', t('Delete rule'), null, 'danger'), deleteRule));
    }
    const update = () => {
      const car = list(live.game?.vehicles).find(vehicle => vehicle.name === name);
      if (!car) return;
      level.set(car.level);
      renderList(
        parts,
        list(car.parts),
        part => part.name,
        makePart,
        (row, part) => row.set(part.level),
      );
    };
    update();
    return update;
  });
}

// ---------------------------------------------------------------- Resets

function resetsView(right) {
  const change = key => restrict(key, 'reset');
  const controls = {
    control: toggle(t('Limit resets'), change('control'), { icon: 'lock', right }),
    enabled: toggle(t('Resets allowed'), change('enabled'), { icon: 'undo-2', right }),
    timeout: stepper(t('Seconds between two resets'), { icon: 'timer', max: 3600, right }, change('timeout')),
    messageDuration: stepper(
      t('Seconds the message stays'),
      { icon: 'message-square', max: 60, right },
      change('messageDuration'),
    ),
  };
  const actions = {};
  for (const [key, [name, symbol]] of Object.entries(RESET_ACTIONS)) {
    actions[key] = pill(name, change(key), { icon: symbol, right });
  }
  const messages = wideButton('message-square', t('Messages'), showResetMessages, 'ghost');
  const toDefault = hold(wideButton('undo-2', t('Reset to default'), null, 'ghost'), () =>
    command('CEISetRestrictions', ['all', 'default', 'reset'], t('Reset done')),
  );
  return {
    id: 'resets',
    icon: 'undo-2',
    label: t('Resets'),
    el: h(
      'section.panel',
      {},
      h('div.opts.two', {}, Object.values(controls)),
      h('h3', {}, t('Blocked while waiting')),
      h('div.pills', {}, Object.values(actions)),
      right && h('div.ends', {}, messages, toDefault),
    ),
    update({ reset }) {
      for (const [key, control] of Object.entries({ ...controls, ...actions })) control.set(reset[key]);
    },
  };
}

function showResetMessages() {
  const names = {
    title: t('Title'),
    message: t('While waiting'),
    elapsedMessage: t('Afterwards'),
    disabledMessage: t('When resets are not allowed'),
  };
  openSheet(t('Messages'), body => {
    const fields = Object.entries(names).map(([key, name]) => ({
      key,
      name,
      field: field(name, { icon: 'text-cursor-input', maxlength: 160, keep: true }, restrict(key, 'reset')),
    }));
    add(
      body,
      h('h2', {}, icon('message-square'), t('Messages')),
      fields.map(({ name, field: input }) => h('div.named', {}, h('small', {}, name), input)),
    );
    const update = () => fields.forEach(({ key, field: input }) => input.set(live.game?.reset[key]));
    update();
    return update;
  });
}

// ---------------------------------------------------------------- Blocked tools, votes and name tags

function blocksView(right) {
  const tools = {};
  for (const [key, [name, symbol]] of Object.entries(TOOLS)) {
    tools[key] = pill(name, restrict(key, 'CEN'), { icon: symbol, right });
  }
  const boost = pill('Boost', restrict('boost', 'boost'), { icon: 'rocket', right });
  const voting = toggle(t('Vote kick'), restrict('voteKick_enabled', 'voteKick'), { icon: 'vote', right });
  const share = slider(
    t('Votes needed'),
    { icon: 'users', min: 0.1, max: 1, step: 0.01, format: v => Math.round(v * 100) + ' %', right },
    value => command('votekick', [value]),
  );
  const hideNames = toggle(t('Hide names'), on => command('CEINametagSetting', [on]), { icon: 'tag', right });
  const timerInfo = infoButton(t('Timer in the game'), () =>
    paragraphs(
      t(
        'In the game, CEI can also hide all names for a while, for example during hide and seek. This is how many seconds that takes.',
      ),
    ),
  );
  const timer = stepper(
    t('Timer in the game'),
    { icon: 'timer', min: 1, max: 3600, right, info: timerInfo },
    seconds => command('CEINametagSetting', [seconds]),
  );
  const exempt = h('div.tags');
  const addExempt = field(t('Name'), { icon: 'user-plus', go: 'plus', maxlength: 40 }, name =>
    command('CEISetNametagWhitelist', [name]),
  );
  const makeTag = name => {
    const removeTag = () => command('CEIRemoveNametagWhitelist', [name]);
    const label = t('{x}: remove', { x: name });
    return h(
      'span',
      {},
      name,
      right && h('button', { type: 'button', 'aria-label': label, onclick: removeTag }, icon('x')),
    );
  };
  return {
    id: 'blocks',
    icon: 'ban',
    label: t('Blocks'),
    el: h(
      'div.duo',
      {},
      h(
        'section.panel',
        {},
        h('h2', {}, icon('ban'), t('Blocked for players')),
        h('div.pills', {}, Object.values(tools), boost),
      ),
      h('section.panel', {}, h('h2', {}, icon('vote'), t('Voting')), voting, share),
      h(
        'section.panel',
        {},
        h('h2', {}, icon('tags'), t('Name tags')),
        hideNames,
        timer,
        h('h3', {}, t('Can always see names')),
        exempt,
        right && addExempt,
      ),
    ),
    update(game) {
      for (const [key, control] of Object.entries(tools)) control.set(game.cen[key]);
      boost.set(game.boost);
      voting.set(game.voteKick.enabled);
      share.set(game.voteKick.percent);
      hideNames.set(game.nametags.blocked);
      timer.set(game.nametags.timeout);
      renderList(exempt, list(game.nametags.whitelist), name => name, makeTag);
    },
  };
}
