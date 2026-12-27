import { api, attempt, newestOnly, post, remove } from '../lib/api.js';
import { app } from '../lib/app.js';
import { iconButton, wideButton } from '../lib/buttons.js';
import { copy } from '../lib/copy.js';
import { add, h, icon, text } from '../lib/dom.js';
import { ago, dateText } from '../lib/format.js';
import { t } from '../lib/i18n.js';
import { infoButton, paragraphs } from '../lib/info.js';
import { eyeButton, plainField, toggle } from '../lib/inputs.js';
import { languageButton } from '../lib/languages.js';
import { pager } from '../lib/pager.js';
import { RIGHTS } from '../lib/parts.js';
import { closeSheet, openSheet } from '../lib/sheet.js';
import { can, current, me } from '../lib/state.js';
import { segment, tabs, textOptions } from '../lib/tabs.js';
import { toast } from '../lib/toast.js';
import { projectLink, REPOSITORY } from './website.js';

const COLOURS = {
  '#ff1f2d': t('Red'),
  '#ff7a1a': t('Orange'),
  '#ffc21a': t('Yellow'),
  '#34d06c': t('Green'),
  '#1cc8c0': t('Teal'),
  '#3d84ff': t('Blue'),
  '#9c62ff': t('Violet'),
  '#ff4fa3': t('Pink'),
  '#f1eeea': t('White'),
};
const DEFAULTS = {
  accent: '#ff1f2d',
  tone: 'black',
  corners: 'round',
  motion: 'full',
  language: 'auto',
  start: 'cockpit',
};

export default {
  id: 'profile',
  title: t('Profile'),
  icon: 'circle-user-round',
  mount(root) {
    const look = lookView();
    const account = accountView();
    const devices = devicesView();
    const apps = appsView();
    root.append(
      tabs('profile', [
        { id: 'look', icon: 'sparkles', label: t('Appearance'), el: look },
        { id: 'account', icon: 'user', label: t('Account'), el: account },
        { id: 'devices', icon: 'monitor', label: t('Devices'), el: devices.el, onshow: devices.load },
        { id: 'apps', icon: 'download', label: t('Apps'), el: apps },
      ]),
      look,
      account,
      devices.el,
      apps,
    );
    return { destroy: devices.destroy };
  },
};

// ---------------------------------------------------------------- Appearance

function lookView() {
  const { prefs } = me;
  const send = newestOnly(() => api('profile', prefs).catch(error => toast(error.message, 'bad')));
  const change = (key, value) => {
    prefs[key] = value;
    window.theme.keep(prefs);
    show();
    return send(true);
  };

  const swatches = Object.entries(COLOURS).map(([colour, name]) =>
    h(
      'button.swatch',
      {
        type: 'button',
        role: 'radio',
        'aria-label': name,
        'data-tip': name,
        'data-colour': colour,
        style: { '--colour': colour },
        onclick: () => change('accent', colour),
      },
      icon('check'),
    ),
  );
  const ownColour = h('input', {
    type: 'color',
    'aria-label': t('Your own colour'),
    oninput: event => change('accent', event.target.value.toLowerCase()),
  });
  const ownSwatch = h('label.swatch.own', { 'data-tip': t('Your own colour') }, icon('pencil'), ownColour);

  const choices = {};
  const choice = (key, name, symbol, options) => {
    choices[key] = segment(options, value => change(key, value), { label: name });
    return h('div.row.choice', {}, icon(symbol), h('span.lbl', {}, name), choices[key]);
  };
  const startPages = [
    { value: 'cockpit', icon: 'gauge', label: t('Cockpit') },
    { value: 'sky', icon: 'cloud-sun', label: t('Sky') },
    { value: 'mods', icon: 'package', label: t('Mods') },
    { value: 'players', icon: 'users', label: t('Players') },
    { value: 'map', icon: 'map', label: t('Map') },
    { value: 'stats', icon: 'chart-line', label: t('Statistics') },
  ];
  const language = languageButton(
    async code => {
      await change('language', code);
      location.reload();
    },
    { mayFollow: true },
  );

  function show() {
    const accent = prefs.accent || DEFAULTS.accent;
    const isOwn = !(accent in COLOURS);
    for (const swatch of swatches)
      swatch.setAttribute('aria-checked', String(swatch.dataset.colour === accent));
    ownSwatch.classList.toggle('on', isOwn);
    ownSwatch.style.setProperty('--colour', isOwn ? accent : 'transparent');
    ownColour.value = accent;
    for (const [key, control] of Object.entries(choices)) control.set(prefs[key] || DEFAULTS[key]);
    language.set(prefs.language || DEFAULTS.language);
  }

  const reset = async () => {
    const hadLanguage = prefs.language && prefs.language !== 'auto';
    for (const key of Object.keys(prefs)) delete prefs[key];
    window.theme.keep(prefs);
    show();
    await send(true);
    if (hadLanguage) location.reload();
  };

  const view = h(
    'section.panel',
    {},
    h(
      'h2',
      {},
      icon('sparkles'),
      t('Accent colour'),
      iconButton('undo-2', t('Back to default'), reset, 'small'),
    ),
    h('div.swatches', { role: 'radiogroup', 'aria-label': t('Accent colour') }, swatches, ownSwatch),
    h(
      'div.opts.two.choices',
      {},
      choice(
        'tone',
        t('Background'),
        'contrast',
        textOptions([
          ['black', t('Black')],
          ['graphite', t('Graphite')],
          ['warm', t('Warm')],
          ['night', t('Night blue')],
        ]),
      ),
      choice(
        'corners',
        t('Corners'),
        'square',
        textOptions([
          ['round', t('Round')],
          ['sharp', t('Sharp')],
        ]),
      ),
      choice(
        'motion',
        t('Motion'),
        'move',
        textOptions([
          ['full', t('Full')],
          ['calm', t('Calm')],
          ['none', t('None')],
        ]),
      ),
      h('div.row.choice', {}, icon('globe'), h('span.lbl', {}, t('Language')), language),
      choice('start', t('Start page'), 'house', startPages),
      app?.zoom && zoomChoice(),
    ),
  );
  show();
  return view;
}

