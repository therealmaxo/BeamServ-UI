// One search for everything: sections, settings, players, mods, maps, cars, groups and servers.
// Ctrl+K or / opens it from anywhere.
import { h, icon, isPhone, layer } from '../lib/dom.js';
import { readable } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { allMaps } from '../lib/maps.js';
import { anim } from '../lib/motion.js';
import { empty, groupIcon, groupName } from '../lib/parts.js';
import { closePopover } from '../lib/popover.js';
import { closeSheet } from '../lib/sheet.js';
import { can, current, list, live, servers } from '../lib/state.js';
import { route } from '../lib/tabs.js';
import { hideTooltip } from '../lib/tooltip.js';
import { showMod, titleOf } from '../pages/mods.js';
import { showPlayer } from '../pages/player.js';
import { showCar, showGroup } from '../pages/rules.js';

const MOST = 6; // of each kind
const WITH_SETTINGS = ['sky', 'players', 'rules', 'server', 'profile'];

const plain = words => words.normalize('NFD').replace(/\p{M}/gu, '').replaceAll('_', ' ').toLowerCase();

export function createSearch({ pages, open, onswitch }) {
  let settings = null; // read once, they do not change
  let dialog = null;

  // Sets every page with settings up out of sight and reads what is on it. So the search always
  // knows exactly what this account can see.
  function readSettings() {
    const found = [];
    const { tab: openTab } = route;
    for (const page of pages.filter(page => WITH_SETTINGS.includes(page.id))) {
      const root = h('div');
      const mounted = page.mount(root);
      const tabs = new Map();
      for (const button of root.querySelectorAll('[role=tab]')) {
        const { tab } = button.dataset;
        const name = button.textContent;
        tabs.set(tab, name);
        found.push({
          kind: t('Settings'),
          symbol: button.querySelector('.i'),
          name,
          where: page.title,
          run: () => open(page.id, tab),
        });
      }
      for (const el of root.querySelectorAll('.row, .pill, .field:not(.find)')) {
        const name = nameOf(el);
        const tab = el.closest('[data-tab]')?.dataset.tab || '';
        if (!name || found.some(other => other.page === page && other.name === name && other.tab === tab))
          continue;
        const where = [page.title, tabs.get(tab)].filter(Boolean).join(' · ');
        const run = () => {
          open(page.id, tab);
          point(name);
        };
        found.push({ kind: t('Settings'), page, tab, symbol: el.querySelector('.i'), name, where, run });
      }
      mounted.destroy?.();
    }
    route.tab = openTab;
    return found;
  }

  // The order here is the one of the kinds in the list
  function everything() {
    settings ??= current.id ? readSettings() : [];
    const { game, mods } = live;
    const inPage = id => pages.find(page => page.id === id);
    const rules = inPage('rules');
    const map = inPage('map');
    return [
      ...pages.map(page => ({
        kind: t('Sections'),
        symbol: page.icon,
        name: page.title,
        where: '',
        isPage: true,
        run: () => open(page.id),
      })),
      ...settings,
      ...list(game?.known).map(({ name, group }) => ({
        kind: t('Players'),
        symbol: groupIcon(group),
        name,
        where: groupName(group),
        run: () => showPlayer(name),
      })),
      ...list(mods).map(mod => ({
        kind: t('Mods'),
        symbol: 'package',
        name: titleOf(mod),
        where: '',
        words: mod.file,
        run: () => showMod(mod),
      })),
      ...(map ? allMaps() : []).map(({ id, name, isMod }) => ({
        kind: t('Maps'),
        symbol: 'map',
        name,
        where: isMod ? t('From mods') : t('From the game'),
        words: id,
        run: () => {
          open('map');
          point(name);
        },
      })),
      ...(rules ? list(game?.groups) : []).map(({ name }) => ({
        kind: t('Groups'),
        symbol: groupIcon(name),
        name: groupName(name),
        where: '',
        run: () => showGroup(name, can('rules')),
      })),
      ...(rules ? list(game?.vehicles) : [])
        .filter(car => car.name !== 'default')
        .map(({ name }) => ({
          kind: t('Cars'),
          symbol: 'car-front',
          name: readable(name),
          where: '',
          run: () => showCar(name, can('rules')),
        })),
      ...servers
        .filter(server => server.id !== current.id)
        .map(({ id, name }) => ({
          kind: t('Servers'),
          symbol: 'server',
          name,
          where: '',
          run: () => onswitch(id),
        })),
    ];
  }

  function show() {
    if (dialog) return;
    closeSheet();
    closePopover();
    hideTooltip();
    const all = everything();
    let chosen = 0;
    let results = [];
    let options = [];
    const input = h('input', {
      type: 'search',
      placeholder: t('Search everything'),
      'aria-label': t('Search everything'),
      autocomplete: 'off',
      spellcheck: 'false',
      role: 'combobox',
      'aria-expanded': 'true',
      'aria-controls': 'hits',
    });
    const rows = h('div.hits', { id: 'hits', role: 'listbox' });
    const box = h(
      'dialog.search',
      { 'aria-label': t('Search') },
      h('label.field', {}, icon('search'), input),
      rows,
    );

    const mark = index => {
      chosen = Math.max(0, Math.min(results.length - 1, index));
      options.forEach((row, i) => row.setAttribute('aria-selected', String(i === chosen)));
      if (chosen === 0) rows.scrollTop = 0;
      else options[chosen]?.scrollIntoView({ block: 'nearest' });
      if (options[chosen]) input.setAttribute('aria-activedescendant', options[chosen].id);
      else input.removeAttribute('aria-activedescendant');
    };
    const go = index => {
      const result = results[index];
      if (!result) return;
      close();
      result.run();
    };
    const draw = () => {
      results = find(all, input.value);
      options = results.map(({ symbol, name, where }, i) =>
        h(
          'button.hit',
          {
            type: 'button',
            id: `hit-${i}`,
            role: 'option',
            tabindex: -1,
            onclick: () => go(i),
            onpointermove: () => chosen !== i && mark(i),
          },
          typeof symbol === 'string' ? icon(symbol) : symbol?.cloneNode(true) || icon('chevron-right'),
          h('span', {}, name),
          h('small', {}, where),
        ),
      );
      const isNew = i => results[i].kind !== results[i - 1]?.kind;
      rows.replaceChildren(
        ...options.flatMap((row, i) =>
          isNew(i) ? [h('small.hitkind', { role: 'presentation' }, results[i].kind), row] : [row],
        ),
      );
      if (!results.length) rows.append(empty('search', t('Nothing found')));
      mark(0);
    };
    input.oninput = draw;
    box.addEventListener('keydown', event => {
      event.stopPropagation(); // the page behind has keys of its own
      if (event.isComposing) return;
      const by = { ArrowDown: 1, ArrowUp: -1 }[event.key];
      if (by) mark(chosen + by);
      else if (event.key === 'Enter') go(chosen);
      else return;
      event.preventDefault();
    });
    box.addEventListener('pointerdown', event => event.target === box && close());
    // The keyboard of a phone lies on top of the page, so the list ends above it
    const seen = window.visualViewport;
    const fit = () => box.style.setProperty('--seen', `${Math.round(seen?.height || innerHeight)}px`);
    seen?.addEventListener('resize', fit);
    fit();
    box.addEventListener('close', () => {
      seen?.removeEventListener('resize', fit);
      box.remove();
      if (dialog === box) dialog = null;
    });

    dialog = box;
    layer().append(box);
    draw();
    box.showModal();
    input.focus();
    anim(
      box,
      [
        { opacity: 0, transform: 'translateY(-10px) scale(0.985)' },
        { opacity: 1, transform: 'none' },
      ],
      220,
    );
  }

  const close = () => dialog?.close();

  function onKey(event) {
    if (event.key === 'Escape') close();
    const isTyping = event.target.closest?.('input, textarea, [contenteditable]');
    const isWanted =
      ((event.ctrlKey || event.metaKey) && !event.shiftKey && event.key.toLowerCase() === 'k') ||
      (event.key === '/' && !isTyping && !event.ctrlKey && !event.metaKey);
    if (!isWanted) return;
    event.preventDefault();
    if (dialog) close();
    else show();
  }
  addEventListener('keydown', onKey);

  return {
    show,
    destroy() {
      removeEventListener('keydown', onKey);
      close();
    },
  };
}

