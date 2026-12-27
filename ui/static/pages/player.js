// The sheet with everything about one player
import { command } from '../lib/api.js';
import { hold, iconButton, wideButton } from '../lib/buttons.js';
import { add, h, icon, text } from '../lib/dom.js';
import { duration, now } from '../lib/format.js';
import { plural, t } from '../lib/i18n.js';
import { infoButton, paragraphs } from '../lib/info.js';
import { field, slider, stepper, toggle } from '../lib/inputs.js';
import { renderList } from '../lib/list.js';
import { setIcon } from '../lib/motion.js';
import { groupIcon, groupName } from '../lib/parts.js';
import { closeSheet, openSheet } from '../lib/sheet.js';
import { can, groupNamed, knownPlayer, list, live, onlinePlayer } from '../lib/state.js';
import { segment, tabs } from '../lib/tabs.js';
import { forget, mayForget } from './forget.js';
import { ceiLevelInfo, levelInfo } from './levels.js';

const AUTOMATIC_GROUPS = ['inactive', 'guest', 'default'];

export function showPlayer(name) {
  openSheet(name, (body, foot) => {
    const right = can('players');
    const avatar = h('i.ava.xl', {}, icon('user'));
    const status = h('span.meta');
    const rights = rightsOf(name, right);
    const penalties = penaltiesFor(name, right);
    const garage = garageOf(name, right, penalties.reason);
    const isOnline = !!onlinePlayer(name);
    garage.el.hidden = !isOnline;
    add(
      body,
      h('div.who', {}, avatar, h('div', {}, h('h2', {}, name), status)),
      tabs('', [
        { id: 'rights', icon: 'badge-check', label: t('Rights'), el: rights.el },
        isOnline && { id: 'cars', icon: 'car-front', label: t('Cars'), el: garage.el },
        { id: 'penalties', icon: 'gavel', label: t('Penalties'), el: penalties.el },
      ]),
      rights.el,
      garage.el,
      penalties.el,
    );
    const remove = hold(wideButton('trash-2', t('Delete player'), null, 'danger'), async () => {
      if (await forget(name)) closeSheet();
    });
    if (right) {
      add(
        foot,
        remove,
        infoButton(t('Delete player'), () =>
          paragraphs(
            t(
              'Removes the player from the list and from the whitelist, with all rights. Whoever joins again starts anew.',
            ),
            t('Statistics stay. Players who are online or banned cannot be deleted.'),
          ),
        ),
      );
    }

    const update = () => {
      foot.hidden = !right || !mayForget(name);
      const online = onlinePlayer(name);
      const known = knownPlayer(name) || {};
      const group = online?.group || known.group || 'default';
      setIcon(avatar, groupIcon(group));
      avatar.classList.toggle('on', !!online);
      text(status, statusOf(online, known));
      rights.update(online, known, groupNamed(group) || {});
      penalties.update(online, known);
      garage.update(online);
    };
    update();
    return update;
  });
}

function statusOf(online, known) {
  if (online) {
    const x = duration(live.clock.game - online.joined);
    return online.stage === 'connected' ? t('Online for {x}', { x }) : t('Connecting');
  }
  if (known.banned) return t('Banned') + (known.banReason ? ': ' + known.banReason : '');
  if (known.tempBan) return t('Banned for another {x}', { x: duration(known.tempBan - now()) });
  return t('Offline');
}

function rightsOf(name, right) {
  const whitelist = toggle(t('Whitelist'), on => command('CEIWhitelist', [on ? 'add' : 'remove', name]), {
    icon: 'user-check',
    right,
  });
  const reset = toggle(t('May always reset'), on => command('CEISetResetPerm', [name, on]), {
    icon: 'undo-2',
    right,
  });
  const teleport = toggle(t('May teleport'), on => command('CEISetTeleportPerm', [name, on]), {
    icon: 'route',
    right,
  });
  const level = stepper(t('Level'), { icon: 'badge-check', right, info: levelInfo() }, value =>
    command('CEISetPerm', [name, value]),
  );
  const ceiLevel = stepper(
    t('CEI level'),
    { icon: 'sliders-horizontal', max: 4, right, info: ceiLevelInfo() },
    value => command('CEISetUIPerm', [name, value]),
  );
  const choices = list(live.game?.groups).filter(({ name }) => !AUTOMATIC_GROUPS.includes(name));
  const group = segment(
    [
      { value: 'none', icon: 'user', label: t('Player') },
      ...choices.map(({ name }) => ({ value: name, icon: groupIcon(name), label: groupName(name) })),
    ],
    value => command('CEISetGroup', [name, value]),
    { label: t('Group'), right },
  );
  const groupRow = h('div.row', {}, icon('users'), h('span.lbl', {}, t('Group')), group);
  return {
    el: h('div.list', {}, whitelist, reset, teleport, groupRow, level, ceiLevel),
    update(online, known, defaults) {
      whitelist.set(online ? online.whitelisted : (known.whitelisted ?? defaults.whitelisted));
      reset.set(known.resetExempt);
      teleport.set(known.teleport);
      level.set(online?.level ?? known.level ?? defaults.level ?? 1);
      ceiLevel.set(online?.ui ?? known.ui ?? defaults.UI ?? 1);
      group.set(known.group || 'none');
    },
  };
}

