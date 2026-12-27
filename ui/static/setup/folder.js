// The step that finds the folder of a game server, or lets somebody choose it.
import { iconButton, wideButton } from '../lib/buttons.js';
import { h, icon, text } from '../lib/dom.js';
import { plural, t, translate } from '../lib/i18n.js';
import { infoButton, paragraphs } from '../lib/info.js';
import { plainField } from '../lib/inputs.js';
import { toast } from '../lib/toast.js';
import { code, connectMachine } from './machine.js';
import { options } from './options.js';

const VOLUMES = '/var/lib/pterodactyl/volumes';

const folderInfo = () =>
  infoButton(t('Folder of the server'), () =>
    paragraphs(
      t(
        'BeamServ-UI needs direct access to the files of the server, mainly to the folder Resources/Client with the mods.',
      ),
      t(
        'Pterodactyl keeps them under /var/lib/pterodactyl/volumes, in a folder with the long ID of the server.',
      ),
      t('If they are on another machine, you can also share the folder in your network and choose it here.'),
    ),
  );

const modCount = mods => plural(mods, '{n} mod', '{n} mods');

// ask(step, server) sends what is known so far, connect(code) reaches another machine. next() runs with a folder
// that fits, onpresent(id) if the server is managed on that machine already.
export function folderStep({ walk, ask, connect, server, next, onpresent }) {
  const id = server.panel.server;
  const results = h('div.list.gaps');
  const note = h('p.hint.found');
  const reason = h('div.list.gaps', { hidden: true }); // why nothing was found, and what to do
  const input = h('input', {
    placeholder: `${VOLUMES}/…`,
    'aria-label': t('Folder of the server'),
    autocomplete: 'off',
    autocapitalize: 'none',
    spellcheck: 'false',
    value: server.dir,
    oninput: () => choose(input.value),
  });
  const wanted = h(
    'p.hint',
    {},
    t('You are looking for the folder {x}. In it are ServerConfig.toml and Resources.', { x: id }),
  );
  const place = h('span.lbl');
  const machine = h(
    'div.row.machine',
    { hidden: true },
    icon('server'),
    place,
    iconButton('x', t('This machine'), () => useMachine('', ''), 'small'),
  );
  const byHand = h('div.list.gaps', { hidden: true }, wanted, plainField('folder', input));
  const other = wideButton('folder', t('Choose the folder yourself'), () => openByHand(), 'ghost');
  let found = [];
  let asked = 0;
  let explain = null; // shows why nothing sure was found

  const say = (symbol, line, busy = false) => {
    note.replaceChildren(icon(symbol), h('span', {}, line));
    note.classList.toggle('busy', busy);
  };

  function choose(path) {
    server.dir = path;
    if (input.value !== path) input.value = path;
    list.choose(path);
  }

  const browser = folderBrowser({
    id,
    list: path => ask('browse', { ...server, path }),
    use({ server: path, title, mods }) {
      choose(path);
      say('badge-check', [title || t('Game server'), modCount(mods)].join(' · '));
    },
  });
  byHand.append(browser.el);

  // Looks on another machine from now on, or on this one again without a name
  function useMachine(node, name) {
    Object.assign(server, { node, machine: name, dir: '' });
    showMachine();
    return search();
  }

  function showMachine() {
    machine.hidden = !server.node;
    text(place, t('On {x}', { x: server.machine }));
  }

  async function connected({ ref, name, servers }) {
    const present = servers.find(({ panelId }) => panelId === id);
    if (present && onpresent) onpresent(present.id);
    else await useMachine(ref, name);
  }

  function openByHand() {
    other.hidden = true;
    byHand.hidden = false;
    explain?.();
    const near = server.dir || found[0]?.path || '';
    browser.go(near.replace(/[\\/][^\\/]*$/, '')); // where the server lies, next to the others
  }

  const detail = folder => {
    if (folder.used) return t('Already here as {x}', { x: folder.used });
    if (folder.problem) return translate(folder.problem);
    return [folder.sure && t('Belongs to this server'), modCount(folder.mods), folder.name && folder.path]
      .filter(Boolean)
      .join(' · ');
  };
  let list = options([], '', choose);

  // Looks for the folder of the chosen server
  async function find() {
    const mine = ++asked;
    results.replaceChildren();
    reason.hidden = true;
    say('loader', t('Looking for the folder …'), true);
    const patience = setTimeout(
      () => mine === asked && say('loader', t('Looking on the whole machine …'), true),
      2500,
    );
    const answer = await ask('find', server).catch(error => {
      toast(error.message, 'bad');
      return {};
    });
    clearTimeout(patience);
    if (mine !== asked) return;
    if (answer.machine) {
      Object.assign(server, { node: answer.machine, machine: answer.machineName });
      showMachine();
    }
    const all = answer.folders || [];
    const sure = all.filter(folder => folder.sure && !folder.used);
    // What surely belongs to this server makes all others uninteresting
    found = sure.length ? sure : all;
    const free = found.filter(folder => !folder.used && !folder.problem);
    list = options(
      found.map(folder => ({
        id: folder.path,
        icon: folder.sure ? 'badge-check' : 'folder',
        name: folder.name || folder.path,
        detail: detail(folder),
        disabled: !!(folder.used || folder.problem),
      })),
      server.dir,
      choose,
    );
    results.replaceChildren(list.el);
    if (sure.length === 1 && free.length === 1) choose(free[0].path);
    else if (server.dir && !found.some(({ path }) => path === server.dir)) choose('');

    if (sure.some(folder => folder.problem)) say('circle-alert', translate(sure[0].problem));
    else if (sure.length) say('badge-check', t('Found. Everything fits.'));
    else if (free.length) say('search', t('None has the ID of the server. Is it one of these?'));
    else if (server.node) say('search', t('The folder is not on {x}.', { x: server.machine }));
    else say('search', t('The folder is not on this machine.'));
    explain = sure.length ? null : () => showReason(answer);
    if (!free.length) explain?.();
  }

  let searching;
  const search = () => (searching = find());

  // Says why the folder was not found and what to do about it.
  function showReason({ locked, unlock, docker, node, address }) {
    if (locked) say('lock', t('BeamServ-UI may not open {x}', { x: locked[0] }));
    const where = [node, address && `(${address})`].filter(Boolean).join(' ');
    const lines = locked
      ? unlock
        ? [
            t('Wings lets only root in there. Enter this once on the machine, then search again:'),
            code(unlock),
          ]
        : [t('Start the container as the user the folder belongs to, see user in the compose.yml.')]
      : docker
        ? [
            t(
              'BeamServ-UI runs in Docker and only sees what its compose.yml lists. If Pterodactyl runs on the same machine, add this line there under volumes and enter docker compose up -d:',
            ),
            code(`- ${VOLUMES}:${VOLUMES}`),
          ]
        : [
            where
              ? t('The server runs on another machine: {x}.', { x: where })
              : t('The server runs on another machine.'),
          ];
    const again = wideButton('refresh-cw', t('Search again'), search);
    reason.replaceChildren(
      h(
        'div.reason',
        {},
        ...lines.map(line => (typeof line === 'string' ? h('p', {}, line) : line)),
        (locked || docker) && again,
      ),
    );
    if (!locked) reason.append(connectMachine(connect, connected));
    reason.hidden = false;
  }

  showMachine();
  search();
  return walk().form(
    'folder',
    t('Where are its files?'),
    [machine, h('div.withinfo', {}, note, folderInfo()), results, reason, other, byHand],
    async () => {
      await searching; // whoever is quick does not have to wait and press again
      if (!server.dir.trim()) throw new Error(t('Choose a folder first'));
      const { mods, dir } = await ask('folder', server);
      choose(dir);
      await next();
      toast(`${t('The folder fits')} · ${modCount(mods)}`);
    },
  );
}

