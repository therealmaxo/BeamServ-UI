// The steps that describe a new server. The first setup and "Add a server" share them.
import { iconButton } from '../lib/buttons.js';
import { h, icon } from '../lib/dom.js';
import { plural, t, translate } from '../lib/i18n.js';
import { infoButton, link, paragraphs } from '../lib/info.js';
import { eyeButton, plainField, stepper, toggle } from '../lib/inputs.js';
import { toast } from '../lib/toast.js';

export const emptyServer = () => ({
  kind: '',
  dir: '',
  panel: { url: '', key: '', server: '', like: '' },
  database: { host: '', user: '', pass: '', name: 'panel' },
  options: { name: '', authKey: '', map: '', port: 30814, maxPlayers: 8, maxCars: 10, private: false },
  gameOwner: '',
  restart: true,
});

// An input that keeps object[key] up to date
export function boundField(symbol, label, object, key, props = {}) {
  const input = h('input', {
    placeholder: label,
    'aria-label': label,
    autocomplete: 'off',
    autocapitalize: 'none',
    spellcheck: 'false',
    ...props,
    value: object[key],
    oninput: () => {
      object[key] = props.type === 'number' ? Number(input.value) : input.value;
    },
  });
  return plainField(symbol, input, props.type === 'password' && eyeButton(input));
}

// A label above a field, with an explanation if needed
export const overline = (label, info) => h('small.overline', {}, label, info);

const steps = lines =>
  h(
    'ol',
    {},
    lines.map(line => h('li', {}, line)),
  );

const authKeyInfo = () =>
  infoButton('AuthKey', () => [
    paragraphs(t('BeamMP needs to know who runs a server. The key is free.')),
    steps([
      t('Open keymaster.beammp.com and sign in with Discord.'),
      t('Choose Keys, then Create New Key, and give it any name.'),
      t('Copy the key and paste it here. Every server needs a key of its own.'),
    ]),
    link('https://keymaster.beammp.com', t('Open the page for it')),
  ]);

const portInfo = () =>
  infoButton(t('Port'), () =>
    paragraphs(
      t(
        'Players connect to this port. So that friends outside your network can join, open it in your router for TCP and UDP.',
      ),
      t('Every server on the same machine needs a port of its own.'),
    ),
  );

const panelKeyInfo = () =>
  infoButton(t('API key'), () => [
    steps([
      t('Sign in to your panel and click your account at the top right.'),
      t('Open API Credentials and create a key. The description does not matter.'),
      t('Copy the key that starts with ptlc_ and paste it here.'),
    ]),
    paragraphs(
      t(
        'It can do what your account can do. A panel user of its own that may only use the game server is safest.',
      ),
    ),
  ]);

const folderInfo = () =>
  infoButton(t('Folder of the server'), () =>
    paragraphs(
      t(
        'BeamServ-UI needs direct access to the files of the server, mainly to the folder Resources/Client with the mods.',
      ),
      t('BeamServ-UI looks for it by itself. If it finds nothing, choose it with the folder button.'),
      t(
        'Pterodactyl keeps them under /var/lib/pterodactyl/volumes, in a folder with the long ID of the server.',
      ),
      t('If BeamServ-UI runs in Docker, that folder must be listed under volumes in its compose.yml.'),
    ),
  );

