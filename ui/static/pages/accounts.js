import { api, attempt, post, remove } from '../lib/api.js';
import { hold, iconButton, wideButton } from '../lib/buttons.js';
import { add, h, icon, text } from '../lib/dom.js';
import { dateText } from '../lib/format.js';
import { t, translate } from '../lib/i18n.js';
import { infoButton } from '../lib/info.js';
import { eyeButton, pill, plainField, toggle } from '../lib/inputs.js';
import { setIcon } from '../lib/motion.js';
import { pager } from '../lib/pager.js';
import { empty, RIGHTS } from '../lib/parts.js';
import { closeSheet, openSheet } from '../lib/sheet.js';
import { me, servers } from '../lib/state.js';
import { segment, tabs, textOptions } from '../lib/tabs.js';
import { toast } from '../lib/toast.js';

const LOG_PAGE = 80; // entries the server sends at once
const USUAL_RIGHTS = ['players', 'sky', 'upload'];
const canGrant = (server, right) => me.owner || !!me.rights[server]?.includes(right);

const signInInfo = () =>
  infoButton(t('Who can sign in?'), () =>
    h(
      'ul',
      {},
      [
        me.panel &&
          t(
            'Everybody who may use a game server in the Pterodactyl panel, with the same password and similar rights.',
          ),
        t('Everybody with an account on this page. These accounts only work on this website.'),
        t('Nobody can grant rights they do not have themselves.'),
      ]
        .filter(Boolean)
        .map(line => h('li', {}, line)),
    ),
  );

export default {
  id: 'accounts',
  title: t('Accounts'),
  icon: 'key-round',
  right: 'accounts',
  mount(root) {
    const accounts = accountsView();
    const log = logView();
    root.append(
      tabs('accounts', [
        {
          id: 'accounts',
          icon: 'key-round',
          label: t('Website accounts'),
          el: accounts.el,
          onshow: accounts.load,
        },
        { id: 'log', icon: 'history', label: t('Log'), el: log.el, onshow: log.load },
      ]),
      accounts.el,
      log.el,
    );
    return {
      destroy() {
        accounts.destroy();
        log.destroy();
      },
    };
  },
};

// ---------------------------------------------------------------- Accounts

function accountsView() {
  const cards = h('div.people');
  const none = empty('user-plus', t('No accounts yet'));
  none.hidden = true;
  const create = () => showAccount(null, load);
  const pages = pager(cards, {
    key: account => account.id,
    minRows: 3,
    spare: 20,
    make: () =>
      h(
        'div.person',
        {},
        h('button.open', { type: 'button' }),
        h('i.ava', {}, icon('user')),
        h('div.lbl', {}, h('b'), h('small')),
      ),
    patch(card, account) {
      const open = card.querySelector('.open');
      open.setAttribute('aria-label', account.name);
      open.onclick = () => showAccount(account, load);
      card.classList.toggle('on', account.active);
      card.classList.toggle('out', !account.active);
      setIcon(card.querySelector('.ava'), !account.active ? 'ban' : account.owner ? 'crown' : 'user');
      text(card.querySelector('b'), account.name);
      text(card.querySelector('small'), describe(account));
    },
  });

  async function load() {
    const answer = await attempt(api('accounts'));
    if (!answer) return;
    none.hidden = answer.accounts.length > 0;
    pages.set(answer.accounts);
  }

  const hint = me.panel ? t('Accounts in addition to those of the panel') : t('Accounts for this website');
  const button = h(
    'button.cta',
    { type: 'button', onclick: create },
    icon('user-plus'),
    h('span', {}, t('New account')),
  );
  return {
    el: h(
      'section.panel',
      {},
      h('div.bar', {}, h('p.hint.lbl', {}, hint, signInInfo()), button),
      cards,
      pages.nav,
      none,
    ),
    load,
    destroy: pages.destroy,
  };
}

function describe({ active, owner, rights }) {
  if (!active) return t('Disabled');
  if (owner) return t('May do everything');
  const names = servers
    .filter(server => rights[server.id]?.length)
    .map(server => {
      const list = rights[server.id].map(right => RIGHTS[right]?.[1] || right).join(' · ');
      return servers.length > 1 ? `${server.name}: ${list}` : list;
    });
  return names.join(' | ') || t('View only');
}

