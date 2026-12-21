// Cloud folders and network drives that new mods are fetched from
import { attempt, api, ofServer, post, remove } from '../lib/api.js';
import { hold, iconButton, wideButton } from '../lib/buttons.js';
import { add, h, icon, text } from '../lib/dom.js';
import { ago, duration, now, size } from '../lib/format.js';
import { kindTile, settingsForm } from '../lib/forms.js';
import { plural, t, translate } from '../lib/i18n.js';
import { helpFor, infoButton, paragraphs } from '../lib/info.js';
import { plainField, toggle } from '../lib/inputs.js';
import { renderList } from '../lib/list.js';
import { setIcon } from '../lib/motion.js';
import { empty, ring } from '../lib/parts.js';
import { openSheet } from '../lib/sheet.js';
import { live, me } from '../lib/state.js';

const sourcesInfo = () =>
  infoButton(t('Fetch mods automatically'), () =>
    paragraphs(
      t('New files in these folders are downloaded, checked and activated on their own.'),
      t('A file has to lie there unchanged for a while first, so that nothing half uploaded gets fetched.'),
      t('Deleting something in the cloud does not delete it on the server.'),
    ),
  );

// How all sources are doing, in one word and one sentence
export function sourcesState() {
  const sources = live.sources || [];
  const active = sources.filter(source => source.enabled);
  const failing = active.find(source => source.error);
  const waiting = live.waiting?.files.length;
  if (!sources.length) return { state: 'none', tip: t('not connected') };
  if (failing) return { state: 'bad', tip: `${failing.name}: ${translate(failing.error)}` };
  if (!active.length) return { state: 'paused', tip: t('paused') };
  return { state: 'good', tip: waiting ? t('{n} waiting', { n: waiting }) : t('everything fetched') };
}

function describe(source) {
  if (!source.enabled) return t('Paused');
  if (source.error) return translate(source.error);
  if (!source.checked) return t('Connecting …');
  return `${plural(source.files, '{n} file', '{n} files')} · ${t('checked {x}', { x: ago(source.checked) })}`;
}

export function showSources() {
  openSheet(t('Cloud'), (body, foot) => {
    const rows = h('div.list.gaps');
    const waiting = h('div.list');
    const waitingTitle = h('h3', {}, t('Fetched soon'));
    const none = empty(
      'cloud',
      me.owner ? t('Connect a folder, and new mods arrive on their own.') : t('Not connected yet'),
    );
    add(body, h('h2', {}, icon('cloud'), t('Cloud'), sourcesInfo()), rows, none, waitingTitle, waiting);
    if (me.owner) add(foot, wideButton('plus', t('Connect a folder'), chooseKind, 'prime'));

    const makeRow = source =>
      h(
        'button.entry-button',
        { type: 'button', disabled: !me.owner, onclick: () => editSource(source.id) },
        h('i.ava', {}, icon('cloud')),
        h('div.lbl', {}, h('b', {}, source.name), h('small')),
        me.owner && icon('chevron-right'),
      );
    const showRow = (row, source) => {
      const failing = source.enabled && !!source.error;
      row.classList.toggle('on', source.enabled && !failing);
      row.classList.toggle('out', failing);
      setIcon(row.querySelector('.ava'), failing ? 'cloud-off' : 'cloud');
      text(row.querySelector('b'), source.name);
      text(row.querySelector('small'), describe(source));
    };
    const makeFile = file => {
      const progress = ring();
      return Object.assign(h('div.row', {}, progress, h('div.lbl', {}, h('b', {}, file.name), h('small'))), {
        progress,
      });
    };
    const showFile = (row, file) => {
      const { age } = live.waiting;
      const left = file.firstSeen + age - now();
      row.progress.set(1 - Math.max(0, left) / age);
      const when = left > 0 ? t('in {x}', { x: duration(left) }) : t('next');
      text(row.querySelector('small'), `${size(file.size)} · ${when}`);
    };

    const update = () => {
      const sources = live.sources || [];
      const files = live.waiting?.files || [];
      none.hidden = sources.length > 0;
      waitingTitle.hidden = !files.length;
      renderList(rows, sources, source => source.id, makeRow, showRow);
      renderList(waiting, files, file => `${file.source}/${file.id}`, makeFile, showFile);
    };
    update();
    return update;
  });
}

async function chooseKind() {
  const answer = await attempt(api(ofServer('sources')));
  if (!answer) return;
  openSheet(t('Connect a folder'), body => {
    const tiles = answer.kinds.map(kind => kindTile(kind, helpFor(kind), () => showForm(kind)));
    add(body, h('h2', {}, icon('plus'), t('Where are the mods?')), h('div.kinds', {}, tiles));
  });
}

async function editSource(id) {
  const answer = await attempt(api(ofServer('sources')));
  const source = answer?.sources.find(source => source.id === id);
  if (source)
    showForm(
      answer.kinds.find(kind => kind.id === source.kind),
      source,
    );
}

function showForm(kind, source) {
  openSheet(kind.name, (body, foot) => {
    const { rows, values } = settingsForm(kind, source?.settings, source?.secrets);
    const name = h('input', {
      placeholder: kind.name,
      'aria-label': t('Label'),
      maxlength: 40,
      value: source?.name || '',
    });
    let enabled = source?.enabled ?? true;
    const fetchToggle = toggle(t('Fetch new mods'), on => void (enabled = on), { icon: 'cloud-download' });
    fetchToggle.set(enabled);
    const save = wideButton('check', source ? t('Save') : t('Connect'), null, 'prime');
    save.type = 'submit';
    const form = h(
      'form.list.gaps',
      {
        id: 'source',
        onsubmit: async event => {
          event.preventDefault();
          save.disabled = true;
          save.classList.add('busy');
          const input = { id: source?.id || 0, kind: kind.id, name: name.value, enabled, settings: values() };
          const saved = await post(ofServer('sources'), input, source ? t('Saved') : t('Connected'));
          save.disabled = false;
          save.classList.remove('busy');
          if (saved) showSources();
        },
      },
      rows,
      h('div.named', {}, h('small', {}, `${t('Label')} (${t('optional')})`), plainField('tag', name)),
      source && fetchToggle,
    );
    save.setAttribute('form', 'source');
    add(body, h('h2', {}, icon(kind.icon), source?.name || kind.name, helpFor(kind)), form);
    const disconnect = async () => {
      if (await remove(ofServer('sources/' + source.id), t('Disconnected'))) showSources();
    };
    const disconnectButton =
      source && hold(iconButton('unlink', t('Disconnect'), null, 'big danger'), disconnect);
    add(
      foot,
      iconButton('chevron-left', t('Back'), source ? showSources : chooseKind, 'big'),
      disconnectButton,
      save,
    );
  });
}