// ask(step, server) sends what is known so far to the API and returns the answer. done() runs at the end.
export function serverSteps({ walk, ask, server, defaults, done }) {
  let found = []; // servers the panel offers

  const kindButton = (kind, symbol, title, line, problem) =>
    h(
      'button.mode',
      {
        type: 'button',
        disabled: !!problem,
        onclick: () => {
          server.kind = kind;
          walk().go(kind === 'local' ? 'options' : 'panel');
        },
      },
      icon(symbol),
      h('b', {}, title),
      h('small', {}, problem || line),
      icon('chevron-right', 'next'),
    );

  return {
    kind: () =>
      h(
        'section.panel.step',
        {},
        h('h2', {}, icon('server'), t('How does the server run?')),
        kindButton(
          'local',
          'rocket',
          t('New server'),
          t('BeamServ-UI downloads the BeamMP server and runs it itself.'),
          translate(defaults().unsupported),
        ),
        kindButton(
          'pterodactyl',
          'layout-dashboard',
          'Pterodactyl',
          t('The server already runs in your panel.'),
        ),
      ),

    options() {
      const { options } = server;
      options.port = defaults().port;
      const isPrivate = toggle(t('Private, not in the server list'), on => void (options.private = on), {
        icon: 'eye-off',
      });
      const slots = stepper(
        t('Slots'),
        { icon: 'users', min: 1, max: 200 },
        value => void (options.maxPlayers = value),
      );
      isPrivate.set(options.private);
      slots.set(options.maxPlayers);
      return walk().form(
        'rocket',
        t('Your server'),
        [
          boundField('tag', t('Name of the server'), options, 'name', { maxlength: 100, required: true }),
          overline('AuthKey', authKeyInfo()),
          boundField('key', 'AuthKey', options, 'authKey', {
            placeholder: '',
            type: 'password',
            maxlength: 80,
            required: true,
          }),
          overline(t('Port'), portInfo()),
          boundField('plug', t('Port'), options, 'port', {
            type: 'number',
            min: 1024,
            max: 65535,
            required: true,
          }),
          slots,
          isPrivate,
        ],
        done,
      );
    },

    panel() {
      const known = defaults().panels || [];
      const details = h(
        'div.list.gaps',
        {},
        overline(t('Address of the panel')),
        boundField('link', t('Address of the panel'), server.panel, 'url', {
          type: 'url',
          placeholder: 'https://panel.example.com',
        }),
        overline(t('API key'), panelKeyInfo()),
        boundField('key', t('API key'), server.panel, 'key', { type: 'password', placeholder: 'ptlc_…' }),
      );
      const choose = like => {
        server.panel.like = like;
        details.hidden = !!like;
      };
      const choice = radioList(
        [...known.map(({ id, url }) => ({ id, name: url })), { id: '', name: t('Another panel') }],
        server.panel.like,
        choose,
      );
      return walk().form(
        'layout-dashboard',
        t('Your panel'),
        [known.length > 0 && choice, details],
        async () => {
          found = await ask('panel', server);
          if (!found.some(({ id }) => id === server.panel.server)) server.panel.server = found[0].id;
          walk().go('choose');
        },
      );
    },

    choose() {
      const field = boundField('folder', '/var/lib/pterodactyl/volumes/…', server, 'dir', { required: true });
      const input = field.querySelector('input');
      const note = h('small.hint.found');
      const say = (symbol, text) => note.replaceChildren(icon(symbol), h('span', {}, text));
      const use = (path, mods) => {
        server.dir = input.value = path;
        say('badge-check', `${t('Game server')} · ${plural(mods, '{n} mod', '{n} mods')}`);
      };
      const browser = folderBrowser(path => ask('browse', { ...server, path }), use);
      field.append(iconButton('folder', t('Choose the folder'), () => browser.toggle(server.dir), 'small'));

      // Looks for the folder of the chosen server
      let asked = 0;
      const find = async () => {
        const mine = ++asked;
        say('loader', t('Looking for the folder …'));
        note.classList.add('busy');
        const folders = await ask('find', server).then(
          answer => answer.folders || [],
          () => [],
        );
        if (mine !== asked) return;
        note.classList.remove('busy');
        const sure = folders.filter(folder => folder.sure);
        if (sure.length === 1 && !sure[0].problem) {
          use(sure[0].path, sure[0].mods);
          browser.close();
          return;
        }
        if (sure.length === 1) {
          server.dir = input.value = sure[0].path;
          say('circle-alert', translate(sure[0].problem));
          return;
        }
        say('search', t('Not found automatically. Choose the folder below.'));
        browser.open(
          sure[0]?.path || folders[0]?.path || server.dir,
          folders.map(folder => folder.path),
        );
      };
      queueMicrotask(find);

      return walk().form(
        'server',
        t('Which server?'),
        [
          radioList(found, server.panel.server, id => {
            server.panel.server = id;
            server.dir = input.value = '';
            find();
          }),
          overline(t('Folder of the server'), folderInfo()),
          field,
          note,
          browser.el,
        ],
        async () => {
          const { mods } = await ask('folder', server);
          await done();
          toast(`${t('The folder fits')} · ${plural(mods, '{n} mod', '{n} mods')}`);
        },
      );
    },
  };
}