function showAccount(account, done) {
  openSheet(account?.name || t('New account'), (body, foot) => {
    const name = h('input', {
      placeholder: t('Name'),
      'aria-label': t('Name'),
      maxlength: 40,
      autocomplete: 'off',
      autocapitalize: 'none',
      spellcheck: 'false',
    });
    const passwordLabel = account ? t('New password (optional)') : t('Password');
    const password = h('input', {
      type: 'password',
      placeholder: passwordLabel,
      'aria-label': passwordLabel,
      autocomplete: 'new-password',
      maxlength: 200,
    });
    let active = account?.active ?? true;
    let owner = account?.owner ?? false;
    const rights = rightsForm(account?.rights);
    const activeToggle = toggle(t('Active'), on => void (active = on), { icon: 'lock-open' });
    const ownerToggle = toggle(
      t('May do everything'),
      on => {
        owner = on;
        rights.el.hidden = on;
      },
      { icon: 'crown' },
    );
    activeToggle.set(active);
    ownerToggle.set(owner);
    rights.el.hidden = owner;

    const generate = () => {
      password.value = randomPassword();
      password.type = 'text';
      password.select();
    };
    const copy = async () => {
      if (!password.value) return;
      await navigator.clipboard?.writeText(password.value);
      toast(t('Copied'));
    };
    add(
      body,
      h('h2', {}, icon(account ? 'user-cog' : 'user-plus'), account?.name || t('New account')),
      !account && plainField('user', name),
      h(
        'div.field',
        {},
        icon('key'),
        password,
        eyeButton(password),
        iconButton('sparkles', t('Make up a password'), generate, 'small'),
        iconButton('copy', t('Copy'), copy, 'small'),
      ),
      h('h3', {}, t('Rights')),
      me.owner && ownerToggle,
      rights.el,
      account && activeToggle,
    );

    const finish = () => {
      closeSheet();
      done();
    };
    const save = async () => {
      const input = {
        id: account?.id || 0,
        name: name.value,
        password: password.value,
        rights: rights.value(),
        active,
        owner,
      };
      if (await post('accounts', input, t('Saved'))) finish();
    };
    const deleteAccount = async () => {
      if (await remove('accounts/' + account.id, t('Deleted'))) finish();
    };
    const deleteButton =
      account && hold(iconButton('trash-2', t('Delete account'), null, 'big danger'), deleteAccount);
    add(foot, deleteButton, wideButton('check', t('Save'), save, 'prime'));
  });
}

// Rights count per server. With several servers, a choice on top switches between them.
function rightsForm(given) {
  const manageable = servers.filter(server => canGrant(server.id, 'accounts'));
  const chosen = {};
  for (const { id } of manageable)
    chosen[id] = new Set(given ? given[id] : USUAL_RIGHTS.filter(right => canGrant(id, right)));

  const groups = manageable.map(({ id }) => {
    const tiles = Object.entries(RIGHTS).map(([right, [symbol, name]]) => {
      const change = on => void (on ? chosen[id].add(right) : chosen[id].delete(right));
      const tile = pill(name, change, { icon: symbol, right: canGrant(id, right) });
      tile.set(chosen[id].has(right));
      return tile;
    });
    return h('div.pills', { 'data-server': id }, tiles);
  });
  const showServer = id => groups.forEach(group => (group.hidden = group.dataset.server !== id));
  const choice = segment(textOptions(manageable.map(({ id, name }) => [id, name])), showServer, {
    label: t('Server'),
  });
  if (manageable.length) {
    choice.set(manageable[0].id);
    showServer(manageable[0].id);
  }
  choice.hidden = manageable.length < 2;
  return {
    el: h('div.list.gaps', {}, choice, groups),
    value: () => Object.fromEntries(Object.entries(chosen).map(([id, rights]) => [id, [...rights]])),
  };
}

function randomPassword() {
  const letters = 'abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789'; // none that look alike
  const numbers = crypto.getRandomValues(new Uint32Array(16));
  return [...numbers].map(n => letters[n % letters.length]).join('');
}

// ---------------------------------------------------------------- Who did what

function logView() {
  const rows = h('div.log');
  const pages = pager(rows, { key: entry => entry.id, minRows: 5, spare: 20, make: makeEntry });
  let entries = [];

  async function load() {
    const newest = await attempt(api('audit'));
    if (newest) show(newest, newest);
  }
  async function loadOlder() {
    const older = await attempt(api('audit?before=' + entries.at(-1).id));
    if (older) show([...entries, ...older], older);
  }
  function show(all, loaded) {
    entries = all;
    pages.loadMore = loaded.length < LOG_PAGE ? null : loadOlder;
    pages.set(entries);
  }
  return { el: h('section.panel', {}, rows, pages.nav), load, destroy: pages.destroy };
}

function makeEntry({ at, user, action, detail, server, ok }) {
  const serverName = servers.length > 1 && servers.find(({ id }) => id === server)?.name;
  const more = [serverName, translate(detail)].filter(Boolean).join(' · ');
  return h(
    'div.entry',
    { class: ok ? '' : 'bad', title: more || null },
    h('time', {}, dateText(at)),
    h('b', {}, user),
    h('span', {}, translate(action)),
    h('small', {}, more),
  );
}