function penaltiesFor(name, right) {
  let days = 1;
  const reasonField = field(t('Reason (optional)'), { icon: 'pencil', maxlength: 120, right }, () => false);
  reasonField.querySelector('.go').remove(); // the buttons below send it
  const reason = () => reasonField.input.value.trim();
  const button = (symbol, label, onclick, cls) => {
    const el = wideButton(symbol, label, onclick, cls);
    el.disabled = !right;
    return el;
  };

  const mute = toggle(
    t('Muted'),
    on => (on ? command('CEIMute', [name, reason()]) : command('CEIUnmute', [name])),
    {
      icon: 'mic-off',
      right,
    },
  );
  const kick = hold(button('log-out', t('Kick')), () => command('CEIKick', [name, reason()], t('Kicked')));
  const length = slider(
    t('Duration'),
    { icon: 'timer', min: 1 / 24, max: 60, step: 1 / 24, curve: 3, format: formatDays, right },
    value => {
      days = value < 1 ? value : Math.round(value);
    },
  );
  length.set(days);
  const banFor = hold(button('timer', t('Ban for this time')), () =>
    command('CEITempBan', [name, days, reason()], t('Banned for a while')),
  );
  const ban = hold(button('gavel', t('Ban forever'), null, 'danger'), () =>
    command('CEIBan', [name, reason()], t('Banned')),
  );
  const pardon = button('lock-open', t('Lift ban'), async () => {
    const { banned, tempBan } = knownPlayer(name) || {};
    if (tempBan) await command('CEITempBan', [name, 0, ''], t('Ban lifted'));
    if (banned) await command('CEIUnban', [name], t('Ban lifted'));
  });
  return {
    el: h('div.list.gaps', {}, mute, reasonField, kick, length, banFor, ban, pardon),
    reason,
    update(online, known) {
      const isBanned = !!(known.banned || known.tempBan);
      mute.set(online ? online.muted : known.muted);
      kick.hidden = !online;
      pardon.hidden = !isBanned;
      ban.hidden = banFor.hidden = length.hidden = isBanned;
    },
  };
}

function formatDays(days) {
  if (days < 1) return `${Math.max(1, Math.round(days * 24))} ${t('h')}`;
  const n = Math.round(days);
  return plural(n, '{n} day', '{n} days');
}

function garageOf(name, right, reason) {
  const cars = h('div.list');
  const none = h('p.hint', {}, t('Not driving right now'));
  const makeRow = car => {
    const { id } = onlinePlayer(name);
    const action = (symbol, label, command_, args, done) =>
      iconButton(symbol, label, () => command(command_, [id, car.id, ...args], done), 'small');
    const removeButton = iconButton('trash-2', t('Remove'), null, 'small danger');
    return h(
      'div.row',
      {},
      icon('car-front'),
      h('b.lbl', {}, car.name.replaceAll('_', ' ')),
      right && [
        action('snowflake', t('Freeze'), 'CEIToggleLock', [true], t('Frozen')),
        action('play', t('Let go'), 'CEIToggleLock', [false], t('Can drive again')),
        action('fuel', t('Engine off'), 'CEIToggleIgnition', [false], t('Engine off')),
        hold(removeButton, () => command('CEIRemoveVehicle', [id, car.id, reason()], t('Car removed'))),
      ],
    );
  };
  return {
    el: h('div.list', {}, cars, none),
    update(online) {
      const all = list(online?.vehicles);
      none.hidden = all.length > 0;
      renderList(cars, all, car => car.id, makeRow);
    },
  };
}
