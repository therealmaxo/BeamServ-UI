// The other machines that run game servers for this website
import { api, attempt, remove } from '../lib/api.js';
import { hold, iconButton, wideButton } from '../lib/buttons.js';
import { add, h, icon, text } from '../lib/dom.js';
import { plural, t, translate } from '../lib/i18n.js';
import { infoButton, paragraphs } from '../lib/info.js';
import { renderList } from '../lib/list.js';
import { closeSheet, openSheet } from '../lib/sheet.js';
import { watchUpdate } from '../lib/updating.js';
import { connectMachine } from '../setup/machine.js';

const machinesInfo = () =>
  infoButton(t('Machines'), () =>
    paragraphs(
      t(
        'Game servers may run on other machines, while this website controls all of them. A small service runs there for that.',
      ),
      t('The website connects to port 3011 of the machine. The connection is encrypted.'),
      t('Disconnecting does not stop anything. The game servers there keep running.'),
    ),
  );

const serversChanged = () => dispatchEvent(new Event('serverschanged'));

export function machinesPanel() {
  const rows = h('div.list.gaps');
  let version = ''; // of this website

  const describe = machine =>
    machine.online
      ? [
          machine.version && t('Version {x}', { x: machine.version }),
          plural(machine.servers.length, '{n} server', '{n} servers'),
        ]
          .filter(Boolean)
          .join(' · ')
      : translate(machine.problem) || t('Connecting …');

  const makeRow = machine => {
    const update = iconButton('circle-arrow-up', t('Update'), async () => {
      const path = `nodes/${machine.id}/update`;
      const old = machine.version;
      let now = old;
      await watchUpdate({
        headline: machine.name,
        version: () => now,
        start: () => api(path, {}),
        ask: async () => {
          const answer = await api(path);
          now = answer.version;
          return answer;
        },
        isDone: answer => answer.version !== old,
      });
      load();
    });
    const disconnect = async () => {
      if (await remove('nodes/' + machine.id, t('Disconnected'))) serversChanged();
    };
    return Object.assign(
      h(
        'div.row.machine',
        {},
        h('i.ava', {}, icon('server')),
        h('div.lbl', {}, h('b'), h('small')),
        update,
        hold(iconButton('unlink', t('Disconnect'), null, 'danger'), disconnect),
      ),
      { update, machine },
    );
  };
  const showRow = (row, machine) => {
    Object.assign(row.machine, machine);
    row.classList.toggle('on', machine.online);
    text(row.querySelector('b'), machine.name);
    text(row.querySelector('small'), describe(machine));
    row.update.hidden =
      !(machine.online || machine.foreign) || machine.version === version || machine.way === 'hand';
  };

  async function load() {
    const machines = await attempt(api('nodes'));
    if (machines) renderList(rows, machines, machine => machine.id, makeRow, showRow);
  }

  const connect = () =>
    openSheet(t('Connect a machine'), body =>
      add(
        body,
        h('h2', {}, icon('plus'), t('Connect a machine')),
        connectMachine(
          code => api('nodes', { code }),
          () => {
            closeSheet();
            serversChanged();
          },
        ),
      ),
    );

  return {
    el: h(
      'section.panel',
      {},
      h('h2', {}, icon('server'), t('Machines'), machinesInfo()),
      rows,
      wideButton('plus', t('Connect a machine'), connect, 'ghost'),
    ),
    load(ownVersion) {
      version = ownVersion;
      return load();
    },
  };
}