// Lets somebody look through the folders of the machine that runs BeamServ-UI. use(path, mods) gets a game server.
function folderBrowser(list, use) {
  const where = h('code.where');
  const up = iconButton('chevron-left', t('One folder up'), () => go(now.up), 'small');
  const quick = h('div.quick');
  const folders = h('div.folders');
  const el = h('div.browser', { hidden: true }, h('div.at', {}, up, where), quick, folders);
  let now = { up: '' };
  let suggested = [];
  let asked = 0;

  const pill = path =>
    h('button.pill', { type: 'button', onclick: () => go(path) }, icon('hard-drive'), h('span', {}, path));

  async function go(path) {
    const mine = ++asked;
    el.classList.add('busy');
    try {
      const listing = await list(path);
      if (mine !== asked) return;
      now = listing;
    } catch (error) {
      if (mine === asked) toast(error.message, 'bad');
      return;
    } finally {
      if (mine === asked) el.classList.remove('busy');
    }
    where.textContent = now.path || t('Drives');
    up.disabled = now.top || !now.path;
    quick.replaceChildren(...[...new Set([...suggested, ...now.shortcuts])].map(pill));
    folders.replaceChildren(
      ...now.folders.map(folder =>
        h(
          'button.row.folder',
          { type: 'button', class: folder.server ? 'server' : '', onclick: () => go(folder.path) },
          icon(folder.server ? 'badge-check' : 'folder'),
          h('span', {}, folder.name),
          icon('chevron-right', 'next'),
        ),
      ),
    );
    if (!now.folders.length) folders.append(h('small.hint', {}, t('No folders in it')));
    if (now.server && !now.problem) use(now.path, now.mods);
    folders.scrollTop = 0;
  }

  return {
    el,
    open(path, more = []) {
      suggested = more;
      el.hidden = false;
      go(path || '');
    },
    close: () => void (el.hidden = true),
    toggle(path) {
      if (el.hidden) this.open(path, suggested);
      else el.hidden = true;
    },
  };
}

function radioList(options, chosen, onchange) {
  const buttons = options.map(({ id, name }) =>
    h(
      'button.pill',
      {
        type: 'button',
        role: 'radio',
        'aria-checked': String(id === chosen),
        onclick: () => {
          buttons.forEach((button, i) => button.setAttribute('aria-checked', String(options[i].id === id)));
          onchange(id);
        },
      },
      icon('server'),
      h('span', {}, name),
    ),
  );
  return h('div.list.gaps', { role: 'radiogroup' }, buttons);
}

export const restartToggle = server => {
  const row = toggle(t('Restart the server afterwards'), on => void (server.restart = on), {
    icon: 'rotate-cw',
    info: infoButton(t('Restart the server afterwards'), () =>
      paragraphs(
        t(
          'BeamServ-UI installs Cobalt Essentials, CEI and its own WebBridge if they are missing. They load when the server starts.',
        ),
        t('Until then the website shows the server, but cannot control the game.'),
      ),
    ),
  });
  row.set(server.restart);
  return row;
};

export const gameOwnerField = server => [
  overline(
    t('Your BeamMP name (optional)'),
    infoButton(t('Your BeamMP name (optional)'), () =>
      paragraphs(
        t(
          'This player becomes owner in the game and may do everything there. It can also be changed later under Players.',
        ),
      ),
    ),
  ),
  boundField('crown', t('Your BeamMP name (optional)'), server, 'gameOwner', {
    placeholder: '',
    maxlength: 40,
  }),
];