// Lets somebody look through the folders of the machine that runs BeamServ-UI. id is the one of the wanted
// server. use(listing) gets a game server as soon as somebody opens its folder or one inside.
function folderBrowser({ id, list, use }) {
  const where = h('div.where');
  const quick = h('div.quick');
  const folders = h('div.folders');
  const problem = h('p.hint', { hidden: true });
  const el = h('div.browser', {}, where, quick, problem, folders);
  let asked = 0;

  const place = ({ path, panel }) =>
    h(
      'button.pill',
      { type: 'button', 'data-tip': panel ? path : null, onclick: () => go(path) },
      icon(panel ? 'layout-dashboard' : 'hard-drive'),
      h('span', {}, panel ? t('Servers of Pterodactyl') : path),
    );

  // Game servers show their name, as the folder is only called after the ID
  const row = ({ name, path, server, title }) => {
    const isWanted = name === id;
    const label = isWanted ? t('Your server') : t('Game server');
    return h(
      'button.folder',
      { type: 'button', class: server ? 'server' : '', onclick: () => go(path) },
      icon(server ? 'badge-check' : 'folder'),
      h('span', {}, title || name),
      server && h('small', {}, title && title !== name ? `${label} · ${name.split('-')[0]}` : label),
      icon('chevron-right', 'next'),
    );
  };

  // Every part of the path leads there: / var / lib
  function crumbs({ path, top }) {
    const isWindows = /^([a-z]:|\\\\)/i.test(path);
    const parts = path.split(/[\\/]/).filter(Boolean);
    const crumb = (name, target) =>
      h('button.crumb', { type: 'button', onclick: () => go(target) }, h('span', {}, name));
    const start = isWindows || (!path && !top) ? crumb(t('Drives'), '') : crumb('/', '/');
    const to = i => {
      const inner = parts.slice(0, i + 1);
      if (path.startsWith('\\\\')) return '\\\\' + inner.join('\\');
      return isWindows ? inner.join('\\') + (i ? '' : '\\') : '/' + inner.join('/');
    };
    return [start, ...parts.map((name, i) => crumb(name, to(i)))];
  }

  async function go(path) {
    const mine = ++asked;
    el.classList.add('busy');
    const answer = await list(path).catch(error => ({ error }));
    if (mine !== asked) return;
    el.classList.remove('busy');
    if (answer.error) {
      problem.hidden = false;
      problem.replaceChildren(icon('circle-alert'), `${path} · ${answer.error.message}`);
      if (!where.children.length && path) go(''); // something has to be there to choose from
      return;
    }
    // At the start, right where the servers most likely are
    if (!path && !where.children.length && answer.shortcuts.length) {
      await go(answer.shortcuts[0].path);
      return;
    }
    problem.hidden = true;
    where.replaceChildren(...crumbs(answer));
    where.scrollLeft = where.scrollWidth;
    quick.replaceChildren(...answer.shortcuts.filter(shortcut => shortcut.path !== answer.path).map(place));
    folders.replaceChildren(...(answer.folders || []).map(row));
    if (!answer.folders?.length) folders.append(h('p.hint', {}, t('No folders in it')));
    if (answer.more) folders.append(h('p.hint', {}, t('There are more. Enter the path above.')));
    folders.scrollTop = 0;
    if (answer.server && !answer.problem) use(answer);
  }

  return { el, go };
}
