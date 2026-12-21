// Where messages about the server go: e-mail, Discord and others
import { api, attempt, post, remove } from '../lib/api.js';
import { hold, iconButton, wideButton } from '../lib/buttons.js';
import { add, h, icon, text } from '../lib/dom.js';
import { ago } from '../lib/format.js';
import { kindTile, settingsForm } from '../lib/forms.js';
import { plural, t, translate } from '../lib/i18n.js';
import { helpFor, infoButton, paragraphs } from '../lib/info.js';
import { pill, plainField, toggle } from '../lib/inputs.js';
import { renderList } from '../lib/list.js';
import { setIcon } from '../lib/motion.js';
import { empty } from '../lib/parts.js';
import { closeSheet, openSheet } from '../lib/sheet.js';
import { servers } from '../lib/state.js';

const channelsInfo = () =>
  infoButton(t('Notifications'), () =>
    paragraphs(
      t(
        'BeamServ-UI writes to you when something happens, for example when the server goes down or a new mod arrives.',
      ),
      t('You can add several ways and choose for each one what it should tell you about.'),
      t('What happens within a few seconds arrives as one message.'),
    ),
  );

export function notificationsView() {
  const rows = h('div.people');
  const none = empty('bell', t('Nobody gets notified yet'));
  none.hidden = true;
  const create = h(
    'button.cta',
    { type: 'button', onclick: chooseKind },
    icon('plus'),
    h('span', {}, t('Add')),
  );
  const hint = h(
    'p.hint.lbl',
    {},
    t('Messages about your servers by e-mail, Discord and more'),
    channelsInfo(),
  );
  let known = { channels: [], kinds: [], events: [] };
  const kindOf = channel => known.kinds.find(kind => kind.id === channel.kind);

  async function load() {
    const answer = await attempt(api('channels'));
    if (!answer) return;
    known = answer;
    none.hidden = known.channels.length > 0;
    renderList(rows, known.channels, channel => channel.id, makeCard, showCard);
  }

  const makeCard = ({ id }) => {
    const open = () => edit(known.channels.find(channel => channel.id === id));
    const body = h('div.lbl', {}, h('b'), h('small'));
    return h(
      'div.person',
      {},
      h('button.open', { type: 'button', onclick: open }),
      h('i.ava', {}, icon('bell')),
      body,
    );
  };
  const showCard = (card, channel) => {
    card.classList.toggle('on', channel.enabled && !channel.error);
    card.classList.toggle('out', channel.enabled && !!channel.error);
    setIcon(card.querySelector('.ava'), kindOf(channel)?.icon || 'bell');
    card.querySelector('.open').setAttribute('aria-label', channel.name);
    text(card.querySelector('b'), channel.name);
    text(card.querySelector('small'), describe(channel));
  };

  function chooseKind() {
    openSheet(t('Add notifications'), body => {
      const tiles = known.kinds.map(kind => kindTile(kind, helpFor(kind), () => showForm(kind)));
      add(body, h('h2', {}, icon('bell'), t('Where to?')), h('div.kinds', {}, tiles));
    });
  }

  const edit = channel => showForm(kindOf(channel), channel);

  function showForm(kind, channel) {
    openSheet(kind.name, (body, foot) => {
      const { rows: fields, values } = settingsForm(kind, channel?.settings, channel?.secrets);
      const name = h('input', {
        placeholder: kind.name,
        'aria-label': t('Label'),
        maxlength: 40,
        value: channel?.name || '',
      });
      const events = new Set(
        channel?.events || known.events.filter(event => event.default).map(event => event.id),
      );
      const chosenServers = new Set(channel?.servers || []);
      let enabled = channel?.enabled ?? true;
      const active = toggle(t('Active'), on => void (enabled = on), { icon: 'bell' });
      active.set(enabled);

      const input = () => ({
        id: channel?.id || 0,
        kind: kind.id,
        name: name.value,
        enabled,
        events: [...events],
        servers: [...chosenServers],
        settings: values(),
      });
      const test = wideButton('send', t('Send a test'), async () => {
        if (!form.reportValidity()) return;
        test.disabled = true;
        await post('channels/test', input(), t('Sent. Have a look whether it arrived'));
        test.disabled = false;
      });
      const form = h(
        'form.list.gaps',
        {
          id: 'channel',
          onsubmit: async event => {
            event.preventDefault();
            if (!(await post('channels', input(), t('Saved')))) return;
            closeSheet();
            load();
          },
        },
        fields,
        h('div.named', {}, h('small', {}, `${t('Label')} (${t('optional')})`), plainField('tag', name)),
        h('h3', {}, t('Tell me when')),
        choices(
          known.events.map(event => ({ id: event.id, name: translate(event.name), icon: event.icon })),
          events,
        ),
        servers.length > 1 && [
          h('h3', {}, t('About which servers? None means all')),
          choices(
            servers.map(server => ({ id: server.id, name: server.name, icon: 'server' })),
            chosenServers,
          ),
        ],
        channel && active,
        test,
      );
      const problem =
        channel?.error && h('p.hint.warn', {}, icon('triangle-alert'), translate(channel.error));
      add(body, h('h2', {}, icon(kind.icon), channel?.name || kind.name, helpFor(kind)), problem, form);

      const save = wideButton('check', t('Save'), null, 'prime');
      save.type = 'submit';
      save.setAttribute('form', 'channel');
      const deleteChannel = async () => {
        if (!(await remove('channels/' + channel.id, t('Deleted')))) return;
        closeSheet();
        load();
      };
      add(
        foot,
        channel
          ? hold(iconButton('trash-2', t('Delete'), null, 'big danger'), deleteChannel)
          : iconButton('chevron-left', t('Back'), chooseKind, 'big'),
        save,
      );
    });
  }

  return {
    el: h('section.panel.always', {}, h('div.bar', {}, hint, create), rows, none),
    load,
  };
}

function describe(channel) {
  if (!channel.enabled) return t('Paused');
  if (channel.error) return translate(channel.error);
  const events = plural(channel.events.length, '{n} event', '{n} events');
  return channel.sentAt ? `${events} · ${t('last one {x}', { x: ago(channel.sentAt) })}` : events;
}

// Tiles that can be switched on and off. The ids of those that are on are kept in chosen.
function choices(options, chosen) {
  const tiles = options.map(option => {
    const change = on => void (on ? chosen.add(option.id) : chosen.delete(option.id));
    const tile = pill(option.name, change, { icon: option.icon });
    tile.set(chosen.has(option.id));
    return tile;
  });
  return h('div.pills', {}, tiles);
}