const nameOf = el => {
  const label = el.querySelector(':scope > .lbl, :scope > span')?.firstChild;
  return (label?.textContent || el.querySelector('input')?.getAttribute('aria-label') || '').trim();
};

// The best matches of each kind: whole beginnings, then beginnings of words, then anything inside.
// The kind with the best match comes first.
function find(all, typed) {
  const words = plain(typed).split(/\s+/).filter(Boolean);
  if (!words.length) return all.filter(entry => entry.isPage);
  const kinds = new Map();
  for (const entry of all) {
    const name = plain(entry.name);
    const rest = plain(`${entry.where} ${entry.words || ''}`);
    let score = 0;
    for (const word of words) {
      const at = name.indexOf(word);
      if (at === 0) score += 4;
      else if (at > 0) score += /[\s\-(]/.test(name[at - 1]) ? 3 : word.length > 1 ? 1.5 : -Infinity;
      else if (rest.includes(word)) score += 0.5;
      else score = -Infinity;
    }
    if (score <= 0) continue;
    if (!kinds.has(entry.kind)) kinds.set(entry.kind, []);
    kinds.get(entry.kind).push({ entry, score, order: score - name.length / 200 });
  }
  for (const matches of kinds.values()) matches.sort((a, b) => b.order - a.order);
  return [...kinds.values()]
    .sort(([a], [b]) => b.score - a.score)
    .flatMap(matches => matches.slice(0, MOST).map(({ entry }) => entry));
}

// Shows where on the open page something is
function point(name) {
  setTimeout(() => {
    const root = document.querySelector('.page:not(.out)');
    const candidates = root?.querySelectorAll('.row, .pill, .field, .map') || [];
    const el = [...candidates].find(
      el => el.offsetParent && (nameOf(el) === name || el.querySelector(':scope > b')?.textContent === name),
    );
    if (!el) return;
    el.scrollIntoView({ block: 'center', behavior: 'smooth' });
    el.classList.add('pointed');
    if (!isPhone()) el.querySelector('input, button')?.focus({ preventScroll: true });
    setTimeout(() => el.classList.remove('pointed'), 2200);
  }, 350);
}
