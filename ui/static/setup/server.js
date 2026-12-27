// The steps that describe a new server. The first setup and "Add a server" share them.
import { h, icon } from '../lib/dom.js';
import { t, translate } from '../lib/i18n.js';
import { infoButton, link, paragraphs } from '../lib/info.js';
import { eyeButton, plainField, stepper, toggle } from '../lib/inputs.js';
import { folderStep } from './folder.js';
import { connectMachine } from './machine.js';
import { options } from './options.js';

export const emptyServer = () => ({
  kind: '',
  dir: '',
  node: '', // the machine it is on, empty for the one of the website
  machine: '', // its name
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
      t('Sign in to your Pterodactyl panel and click your account at the top right.'),
      t('Open API Credentials and create a key. The description does not matter.'),
      t('Copy the key that starts with ptlc_ and paste it here.'),
    ]),
    paragraphs(
      t(
        'It can do what your account can do. A Pterodactyl user of its own that may only use the game server is safest.',
      ),
    ),
  ]);

const missingInfo = () =>
  infoButton(t('A server is missing?'), () =>
    paragraphs(
      t('The Pterodactyl panel only shows what the user of the API key may see.'),
      t(
        'Open the missing server in the Pterodactyl panel, choose Users and add this user. Or go back and enter a key of somebody who can see it.',
      ),
    ),
  );

// ask(step, server) sends what is known so far to the API and returns the answer. connect(code) reaches another
// machine and returns { ref, name, servers }. done() runs at the end, onpresent(id) if the server is there already.
export function serverSteps({ walk, ask, connect, server, defaults, done, onpresent }) {
  let found = []; // servers the panel offers
  let port = 0; // that is free on the chosen machine
  const connected = []; // machines that were added right now

  const kindButton = (kind, symbol, title, line) =>
    h(
      'button.mode',
      {
        type: 'button',
        onclick: () => {
          server.kind = kind;
          Object.assign(server, { node: '', machine: '', dir: '' });
          walk().go(kind === 'local' ? 'where' : 'panel');
        },
      },
      icon(symbol),
      h('b', {}, title),
      h('small', {}, line),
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
        ),
        kindButton(
          'pterodactyl',
          'layout-dashboard',
          'Pterodactyl',
          t('The server already runs in your Pterodactyl panel.'),
        ),
      ),

    // On which machine a new server is going to run
    where() {
      const other = 'other';
      const machines = [...(defaults().machines || []), ...connected];
      const problem = translate(defaults().unsupported);
      let chosen = server.node || (problem ? other : '');
      const connecting = h('div', {}, connectMachine(connect, joined));
      const choose = id => {
        chosen = id;
        connecting.hidden = id !== other;
      };
      async function joined(machine) {
        if (!machines.some(({ id }) => id === machine.ref)) connected.push({ ...machine, id: machine.ref });
        Object.assign(server, { node: machine.ref, machine: machine.name });
        walk().redraw();
      }
      const list = options(
        [
          { id: '', icon: 'monitor', name: t('This machine'), detail: problem, disabled: !!problem },
          ...machines.map(({ id, name }) => ({ id, icon: 'server', name })),
          { id: other, icon: 'plus', name: t('Another machine') },
        ],
        chosen,
        choose,
      );
      choose(chosen);
      return walk().form('server', t('Where should it run?'), [list.el, connecting], async () => {
        if (chosen === other) throw new Error(t('Connect the machine first'));
        const name = machines.find(({ id }) => id === chosen)?.name || '';
        Object.assign(server, { node: chosen, machine: name });
        const there = chosen ? await ask('defaults', server) : defaults();
        if (there.unsupported) throw new Error(translate(there.unsupported));
        port = there.port;
        walk().go('options');
      });
    },

    options() {
      const wanted = server.options;
      wanted.port = port;
      const isPrivate = toggle(t('Private, not in the server list'), on => void (wanted.private = on), {
        icon: 'eye-off',
      });
      const slots = stepper(
        t('Slots'),
        { icon: 'users', min: 1, max: 200 },
        value => void (wanted.maxPlayers = value),
      );
      isPrivate.set(wanted.private);
      slots.set(wanted.maxPlayers);
      return walk().form(
        'rocket',
        t('Your server'),
        [
          boundField('tag', t('Name of the server'), wanted, 'name', { maxlength: 100, required: true }),
          overline('AuthKey', authKeyInfo()),
          boundField('key', 'AuthKey', wanted, 'authKey', {
            placeholder: '',
            type: 'password',
            maxlength: 80,
            required: true,
          }),
          overline(t('Port'), portInfo()),
          boundField('plug', t('Port'), wanted, 'port', {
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
        overline(t('Address of the Pterodactyl panel')),
        boundField('link', t('Address of the Pterodactyl panel'), server.panel, 'url', {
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
      const choice = options(
        [
          ...known.map(panel => ({
            id: panel.id,
            icon: 'layout-dashboard',
            name: panel.url.replace(/^https?:\/\//, ''),
            detail: t('Same key as {x}', { x: panel.servers.join(', ') }),
          })),
          { id: '', icon: 'plus', name: t('Another Pterodactyl panel or key') },
        ],
        server.panel.like,
        choose,
      );
      choose(server.panel.like);
      return walk().form(
        'layout-dashboard',
        t('Your Pterodactyl panel'),
        [known.length > 0 && choice.el, details],
        async () => {
          found = await ask('panel', server);
          const free = found.filter(({ used }) => !used);
          if (!free.some(({ id }) => id === server.panel.server)) {
            server.panel.server = free.length === 1 ? free[0].id : '';
            Object.assign(server, { node: '', machine: '', dir: '' });
          }
          walk().go('choose');
        },
      );
    },

    choose() {
      const none = found.every(({ used }) => used);
      const list = options(
        found.map(({ id, name, node, used }) => ({
          id,
          name,
          detail: used
            ? t('Already here as {x}', { x: used })
            : [node && t('Node {x}', { x: node }), id.split('-')[0]].filter(Boolean).join(' · '),
          disabled: !!used,
        })),
        server.panel.server,
        id => {
          if (server.panel.server !== id) Object.assign(server, { node: '', machine: '', dir: '' });
          server.panel.server = id;
        },
      );
      return walk().form(
        'server',
        t('Which server?'),
        [
          none && h('p.hint', {}, t('All servers that this key can see are already here.')),
          list.el,
          h('div.withinfo', {}, h('p.hint', {}, t('A server is missing?')), missingInfo()),
        ],
        async () => {
          if (!server.panel.server) throw new Error(t('Choose a server first'));
          walk().go('folder');
        },
      );
    },

    folder: () => folderStep({ walk, ask, connect, server, next: done, onpresent }),
  };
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
