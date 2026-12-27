// The name of the server in the header. With several servers, it opens a list to switch between them.
import { api, attempt } from '../lib/api.js';
import { app } from '../lib/app.js';
import { h, icon, text } from '../lib/dom.js';
import { t } from '../lib/i18n.js';
import { closePopover, togglePopover } from '../lib/popover.js';
import { current, list, live, me, replace, servers } from '../lib/state.js';

const KEY = 'server';

export const STATUS_LIGHT = { running: 'on', starting: 'mid', stopping: 'mid', offline: 'off' };
const STATUS_WORD = { starting: t('Starting'), stopping: t('Stopping'), offline: t('Off') };

// Colour codes of BeamMP such as ^l or ^c
const withoutColours = name => (name || '').replace(/\^[0-9a-frlmnop]/g, '');

export async function loadServers() {
  const all = await api('servers');
  servers.splice(0, servers.length, ...all.map(server => ({ ...server, name: withoutColours(server.name) })));
}

// Every browser tab remembers its own server, a new one starts with the last used.
export function chooseServer(id = remembered()) {
  const server = servers.find(server => server.id === id) ||
    servers[0] || { id: '', name: '', kind: '', console: false };
  replace(current, server);
  replace(live, {});
  try {
    sessionStorage.setItem(KEY, server.id);
    localStorage.setItem(KEY, server.id);
  } catch {
    // storage is blocked
  }
}

function remembered() {
  try {
    return sessionStorage.getItem(KEY) || localStorage.getItem(KEY);
  } catch {
    return null;
  }
}

export function serverSwitch({ onswitch, onadd }) {
  const light = h('i.status');
  const name = h('b');
  const word = h('span.word');
  const hasMenu = servers.length > 1 || me.owner || app;
  const el = hasMenu
    ? h(
        'button.server-switch',
        {
          type: 'button',
          'aria-expanded': 'false',
          'aria-label': t('Choose a server'),
          onclick: () => openMenu(),
        },
        light,
        name,
        word,
        icon('chevron-down', 'chev'),
      )
    : h('div.server-switch', {}, light, name, word);

  const row = server =>
    h(
      'button.menu-row',
      {
        type: 'button',
        'aria-current': server.id === current.id ? 'true' : null,
        onclick: () => {
          closePopover();
          if (server.id !== current.id) onswitch(server.id);
        },
      },
      h('i.status', { class: STATUS_LIGHT[server.status] || 'off' }),
      h('span.lbl', {}, server.name, server.machine && h('small', {}, server.machine)),
      server.players > 0 && h('span.num', {}, icon('users'), server.players),
      server.id === current.id && icon('check'),
    );

  async function openMenu() {
    const rows = h('div.list', {}, servers.map(row));
    const add = () => {
      closePopover();
      onadd();
    };
    const addButton =
      me.owner &&
      h(
        'button.menu-row',
        { type: 'button', onclick: add },
        icon('plus'),
        h('span.lbl', {}, t('Add a server')),
      );
    const otherAddress =
      app &&
      h(
        'button.menu-row',
        { type: 'button', onclick: () => app.start() },
        icon('globe'),
        h('span.lbl', {}, t('Another address')),
      );
    togglePopover(el, () => [rows, addButton, otherAddress], {
      label: t('Choose a server'),
      cls: 'menu',
      align: 'start',
    });
    if (!rows.isConnected) return;
    await attempt(loadServers());
    rows.replaceChildren(...servers.map(row));
  }

  return {
    el,
    update() {
      const status = live.power?.status;
      light.className = 'status ' + (STATUS_LIGHT[status] || 'off');
      text(name, withoutColours(live.game?.server.name) || current.name || 'BeamNG');
      text(word, STATUS_WORD[status]);
    },
    playerCount: () => (live.game ? `${list(live.game.players).length}/${live.game.server.maxPlayers}` : '–'),
  };
}
