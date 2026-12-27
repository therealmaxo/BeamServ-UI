// The setup at the very first start
import { api } from '../lib/api.js';
import { app } from '../lib/app.js';
import { otherAddressButton } from '../lib/buttons.js';
import { h } from '../lib/dom.js';
import { language, t, useLanguage } from '../lib/i18n.js';
import { infoButton, paragraphs } from '../lib/info.js';
import { toggle } from '../lib/inputs.js';
import { keepLanguage, languageButton } from '../lib/languages.js';
import { wait } from '../lib/motion.js';
import { toast } from '../lib/toast.js';
import { projectLink } from '../pages/website.js';
import { brand } from '../shell/login.js';
import { progressStep } from './progress.js';
import { boundField, emptyServer, gameOwnerField, restartToggle, serverSteps } from './server.js';
import { createWalk } from './walk.js';

const READ_ONLY_USER = `CREATE USER 'beamserv'@'%' IDENTIFIED BY 'a-long-password';
GRANT SELECT (id, username, email, password, root_admin, use_totp) ON panel.users TO 'beamserv'@'%';
GRANT SELECT (id, uuid, owner_id) ON panel.servers TO 'beamserv'@'%';
GRANT SELECT (user_id, server_id, permissions) ON panel.subusers TO 'beamserv'@'%';`;

const databaseInfo = () =>
  infoButton(t('Sign in with Pterodactyl accounts'), () => [
    paragraphs(
      t(
        'Everybody who may use the server in the Pterodactyl panel can then sign in here with the same password.',
      ),
      t(
        'For that, BeamServ-UI reads the accounts from the database of the Pterodactyl panel. Create a user for it that may only read:',
      ),
    ),
    h('pre', {}, READ_ONLY_USER),
    paragraphs(t('You can leave this out and give your friends accounts of their own on this website.')),
  ]);

export function showSetup(root) {
  const server = emptyServer();
  const account = { name: '', password: '' };
  const draft = { code: decodeURIComponent(location.hash.slice(1)) };
  let defaults = {};
  let usesDatabase = false;

  const ask = (step, more = {}) => api('setup/' + step, { code: draft.code, ...more });
  const withoutDatabase = () => ({ ...server, database: emptyServer().database });

  async function begin() {
    draft.code = draft.code.trim().toUpperCase();
    defaults = await ask('defaults');
    history.replaceState(null, '', '#' + draft.code); // nobody has to enter it again after a reload
  }

  const steps = {
    ...serverSteps({
      walk: () => walk,
      ask: (step, server) => ask(step, { server }),
      // The website only remembers the machine at the end, so the code goes along until then
      connect: async code => ({ ...(await ask('node', { server: { ...server, node: code } })), ref: code }),
      server,
      defaults: () => defaults,
      done: () => walk.go(server.kind === 'local' ? 'account' : 'extras'),
    }),

    code: () =>
      walk.form(
        'key',
        t('Setup'),
        [
          h('p.hint', {}, t('You find the code in the window or log where BeamServ-UI was started.')),
          boundField('key', t('Code from the console'), draft, 'code', { maxlength: 8, required: true }),
        ],
        async () => {
          await begin();
          walk.go('kind');
        },
      ),

    extras() {
      const { database } = server;
      const details = h(
        'div.list.gaps',
        { hidden: !usesDatabase },
        boundField('server', t('Database (host:port)'), database, 'host', { placeholder: '127.0.0.1:3306' }),
        boundField('user', t('Database user'), database, 'user'),
        boundField('key', t('Database password'), database, 'pass', { type: 'password' }),
        boundField('database', t('Name of the database'), database, 'name'),
      );
      const use = toggle(
        t('Sign in with Pterodactyl accounts'),
        on => {
          usesDatabase = on;
          details.hidden = !on;
        },
        { icon: 'users', info: databaseInfo() },
      );
      use.set(usesDatabase);
      return walk.form(
        'sliders-horizontal',
        t('Settings'),
        [restartToggle(server), use, details],
        async () => {
          if (usesDatabase) await ask('database', { server });
          walk.go('account');
        },
      );
    },

    account: () =>
      walk.form(
        'user-plus',
        t('Your account'),
        [
          h('p.hint', {}, t('With it you sign in to this website. It may do everything.')),
          boundField('user', t('Your name'), account, 'name', {
            minlength: 3,
            maxlength: 40,
            required: true,
            autocomplete: 'username',
          }),
          boundField('key', t('Password, at least 10 characters'), account, 'password', {
            type: 'password',
            minlength: 10,
            maxlength: 200,
            required: true,
            autocomplete: 'new-password',
          }),
          gameOwnerField(server),
        ],
        async () => {
          await ask('finish', { server: usesDatabase ? server : withoutDatabase(), ...account, language });
          walk.show('run');
        },
        t('Set up'),
      ),

    run() {
      const progress = progressStep();
      progress
        .follow(() => ask('progress'))
        .then(finished)
        .catch(error => {
          walk.show('account', -1);
          toast(error.message, 'bad');
        });
      return progress.el;
    },
  };

  async function finished() {
    await api('login', { ...account, stay: true, app: !!app }).catch(() => {}); // then it is done on the usual page
    await wait(700);
    location.replace('/');
  }

  const walk = createWalk(h('div.stage'), {
    steps,
    path: () => {
      const ofServer =
        server.kind === 'local' ? ['where', 'options'] : ['panel', 'choose', 'folder', 'extras'];
      return ['code', 'kind', ...ofServer, 'account', 'run'];
    },
  });

  // Changing the language keeps the step and everything that was entered
  const languages = () =>
    languageButton(async code => {
      keepLanguage(code);
      if (walk.isAt('run')) return; // the website opens in it
      await useLanguage(code);
      frame();
      walk.redraw();
    });

  function frame() {
    root.replaceChildren(
      h(
        'div.setup',
        {},
        otherAddressButton(),
        h('div.setuptop', {}, brand(''), languages()),
        walk.dots,
        walk.stage,
        projectLink(),
      ),
    );
  }

  frame();
  if (!draft.code) {
    walk.show('code');
    return;
  }
  begin().then(
    () => walk.show('kind'),
    () => {
      draft.code = '';
      walk.show('code');
    },
  );
}
