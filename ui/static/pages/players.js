import { command } from '../lib/api.js';
import { hold, iconButton } from '../lib/buttons.js';
import { h, icon, text } from '../lib/dom.js';
import { duration, now } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { infoButton, paragraphs } from '../lib/info.js';
import { field, searchField, toggle } from '../lib/inputs.js';
import { setIcon } from '../lib/motion.js';
import { pager } from '../lib/pager.js';
import { empty, groupIcon, groupName } from '../lib/parts.js';
import { can, list, live } from '../lib/state.js';
import { segment } from '../lib/tabs.js';
import { forget, mayForget } from './forget.js';
import { showPlayer } from './player.js';

const VIEWS = {
  all: () => true,
  online: player => player.online,
  white: player => player.whitelisted,
  banned: player => player.isBanned,
};

const whitelistInfo = () =>
  infoButton(t('Whitelist'), () =>
    paragraphs(
      t(
        'While it is on, only players marked here can join, and those in a group that is on the whitelist, such as Mod or Admin.',
      ),
      t('The name must be spelled exactly like the BeamMP account.'),
    ),
  );

export default {
  id: 'players',
  title: t('Players'),
  icon: 'users',
  mount(root) {
    const right = can('players');
    let view = 'all';
    let wanted = '';

    const whitelist = toggle(
      t('Whitelist'),
      on =>
        command(
          'CEIWhitelist',
          [on ? 'enable' : 'disable'],
          on ? t('Only for listed players') : t('Open to everyone'),
        ),
      { icon: 'shield', right, info: whitelistInfo() },
    );
    const add = field(
      t('Name for the whitelist'),
      { icon: 'user-plus', go: 'plus', maxlength: 40, right },
      name => command('CEIWhitelist', ['add', name], t('{name} may join', { name })),
    );
    const views = segment(
      [
        { value: 'all', icon: 'users', label: t('All') },
        { value: 'online', icon: 'gauge', label: t('Online') },
        { value: 'white', icon: 'user-check', label: t('Whitelist') },
        { value: 'banned', icon: 'gavel', label: t('Banned') },
      ],
      value => {
        view = value;
        draw(true);
      },
      { label: t('View') },
    );
    views.set(view);
    const search = searchField(t('Search players'), name => {
      wanted = name;
      draw(true);
    });

    const grid = h('div.people', { 'data-own-motion': true });
    const nobody = empty('users', t('Nobody'));
    const pages = pager(grid, {
      key: player => player.name,
      minRows: 3,
      make: player => makeCard(player, right),
      patch: showCard,
    });
    root.append(
      h('section.bar', {}, views, search, h('span.space'), h('div.gate', {}, whitelist, add)),
      grid,
      pages.nav,
      nobody,
    );

    function draw(reset = false) {
      const players = allPlayers().filter(
        player => VIEWS[view](player) && (!wanted || player.name.toLowerCase().includes(wanted)),
      );
      nobody.hidden = players.length > 0;
      text(nobody.querySelector('span'), live.game ? t('Nobody') : t('The server is off'));
      pages.set(players, { reset });
    }

    return {
      destroy: pages.destroy,
      update() {
        root.classList.toggle('dead', !live.game);
        whitelist.set(live.game?.whitelist);
        draw();
      },
    };
  },
};

// Everybody who is online or has been here, the most interesting ones first
function allPlayers() {
  const online = list(live.game?.players);
  const known = list(live.game?.known);
  const strangers = online.filter(({ name }) => !known.some(player => player.name === name));
  const groups = Object.fromEntries(list(live.game?.groups).map(group => [group.name, group]));
  return [...known, ...strangers.map(({ name }) => ({ name }))]
    .map(player => {
      const here = online.find(({ name }) => name === player.name);
      const viaGroup = !!groups[player.group]?.whitelisted;
      return {
        ...player,
        online: here,
        group: here?.group || player.group || 'default',
        whitelisted: here ? here.whitelisted : (player.whitelisted ?? viaGroup),
        isBanned: !!(player.banned || player.tempBan),
      };
    })
    .toSorted(
      (a, b) => !!b.online - !!a.online || !!b.whitelisted - !!a.whitelisted || a.name.localeCompare(b.name),
    );
}

function makeCard(player, right) {
  const mark = iconButton('user-check', '', null, 'flag');
  mark.disabled = !right;
  mark.onclick = async () => {
    const on = !mark.classList.contains('on');
    mark.classList.toggle('on', on);
    const ok = await command('CEIWhitelist', [on ? 'add' : 'remove', player.name]);
    if (!ok) mark.classList.toggle('on', !on);
  };
  const open = () => showPlayer(player.name);
  return h(
    'div.person',
    {},
    h('button.open', { type: 'button', 'aria-label': player.name, onclick: open }),
    h('i.ava', {}, icon('user')),
    h('div.lbl', {}, h('b', {}, player.name), h('small')),
    h('i.mark'),
    right && hold(iconButton('trash-2', t('Delete'), null, 'small drop'), () => forget(player.name)),
    mark,
  );
}

function showCard(card, player) {
  card.classList.toggle('on', !!player.online);
  card.classList.toggle('out', player.isBanned);
  setIcon(card.querySelector('.ava'), player.isBanned ? 'ban' : groupIcon(player.group));
  text(card.querySelector('small'), describe(player));
  const drop = card.querySelector('.drop');
  if (drop) drop.hidden = !mayForget(player.name);
  const mark = card.querySelector('.flag');
  const tip = player.whitelisted ? t('Remove from the whitelist') : t('Add to the whitelist');
  mark.classList.toggle('on', !!player.whitelisted);
  mark.setAttribute('data-tip', tip);
  mark.setAttribute('aria-label', `${player.name}: ${tip}`);
  mark.setAttribute('aria-pressed', String(!!player.whitelisted));
}

function describe({ online, banned, tempBan, group }) {
  if (banned) return t('Banned');
  if (tempBan) return t('Banned for another {x}', { x: duration(tempBan - now()) });
  if (!online) return groupName(group);
  const status = online.stage === 'connected' ? t('Online') : t('Connecting');
  return online.muted ? `${status} · ${t('muted')}` : status;
}