// Only in the apps for Windows and Linux: how large all pages are, see cmd/beamserv-ui-app/frame.js
function zoomChoice() {
  const sizes = ['0.9', '1', '1.1', '1.25', '1.5'].map(factor => [factor, `${Math.round(factor * 100)} %`]);
  const control = segment(textOptions(sizes), factor => app.zoom(factor), { label: t('Size') });
  const show = () => control.set(String(app.zoomed));
  addEventListener('zoom', show);
  show();
  const info = infoButton(t('Size'), () =>
    paragraphs(t('Also with Ctrl and + or −, or with Ctrl and the mouse wheel.')),
  );
  return h('div.row.choice', {}, icon('expand'), h('span.lbl', {}, t('Size'), info), control);
}

// ---------------------------------------------------------------- Apps

const DOWNLOADS = `${REPOSITORY}/releases/latest/download/`;
const SYSTEMS = [
  {
    id: 'windows',
    icon: 'monitor',
    name: 'Windows',
    detail: () => t('Windows 10 and 11'),
    files: [
      ['beamserv-ui-app-windows-setup.exe', () => t('Installer')],
      ['beamserv-ui-app-windows-amd64.exe', () => t('Portable, without installing')],
    ],
    hint: () => t('Windows warns at first, as the app has no paid signature: More info, then Run anyway.'),
  },
  {
    id: 'android',
    icon: 'smartphone',
    name: 'Android',
    detail: () => t('Android 11 or newer'),
    files: [['beamserv-ui-app-android.apk', () => 'APK']],
    hint: () => t('Android asks once whether your browser may install apps.'),
  },
  {
    id: 'linux',
    icon: 'terminal',
    name: 'Linux',
    detail: () => 'Debian, Ubuntu, Mint, Fedora',
    files: [
      ['beamserv-ui-app-linux-amd64.deb', () => '.deb'],
      ['beamserv-ui-app-linux-amd64.rpm', () => '.rpm'],
      ['beamserv-ui-app-linux-amd64', () => t('Single file')],
    ],
  },
];

function thisSystem() {
  const agent = navigator.userAgent;
  if (/android/i.test(agent)) return 'android';
  if (/windows/i.test(agent)) return 'windows';
  return /linux|x11/i.test(agent) ? 'linux' : '';
}

function appsView() {
  const mine = thisSystem();
  const systems = [...SYSTEMS].sort((a, b) => (b.id === mine) - (a.id === mine));
  const download = (file, label, isMain) =>
    h(
      isMain ? 'a.wide.prime' : 'a.wide',
      { href: DOWNLOADS + file, target: '_blank', rel: 'noopener noreferrer' },
      icon('download'),
      h('span', {}, label),
    );
  const address = h('input', {
    value: location.origin,
    readonly: true,
    'aria-label': t('Address for the app'),
  });
  const copyAddress = () => copy(location.origin, address);
  return h(
    'div.list.gaps',
    {},
    h(
      'div.trio.apps',
      {},
      systems.map(system =>
        h(
          'section.panel.system',
          { class: system.id === mine ? 'mine' : '' },
          h('h2', {}, icon(system.icon), system.name),
          h('p.hint', {}, system.detail()),
          system.files.map(([file, label], i) => download(file, label(), i === 0)),
          system.hint && h('p.hint.small', {}, system.hint()),
        ),
      ),
    ),
    h(
      'section.panel',
      {},
      h('h2', {}, icon('link'), t('Address for the app')),
      h('div.field', {}, icon('globe'), address, iconButton('copy', t('Copy'), copyAddress, 'small')),
      h('p.hint', {}, t('Enter it at the first start of the app.')),
    ),
  );
}

