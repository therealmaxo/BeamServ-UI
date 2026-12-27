// The sidebar, which becomes a bar at the bottom on phones
import { h, icon, isPhone } from '../lib/dom.js';
import { t } from '../lib/i18n.js';
import { setIcon } from '../lib/motion.js';
import { me } from '../lib/state.js';
import { marker } from '../lib/tabs.js';

const isMac = /Mac|iPhone|iPad/.test(navigator.platform);
const KEY = 'sidebar';
const IN_BAR = 4; // sections a phone shows at once, the others are behind "More"
const MOST_IN_ROW = 5;
const PARTS = 60; // columns of the grid on phones, so that rows of 1 to 6 sections fill it evenly

export function navigation({ pages, onopen, onsearch, onsignout }) {
  const hasMore = pages.length > IN_BAR + 1;
  const follow = id => event => {
    if (event.metaKey || event.ctrlKey) return; // opens a new tab
    event.preventDefault();
    onopen(id);
  };

  // Where a section is on phones: the first ones in the bar at the bottom, the others in rows above it
  const behind = hasMore ? pages.length - IN_BAR : 0;
  const rows = Math.ceil(behind / MOST_IN_ROW);
  const perRow = Math.ceil(behind / rows) || 0;
  const inBar = PARTS / (hasMore ? IN_BAR + 1 : pages.length);
  const placeOf = i => {
    if (!hasMore || i < IN_BAR) return { '--in-row': rows + 1, '--parts': inBar };
    const row = Math.floor((i - IN_BAR) / perRow);
    const inThisRow = Math.min(perRow, behind - row * perRow);
    return { '--in-row': row + 1, '--parts': PARTS / inThisRow };
  };

  const links = pages.map((page, i) =>
    h(
      'a',
      {
        style: placeOf(i),
        href: '/' + page.id,
        class: [hasMore && i >= IN_BAR && 'rest', page.id === 'profile' && 'phone-only']
          .filter(Boolean)
          .join(' '),
        'data-id': page.id,
        'data-tip': page.title,
        onclick: follow(page.id),
      },
      icon(page.icon),
      h('span', {}, page.title),
    ),
  );
  const more = h(
    'button.navmore',
    {
      type: 'button',
      style: { '--in-row': rows + 1, '--parts': inBar },
      'aria-label': t('More sections'),
      'aria-expanded': 'false',
      onclick: () => raise(!isRaised()),
    },
    icon('menu'),
    h('span', {}, t('More')),
  );
  const fold = h(
    'button.navfold',
    { type: 'button', 'aria-label': t('Sidebar'), onclick: () => unfold(!shell.classList.contains('open')) },
    icon('panel-left'),
    h('span', {}, t('Collapse')),
  );
  const keys = `${isMac ? '⌘' : t('Ctrl')} K`;
  const search = h(
    'button.navsearch',
    { type: 'button', 'data-tip': `${t('Search')} · ${keys}`, 'aria-label': t('Search'), onclick: onsearch },
    icon('search'),
    h('span', {}, t('Search')),
    h('span.keys', {}, keys),
  );
  const profile = h(
    'a.whoami',
    {
      href: '/profile',
      'data-id': 'profile',
      'data-tip': t('Profile'),
      'aria-label': `${t('Profile')}: ${me.name}`,
      onclick: follow('profile'),
    },
    icon(me.owner ? 'crown' : 'user'),
    h('span', {}, me.name),
  );
  const signOut = h(
    'button.navout',
    { type: 'button', 'data-tip': t('Sign out'), 'aria-label': t('Sign out'), onclick: onsignout },
    icon('log-out'),
    h('span', {}, t('Sign out')),
  );

  const box = h('div.links');
  const mark = marker(box, () => {
    const chosen = box.querySelector('[aria-current]');
    const hidden = chosen?.classList.contains('rest') && isPhone() && !isRaised();
    if (hidden) return more; // the open section is behind it
    return chosen?.offsetWidth ? chosen : null;
  });
  box.append(mark.led, ...links, ...(hasMore ? [more] : []));
  const el = h(
    'nav.nav',
    { 'aria-label': t('Sections'), style: { '--rows': rows } },
    fold,
    search,
    box,
    h('div.navfoot', {}, profile, signOut),
  );
  let shell = null;

  const isRaised = () => shell.classList.contains('raised');
  function raise(on) {
    if (!hasMore || on === isRaised()) return;
    shell.classList.toggle('raised', on);
    more.setAttribute('aria-expanded', String(on));
    setIcon(more, on ? 'x' : 'menu');
    mark.place(true);
  }

  function setOpen(on) {
    shell.classList.toggle('open', on);
    fold.setAttribute('aria-expanded', String(on));
    if (on) fold.removeAttribute('data-tip');
    else fold.setAttribute('data-tip', t('Expand'));
  }
  function unfold(on) {
    holdGrids(shell, on);
    setOpen(on);
    try {
      localStorage.setItem(KEY, on ? '1' : '0');
    } catch {
      // storage is blocked
    }
  }

  const listening = new AbortController();
  const { signal } = listening;
  // It stays open while somebody looks through the sections, and closes as soon as they use a page
  addEventListener('pointerdown', event => event.target.closest('.nav') || raise(false), { signal });
  addEventListener('keydown', event => event.key === 'Escape' && raise(false), { signal });

  return {
    el,
    // shell is the element whose classes say how the sidebar looks.
    attach(element) {
      shell = element;
      let wasOpen = false;
      try {
        wasOpen = localStorage.getItem(KEY) === '1';
      } catch {
        // storage is blocked
      }
      setOpen(wasOpen);
    },
    show(id) {
      for (const link of el.querySelectorAll('a')) {
        if (link.dataset.id === id) link.setAttribute('aria-current', 'page');
        else link.removeAttribute('aria-current');
      }
      mark.place(true);
    },
    destroy: () => listening.abort(),
  };
}

// Grids get their final number of columns at once. Otherwise the cards would jump in the middle of the movement.
function holdGrids(shell, willBeOpen) {
  const grids = [...shell.querySelectorAll('main .paged')].filter(
    grid => grid.clientWidth && getComputedStyle(grid).display === 'grid',
  );
  if (!grids.length) return;
  const isOpen = shell.classList.contains('open');
  shell.classList.add('still');
  shell.classList.toggle('open', willBeOpen);
  const columns = grids.map(grid => getComputedStyle(grid).gridTemplateColumns.split(' ').length);
  shell.classList.toggle('open', isOpen);
  shell.getBoundingClientRect(); // applies the styles before transitions are back
  shell.classList.remove('still');
  grids.forEach((grid, i) => {
    grid.style.gridTemplateColumns = `repeat(${columns[i]}, minmax(0, 1fr))`;
  });
  dispatchEvent(new Event('regrid'));
  setTimeout(() => grids.forEach(grid => (grid.style.gridTemplateColumns = '')), 450);
}
