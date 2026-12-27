import { ofServer, post, remove, attempt, api } from '../lib/api.js';
import { hold, iconButton, wideButton } from '../lib/buttons.js';
import { add, h, icon, layer, text } from '../lib/dom.js';
import { ago, dateText, readable, size } from '../lib/format.js';
import { t, translate } from '../lib/i18n.js';
import { searchField } from '../lib/inputs.js';
import { renderList } from '../lib/list.js';
import { anim, calm, leave, setIcon } from '../lib/motion.js';
import { pager } from '../lib/pager.js';
import { empty } from '../lib/parts.js';
import { closeSheet, openSheet } from '../lib/sheet.js';
import { can, live } from '../lib/state.js';
import { segment } from '../lib/tabs.js';
import { toast } from '../lib/toast.js';
import { showSources, sourcesState } from './sources.js';
import { uploadAll } from './uploads.js';

const KINDS = {
  car: ['car-front', t('Car')],
  map: ['mountain', t('Map')],
  part: ['wrench', t('Parts')],
  ui: ['monitor', 'App'],
  script: ['file-code', t('Script')],
  broken: ['triangle-alert', t('Broken')],
};
const kindOf = mod => KINDS[mod.kind] || ['package', 'Mod'];
export const titleOf = mod => mod.title || readable(mod.file);
const thumbOf = mod => '/api/' + ofServer('thumbs/' + mod.thumb);

const FILTERS = {
  all: () => true,
  car: mod => mod.kind === 'car',
  map: mod => mod.kind === 'map',
  other: mod => mod.kind !== 'car' && mod.kind !== 'map',
};

const loadedThumbs = new Set(); // these do not fade in again

export default {
  id: 'mods',
  title: t('Mods'),
  icon: 'package',
  mount(root) {
    let filter = 'all';
    let wanted = '';
    const filters = segment(
      [
        { value: 'all', icon: 'layout-dashboard', label: t('All') },
        { value: 'car', icon: 'car-front', label: t('Cars') },
        { value: 'map', icon: 'mountain', label: t('Maps') },
        { value: 'other', icon: 'puzzle', label: t('Other') },
      ],
      value => {
        filter = value;
        draw(true);
      },
      { label: t('Kind') },
    );
    filters.set(filter);
    const search = searchField(t('Search mods'), name => {
      wanted = name;
      draw(true);
    });
    const sum = h('span.num.sum');
    const grid = h('div.grid', { 'data-own-motion': true });
    const nothing = empty('package-open', t('Nothing found'));
    const pages = pager(grid, { key: mod => mod.file + mod.sig, make: makeCard });

    const reload = iconButton('refresh-cw', t('Reload mods'), () => {
      anim(reload.firstChild, [{ transform: 'none' }, { transform: 'rotate(360deg)' }], 900, 'ease-in-out');
      return post(ofServer('mods/reload'), {}, t('Reloaded'));
    });
    const cloud = iconButton('cloud', t('Cloud'), showSources, 'cloud');
    cloud.append(h('i.mark'));
    const picker = h('input', { type: 'file', multiple: true, accept: '.zip,.rar,.7z', hidden: true });
    picker.onchange = () => {
      uploadAll([...picker.files]);
      picker.value = '';
    };
    const upload = h(
      'button.cta',
      { type: 'button', 'data-tip': t('Or just drop files here'), onclick: () => picker.click() },
      icon('upload'),
      h('span', {}, t('Upload')),
    );
    root.append(
      h(
        'section.bar',
        {},
        filters,
        search,
        sum,
        h('span.space'),
        ...(can('upload') ? [reload] : []),
        ...(can('delete') ? [iconButton('trash-2', t('Trash'), showTrash)] : []),
        cloud,
        ...(can('upload') ? [upload, picker] : []),
      ),
      grid,
      pages.nav,
      nothing,
    );

    let drawn = null;
    function draw(reset = false) {
      const matches = mod =>
        FILTERS[filter](mod) && `${mod.title} ${mod.file}`.toLowerCase().includes(wanted);
      const mods = (live.mods || []).filter(matches);
      const total = mods.reduce((bytes, mod) => bytes + mod.size, 0);
      pages.set(mods, { reset });
      text(sum, live.mods ? `${mods.length} · ${size(total)}` : '');
      nothing.hidden = mods.length > 0 || !live.mods;
    }

    const stopDropping = can('upload') ? acceptDrops() : () => {};
    return {
      update() {
        if (live.mods !== drawn) {
          drawn = live.mods;
          draw();
        }
        const { state, tip } = sourcesState();
        setIcon(cloud, state === 'bad' ? 'cloud-off' : 'cloud');
        cloud.dataset.state = state;
        cloud.setAttribute('data-tip', `${t('Cloud')} · ${tip}`);
      },
      destroy() {
        pages.destroy();
        stopDropping();
      },
    };
  },
};

function makeCard(mod) {
  const [symbol] = kindOf(mod);
  const picture = mod.thumb
    ? h('img', {
        src: thumbOf(mod),
        alt: '',
        decoding: 'async',
        draggable: 'false',
        class: loadedThumbs.has(mod.thumb) ? 'in' : '',
        onload: event => {
          loadedThumbs.add(mod.thumb);
          event.target.classList.add('in');
        },
      })
    : icon(symbol, 'placeholder');
  const card = h(
    'div.card',
    {},
    h('button.open', { type: 'button', 'aria-label': titleOf(mod), onclick: () => showMod(mod) }),
    h('div.pic', {}, picture),
    h('b', {}, titleOf(mod)),
    h('small', {}, icon(symbol), size(mod.size)),
    can('download') && iconButton('download', t('Download'), () => download(mod), 'small glass get'),
  );
  if (!calm && matchMedia('(hover: hover)').matches) {
    card.onpointermove = event => {
      const rect = card.getBoundingClientRect();
      card.style.setProperty('--light-x', event.clientX - rect.left + 'px');
      card.style.setProperty('--light-y', event.clientY - rect.top + 'px');
    };
  }
  return card;
}