// ---------------------------------------------------------------- Account

function accountView() {
  const isOwnAccount = me.kind === 'web';
  const tag = (symbol, name) => h('span', {}, icon(symbol), name);
  const rights = Object.entries(RIGHTS).filter(([right]) => can(right));
  const tags = rights.length
    ? rights.map(([, [symbol, name]]) => tag(symbol, name))
    : tag('eye', t('View only'));

  return h(
    'div.duo',
    {},
    h(
      'section.panel',
      {},
      h(
        'div.who',
        {},
        h('i.ava.xl.on', {}, icon(me.owner ? 'crown' : 'user')),
        h(
          'div',
          {},
          h('h2', {}, me.name),
          h('span.meta', {}, isOwnAccount ? t('Website account') : t('Account of the Pterodactyl panel')),
        ),
      ),
      h('h3', {}, t('Your rights on {x}', { x: current.name || t('this server') })),
      h('div.tags', {}, me.owner ? tag('crown', t('All rights')) : tags),
    ),
    h(
      'section.panel',
      {},
      h('h2', {}, icon('key'), t('Security')),
      isOwnAccount
        ? wideButton('pencil', t('Change password'), changePassword)
        : h('p.hint', {}, t('You change this password in the Pterodactyl panel')),
      h('div.ends', {}, projectLink()),
    ),
  );
}

function changePassword() {
  openSheet(t('Change password'), (body, foot) => {
    const input = (label, autocomplete) =>
      h('input', {
        type: 'password',
        placeholder: label,
        'aria-label': label,
        autocomplete,
        maxlength: 200,
        required: true,
      });
    const old = input(t('Old password'), 'current-password');
    const next = input(t('New password'), 'new-password');
    const save = async event => {
      event.preventDefault();
      const passwords = { old: old.value, password: next.value };
      if (await post('profile/password', passwords, t('Password changed'))) closeSheet();
    };
    add(
      body,
      h('h2', {}, icon('key'), t('Change password')),
      h(
        'form.list.gaps',
        { id: 'password', onsubmit: save },
        plainField('lock', old),
        plainField('key', next, eyeButton(old, next)),
        h('p.hint', {}, t('At least 10 characters. Your other devices are signed out.')),
      ),
    );
    add(foot, h('button.wide.prime', { type: 'submit', form: 'password' }, icon('check'), t('Save')));
  });
}

// ---------------------------------------------------------------- Devices

const DEVICE_ICONS = { computer: 'monitor', phone: 'smartphone', tablet: 'tablet' };

const stayInfo = () =>
  infoButton(t('Stay signed in'), () =>
    paragraphs(
      t('On: this device stays signed in for 30 days after your last visit.'),
      t('Off: you are signed out as soon as you close the browser, after 12 hours at the latest.'),
    ),
  );

function devicesView() {
  const rows = h('div.people');
  const stay = toggle(t('Stay signed in here'), on => post('profile/stay', { stay: on }).then(Boolean), {
    icon: 'lock',
    info: stayInfo(),
  });
  const signOut = async device => {
    if (await remove(`profile/devices/${device.id}`, t('Signed out there'))) load();
  };
  const signOutOthers = wideButton('log-out', t('Sign out everywhere else'), async () => {
    if (await post('profile/signout', {}, t('Signed out everywhere else'))) load();
  });
  const pages = pager(rows, {
    key: device => device.id,
    minRows: 3,
    spare: 80,
    make: device =>
      h(
        'div.person',
        { class: device.here ? 'on' : '', title: t('since {x}', { x: dateText(device.since) }) },
        h('i.ava', {}, icon(DEVICE_ICONS[device.kind])),
        h('div.lbl', {}, h('b', {}, nameOf(device)), h('small')),
        !device.here && iconButton('log-out', t('Sign out there'), () => signOut(device), 'small'),
      ),
    patch: (card, device) => {
      const seen = device.here ? t('This device') : t('active {x}', { x: ago(device.seen) });
      text(card.querySelector('small'), seen);
    },
  });

  async function load() {
    const devices = await attempt(api('profile/devices'));
    if (!devices) return;
    pages.set(devices);
    stay.set(devices.find(device => device.here)?.stays);
    signOutOthers.hidden = devices.length < 2;
  }
  return {
    el: h('section.panel', {}, stay, rows, pages.nav, signOutOthers),
    load,
    destroy: pages.destroy,
  };
}

const nameOf = ({ app, system }) => [app, system].filter(Boolean).join(' · ') || t('Unknown device');
