// The frame around all pages: sidebar, header and the page that is open.
import { iconButton } from '../lib/buttons.js';
import { h, icon, isPhone, scroller, text } from '../lib/dom.js';
import { t } from '../lib/i18n.js';
import { anim, enter, leave, still } from '../lib/motion.js';
import { empty } from '../lib/parts.js';
import { closePopover } from '../lib/popover.js';
import { closeSheet, updateSheet } from '../lib/sheet.js';
import { can, current, live, me } from '../lib/state.js';
import { route } from '../lib/tabs.js';
import accounts from '../pages/accounts.js';
import cockpit from '../pages/cockpit.js';
import maps from '../pages/maps.js';
import mods from '../pages/mods.js';
import players from '../pages/players.js';
import profile from '../pages/profile.js';
import rules from '../pages/rules.js';
import server from '../pages/server.js';
import sky from '../pages/sky.js';
import stats from '../pages/stats.js';
import { createTray } from '../pages/uploads.js';
import { offerUpdate } from '../pages/website.js';
import { connect } from './connection.js';
import { navigation } from './navigation.js';
import { createSearch } from './search.js';
import { serverSwitch } from './servers.js';

export const PAGES = [cockpit, sky, mods, players, maps, rules, stats, server, accounts, profile];

const noServer = {
  id: 'cockpit',
  title: t('Cockpit'),
  icon: 'gauge',
  mount(root) {
    root.append(empty('server', t('You have no rights on any server yet. Ask whoever runs this website.')));
    return {};
  },
};

// Shows the website for the current server. Returns how to take it down again.
export function showShell(root, { onswitch, onadd, onsignout }) {
  const pages = current.id ? PAGES.filter(page => !page.right || can(page.right)) : [noServer, profile];
  const nav = navigation({ pages, onopen: id => open(id), onsearch: () => search.show(), onsignout });
  const servers = serverSwitch({ onswitch, onadd });
  const search = createSearch({ pages, open: (id, tab) => open(id, tab), onswitch });
  const tray = createTray();
  const count = h('span.num');
  const offline = h('div.chip.lost', { hidden: true, 'data-tip': t('Connection lost') }, icon('wifi-off'));
  const news = h(
    'button.chip.news',
    { type: 'button', hidden: !me.update, onclick: () => offerUpdate() },
    icon('circle-arrow-up'),
    h('span', {}, t('Version {x}', { x: me.update })),
  );
  news.setAttribute('data-tip', t('New version of BeamServ-UI'));
  const header = h(
    'header.top',
    {},
    servers.el,
    h('span.space'),
    offline,
    news,
    iconButton('search', t('Search'), () => search.show(), 'topfind'),
    h('div.chip', { 'data-tip': t('Players') }, icon('users'), count),
    iconButton('log-out', t('Sign out'), onsignout, 'topout'),
  );
  const main = h('main');
  const shell = h('div.shell', {}, nav.el, header, main, tray.el);
  let page = null;

  function open(id, tab = '', { push = true } = {}) {
    const next = pages.find(page => page.id === id) || pages[0];
    if (page?.definition === next && !tab) {
      nav.show(next.id);
      return;
    }
    route.page = next.id;
    route.tab = tab;
    const address = '/' + next.id + (tab ? '/' + tab : '');
    if (push) history.pushState({}, '', address);
    else if (location.pathname.split('/')[1] !== next.id) history.replaceState({}, '', '/' + next.id);
    document.title = `${next.title} · ${me.title || 'BeamNG'}`;
    closeSheet();
    closePopover();
    nav.show(next.id);
    mount(next);
  }

  function mount(next) {
    const direction = page ? Math.sign(pages.indexOf(next) - pages.indexOf(page.definition)) : 0;
    if (page) dismiss(page, direction);
    const el = h('div.page', { 'data-page': next.id });
    still(el);
    main.append(el);
    page = { definition: next, el, ...next.mount(el) };
    scroller().scrollTo(0, 0);
    page.update?.();
    tray.update();
    const from = isPhone() ? { x: direction * 14, y: 0 } : { x: 0, y: (direction || 1) * 12 };
    enter(el.querySelectorAll(':scope > :not([data-own-motion], [hidden])'), { step: 40, ...from });
  }

  // The old page fades out exactly where it is, even if it was scrolled.
  function dismiss({ el, destroy }, direction) {
    const rect = el.getBoundingClientRect();
    const frame = main.getBoundingClientRect();
    destroy?.();
    el.inert = true;
    el.classList.add('out');
    Object.assign(el.style, {
      left: rect.left - frame.left + 'px',
      top: rect.top - frame.top + main.scrollTop - scroller().scrollTop + 'px',
      width: rect.width + 'px',
    });
    const axis = isPhone() ? 'X' : 'Y';
    leave(el, { transform: `translate${axis}(${-direction * 12}px)` }, 130);
  }

  function update() {
    servers.update();
    text(count, servers.playerCount());
    page?.update?.();
    tray.update();
    updateSheet();
  }

  nav.attach(shell);
  still(shell);
  root.replaceChildren(shell);
  anim(nav.el, [{ opacity: 0 }, { opacity: 1 }], 400, 'ease');
  anim(header, [{ opacity: 0 }, { opacity: 1 }], 400, 'ease');
  const openAddress = () => {
    const [, id, tab] = location.pathname.split('/');
    open(id || me.prefs.start, tab, { push: false });
  };
  openAddress();
  update();
  addEventListener('popstate', openAddress);
  const disconnect =
    current.id &&
    connect({
      onupdate(parts) {
        Object.assign(live, parts);
        update();
      },
      onstate(connected) {
        offline.hidden = connected;
      },
    });

  return function destroy() {
    removeEventListener('popstate', openAddress);
    if (disconnect) disconnect();
    closeSheet();
    closePopover();
    page?.destroy?.();
    search.destroy();
    tray.destroy();
    nav.destroy();
  };
}
