// Adds another server to a website that is already set up.
import { api, attempt } from '../lib/api.js';
import { add, h, icon } from '../lib/dom.js';
import { t } from '../lib/i18n.js';
import { closeSheet, openSheet } from '../lib/sheet.js';
import { toast } from '../lib/toast.js';
import { progressStep } from './progress.js';
import { emptyServer, gameOwnerField, restartToggle, serverSteps } from './server.js';
import { createWalk } from './walk.js';

// onadded gets the ID of the new server.
export async function showAdding(onadded) {
  const defaults = await attempt(api('adding'));
  if (!defaults) return;
  const server = emptyServer();
  if (defaults.panels.length) server.panel.like = defaults.panels[0].id;

  const steps = {
    ...serverSteps({
      walk: () => walk,
      ask: (step, server) => api('adding/' + step, server),
      async connect(code) {
        const machine = await api('nodes', { code });
        return { ...machine, ref: machine.id };
      },
      onpresent: id => {
        closeSheet();
        onadded(id);
      },
      server,
      defaults: () => defaults,
      done: () => walk.go('last'),
    }),

    last: () =>
      walk.form(
        'check',
        t('Almost done'),
        [server.kind === 'pterodactyl' && restartToggle(server), gameOwnerField(server)],
        async () => {
          await api('adding/start', server);
          walk.show('run');
        },
        t('Add'),
      ),

    run() {
      const progress = progressStep();
      progress
        .follow(() => api('adding/progress'))
        .then(state => {
          closeSheet();
          onadded(state.server);
        })
        .catch(error => {
          walk.show('last', -1);
          toast(error.message, 'bad');
        });
      return progress.el;
    },
  };
  const walk = createWalk(h('div.stage'), {
    steps,
    path: () => [
      'kind',
      ...(server.kind === 'local' ? ['where', 'options'] : ['panel', 'choose', 'folder']),
      'last',
      'run',
    ],
  });
  openSheet(t('Add a server'), body => {
    add(body, h('h2', {}, icon('plus'), t('Add a server')), walk.dots, walk.stage);
  });
  walk.show('kind');
}