export function showMod(mod) {
  openSheet(titleOf(mod), (body, foot) => {
    const [symbol, kind] = kindOf(mod);
    const twins = (live.mods || []).filter(
      other => other.file !== mod.file && other.ids.some(id => mod.ids.includes(id)),
    );
    const ids = mod.ids.slice(0, 16).map(id => h('span', {}, id.split('/')[1]));
    if (mod.ids.length > ids.length) ids.push(h('span', {}, `+${mod.ids.length - ids.length}`));
    const isFromSource = !['upload', 'folder', 'restore'].includes(mod.origin);
    const chip = (symbolName, label) => h('div.chip', {}, icon(symbolName), label);
    add(
      body,
      mod.thumb
        ? h('div.hero', { style: { 'background-image': `url(${thumbOf(mod)})` } })
        : h('div.hero.none', {}, icon(symbol)),
      h('h2', {}, titleOf(mod)),
      h('p.hint', {}, mod.file),
      h(
        'div.facts',
        {},
        chip(symbol, kind),
        chip('package', size(mod.size)),
        chip('clock', ago(mod.added)),
        isFromSource && chip('cloud', mod.origin),
      ),
      twins.length > 0 &&
        h(
          'p.hint.warn',
          {},
          icon('triangle-alert'),
          t('Contains the same as {x}', { x: twins.map(titleOf).join(', ') }),
        ),
      ids.length > 0 && h('div.tags', {}, ids),
    );
    const moveToTrash = async () => {
      const done = t('Moves to the trash');
      if (await remove(ofServer('mods/' + encodeURIComponent(mod.file)), done)) closeSheet();
    };
    add(
      foot,
      can('delete') && hold(iconButton('trash-2', t('Delete'), null, 'big danger'), moveToTrash),
      can('download') && wideButton('download', t('Download'), () => download(mod), 'prime'),
    );
  });
}

// Asks first, so that a missing right leads to a message and not to a broken file.
async function download(mod) {
  const url = '/api/' + ofServer('mods/' + encodeURIComponent(mod.file));
  const problems = { 403: t('You are not allowed to do that'), 404: t('Mod not found') };
  try {
    const { ok, status } = await fetch(url, { method: 'HEAD' });
    if (status === 401) {
      dispatchEvent(new Event('signedout'));
      return;
    }
    if (!ok) {
      toast(problems[status] || t('The mod folder is not reachable'), 'bad');
      return;
    }
  } catch {
    toast(t('No connection'), 'bad');
    return;
  }
  const link = h('a', { href: url, download: mod.file });
  document.body.append(link);
  link.click();
  link.remove();
  toast(t('Download starts · {x}', { x: size(mod.size) }));
}

function showTrash() {
  openSheet(t('Trash'), body => {
    const rows = h('div.list');
    const note = h('p.hint');
    const nothing = empty('trash-2', t('Empty'));
    nothing.hidden = true;
    add(body, h('h2', {}, icon('trash-2'), t('Trash')), note, rows, nothing);

    const load = async () => {
      const answer = await attempt(api(ofServer('trash')));
      if (!answer) return;
      text(note, t('Emptied after {n} days', { n: answer.days }));
      nothing.hidden = answer.items.length > 0;
      renderList(rows, answer.items, item => item.id, makeRow);
    };
    const makeRow = item => {
      const restore = async () => {
        if (await post(ofServer('trash/' + item.id), {}, t('Is coming back'))) setTimeout(load, 1500);
      };
      const facts = [translate(item.reason), item.user, dateText(item.deleted), size(item.size)].join(' · ');
      return h(
        'div.row',
        {},
        icon('package'),
        h('div.lbl', {}, h('b', {}, readable(item.file)), h('small', {}, facts)),
        iconButton('archive-restore', t('Restore'), restore),
      );
    };
    load();
  });
}

// The whole page takes files that are dropped on it. Returns how to stop that.
function acceptDrops() {
  let depth = 0; // every element that the mouse crosses reports entering and leaving
  let cover = null;
  const hasFiles = event => event.dataTransfer?.types.includes('Files');
  const showCover = () => {
    if (cover) return;
    const hint = h('small', {}, t('.zip · .rar · .7z · bundles as well'));
    cover = h('div.over', { 'aria-hidden': 'true' }, icon('upload'), h('b', {}, t('Drop')), hint);
    layer().append(cover);
    anim(cover, [{ opacity: 0 }, { opacity: 1 }], 200, 'ease');
  };
  const hideCover = () => {
    depth = 0;
    if (cover) leave(cover, {}, 160, 'ease');
    cover = null;
  };
  const listeners = {
    dragenter() {
      depth++;
      showCover();
    },
    dragleave() {
      if (--depth <= 0) hideCover();
    },
    dragover: event => event.preventDefault(),
    drop(event) {
      event.preventDefault();
      hideCover();
      uploadAll([...event.dataTransfer.files]);
    },
  };
  const listening = new AbortController();
  for (const [name, listener] of Object.entries(listeners)) {
    addEventListener(name, event => hasFiles(event) && listener(event), { signal: listening.signal });
  }
  return () => {
    listening.abort();
    hideCover();
  };
}
