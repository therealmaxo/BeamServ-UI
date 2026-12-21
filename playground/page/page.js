// The website of the playground. It uses the building blocks of BeamServ-UI under /assets.
import { iconButton, wideButton } from '/assets/lib/buttons.js';
import { h, icon } from '/assets/lib/dom.js';
import { language, t } from '/assets/lib/i18n.js';
import { toggle } from '/assets/lib/inputs.js';
import { keepLanguage, languageButton } from '/assets/lib/languages.js';
import { enter } from '/assets/lib/motion.js';
import { openSheet } from '/assets/lib/sheet.js';
import { tabs } from '/assets/lib/tabs.js';
import { toast } from '/assets/lib/toast.js';
import { CHECKS, EXAMPLES, german } from './texts.js';

// Texts of the playground itself exist in English and German only.
const say = text => (language === 'de' && german[text]) || text;
const ask = async (path, options) => (await fetch(path, options)).json();
const values = await ask('/api/values');
let state = await ask('/api/state');

async function act(action, value = '', on = false) {
  const answer = await ask('/api/do', {
    method: 'POST',
    headers: { 'X-App': '1' },
    body: JSON.stringify({ action, value, on }),
  });
  if (answer.error) {
    toast(answer.error, 'bad');
    return;
  }
  state = answer;
  refresh();
}

const heading = (symbol, text, ...more) => h('h2', {}, icon(symbol), text, ...more);
const doer = (symbol, text, action, value) =>
  wideButton(symbol, say(text), async () => {
    await act(action, value);
    toast(say(text));
  });

// ---------------------------------------------------------------- The two BeamServ-UIs

const codeValue = h('code');
const setupLink = h(
  'a.wide.prime',
  { target: '_blank', rel: 'noopener' },
  icon('external-link'),
  say('Open the setup'),
);
const demoLink = h(
  'a.wide.prime',
  { target: '_blank', rel: 'noopener' },
  icon('external-link'),
  say('Open the demo'),
);
const setupState = h('span.state');
const demoState = h('span.state');

const start = h(
  'div.duo',
  {},
  h(
    'section.panel',
    {},
    heading('rocket', say('Setup'), setupState),
    h(
      'p',
      {},
      say(
        'An empty BeamServ-UI, like right after the installation. Go through everything from the beginning.',
      ),
    ),
    copyLine(say('Setup code'), () => state.setup.code, codeValue),
    setupLink,
    doer('undo-2', 'Start the setup from the beginning', 'reset', 'setup'),
  ),
  h(
    'section.panel',
    {},
    heading('gauge', say('Demo'), demoState),
    h('p', {}, say('Everything is set up: two servers, mods, players, accounts, notifications and a cloud.')),
    copyLine(t('Name'), () => 'owner'),
    copyLine(t('Password'), () => 'playground'),
    demoLink,
    doer('undo-2', 'Set up the demo again', 'reset', 'demo'),
  ),
);

function copyLine(label, get, code = h('code', {}, get())) {
  const copy = async () => {
    await copyText(get());
    toast(say('Copied'));
  };
  return h(
    'button.value',
    { type: 'button', onclick: copy },
    h('span', {}, h('small', {}, label), code),
    icon('copy'),
  );
}

// Without HTTPS the browser offers no clipboard, so a field has to help out.
async function copyText(text) {
  if (navigator.clipboard) {
    await navigator.clipboard.writeText(text);
    return;
  }
  const field = h('textarea', { style: { position: 'fixed', opacity: 0 } });
  field.value = text;
  document.body.append(field);
  field.select();
  document.execCommand('copy');
  field.remove();
}

// ---------------------------------------------------------------- Things that happen

const later = toggle(say('New version of BeamServ-UI'), on => act('later', '', on), {
  icon: 'circle-arrow-up',
});
const cloudAway = toggle(say('Cloud cannot be reached'), on => act('cloudAway', '', on), {
  icon: 'cloud-off',
});
const modsAway = toggle(say('Mod folder is gone'), on => act('modsAway', '', on), { icon: 'folder' });

const events = h(
  'div.duo',
  {},
  h(
    'section.panel',
    {},
    heading('users', say('Players')),
    doer('user-plus', 'Somebody joins', 'join'),
    doer('log-out', 'Everybody leaves', 'leave'),
  ),
  h(
    'section.panel',
    {},
    heading('triangle-alert', say('Trouble in the demo')),
    doer('power', 'The servers crash', 'crash'),
    doer('lock', 'Somebody guesses passwords', 'guess'),
    modsAway,
    h('p', {}, say('Short breaks are not reported: a server has to be off for 1 minute, the folder for 5.')),
  ),
  h(
    'section.panel',
    {},
    heading('cloud', say('Cloud')),
    h('p', {}, say('Put a file into the cloud, or download it and upload it yourself.')),
    EXAMPLES.map(([id, symbol, name]) =>
      h(
        'div.example',
        {},
        icon(symbol),
        h('span.lbl', {}, say(name)),
        iconButton(
          'cloud-download',
          say('Put into the cloud'),
          async () => {
            await act('cloud', id);
            toast(say('It is in the cloud and gets fetched soon'));
          },
          'small',
        ),
        h(
          'a.ib.small',
          { href: '/examples/' + id, 'data-tip': say('Download'), 'aria-label': say('Download') },
          icon('download'),
        ),
      ),
    ),
    cloudAway,
  ),
  h(
    'section.panel',
    {},
    heading('circle-arrow-up', say('Update')),
    h(
      'p',
      {},
      say('BeamServ-UI then finds version 99.0.0 and can install it. Afterwards, reset to go back.'),
    ),
    later,
  ),
);

// ---------------------------------------------------------------- Values for the forms

const groupPanel = ({ title, icon: symbol, values: lines }) =>
  h(
    'section.panel',
    {},
    heading(symbol, labelOf(title)),
    lines.map(line => copyLine(labelOf(line.label), () => line.value)),
  );
const labelOf = label => (say(label) === label ? t(label) : say(label));
const valuePage = groups => h('div.duo', {}, groups.map(groupPanel));

// ---------------------------------------------------------------- Apps

const KINDS = [
  [/windows-setup\.exe$/, 'monitor', 'Windows', 'installer'],
  [/app-windows-amd64\.exe$/, 'monitor', 'Windows', 'portable'],
  [/android/, 'smartphone', 'Android', ''],
  [/amd64\.deb$/, 'terminal', 'Linux', 'Debian, Ubuntu, Mint'],
  [/amd64\.rpm$/, 'terminal', 'Linux', 'Fedora, openSUSE'],
  [/linux-amd64$/, 'terminal', 'Linux', 'single file'],
];
const appLinks = KINDS.flatMap(([expression, symbol, name, detail]) =>
  state.apps
    .filter(app => expression.test(app.file))
    .map(app =>
      h(
        'a.wide',
        { href: '/apps/' + app.file, download: app.file },
        icon(symbol),
        h('span', {}, name, detail && ` · ${say(detail)}`, ` · ${(app.size / 1e6).toFixed(1)} MB`),
      ),
    ),
);
const here = (port, path = '') => `http://${location.hostname}:${port}${path}`;
const appPage = h(
  'div',
  {},
  h(
    'section.panel',
    {},
    heading('smartphone', say('Apps')),
    h(
      'p',
      {},
      say('Install an app and enter one of these addresses. The device must be in the same network.'),
    ),
    copyLine(say('Demo'), () => here(state.demo.port)),
    copyLine(say('Setup'), () => here(state.setup.port)),
    appLinks.length
      ? appLinks
      : h(
          'p',
          {},
          say('There are no builds here. Run deploy/build.sh first, then start the playground again.'),
        ),
  ),
);

// ---------------------------------------------------------------- Checklist

const KEY = 'playground-checks';
const ticked = new Set(JSON.parse(localStorage.getItem(KEY) || '[]'));
const checkButton = text => {
  const button = h(
    'button.check',
    {
      type: 'button',
      role: 'checkbox',
      'aria-checked': String(ticked.has(text)),
      onclick: () => {
        if (!ticked.delete(text)) ticked.add(text);
        localStorage.setItem(KEY, JSON.stringify([...ticked]));
        button.setAttribute('aria-checked', String(ticked.has(text)));
      },
    },
    h('i', {}, icon('check')),
    h('span', {}, say(text)),
  );
  return button;
};
const checkPage = h(
  'div.duo',
  {},
  CHECKS.map(([symbol, title, texts]) =>
    h('section.panel', {}, heading(symbol, say(title)), texts.map(checkButton)),
  ),
);

// ---------------------------------------------------------------- Inbox

const CHANNELS = {
  email: 'mail',
  discord: 'message-square',
  telegram: 'send',
  ntfy: 'smartphone',
  webhook: 'plug',
};
const mails = h('div.mails');
let newest = -1;

const mailCard = m =>
  h(
    'button.mail',
    { type: 'button', style: { '--colour': m.colour || null }, onclick: () => showMail(m) },
    h(
      'header',
      {},
      icon(CHANNELS[m.channel]),
      m.channel,
      h('time', {}, new Date(m.time).toLocaleTimeString(language)),
    ),
    h('b', {}, m.title),
    m.text && h('p', {}, m.text.trim()),
  );

function showMail(m) {
  openSheet(m.title, body => {
    body.append(
      h('h2', {}, m.title),
      m.from && h('p', {}, `${say('From')}: ${m.from}`),
      m.to && h('p', {}, `${say('To')}: ${m.to}`),
      h('p.whole', {}, m.text.trim()),
      h('small', {}, say('What was sent')),
      h('pre.raw', {}, m.raw),
    );
  });
}

const inbox = h(
  'section.panel.inbox',
  {},
  heading(
    'mail',
    say('Inbox'),
    iconButton('trash-2', say('Empty the inbox'), () => act('clear'), 'small'),
  ),
  mails,
);

// ---------------------------------------------------------------- Page

function showState(el, { running, code }, ready, waiting) {
  el.textContent = say(!running ? 'starting' : code ? waiting : ready);
  el.classList.toggle('on', running);
}

function refresh() {
  const { setup, demo, messages } = state;
  showState(setupState, setup, 'set up', 'waiting for you');
  showState(demoState, demo, 'ready', 'being prepared');
  codeValue.textContent = setup.code || '–';
  setupLink.href = here(setup.port, setup.code && '/#' + setup.code);
  demoLink.href = here(demo.port);
  later.set(state.later);
  cloudAway.set(state.cloudAway);
  modsAway.set(state.modsAway);
  const latest = messages[0]?.id ?? 0;
  if (latest === newest) return;
  const added = newest < 0 ? 0 : messages.filter(m => m.id > newest).length;
  newest = latest;
  mails.replaceChildren(
    ...(messages.length
      ? messages.map(mailCard)
      : [h('p.nothing', {}, say('Mails and messages from BeamServ-UI arrive here.'))]),
  );
  enter([...mails.children].slice(0, added));
}

const pages = [
  { id: 'start', icon: 'play', label: say('Start'), el: start },
  { id: 'events', icon: 'sparkles', label: say('Events'), el: events },
  { id: 'setup', icon: 'key', label: say('Server and panel'), el: valuePage(values.setup) },
  { id: 'channels', icon: 'bell', label: say('Notifications'), el: valuePage(values.channels) },
  { id: 'sources', icon: 'cloud', label: say('Cloud'), el: valuePage(values.sources) },
  { id: 'apps', icon: 'smartphone', label: say('Apps'), el: appPage },
  { id: 'checks', icon: 'badge-check', label: say('Checklist'), el: checkPage },
];
document.documentElement.lang = language;
document.getElementById('app').append(
  h(
    'div.ground',
    {},
    h(
      'header.head',
      {},
      h('h1', {}, say('Playground'), h('small', {}, say('Nothing here is real. Break whatever you like.'))),
      languageButton(code => {
        keepLanguage(code);
        location.reload();
      }),
    ),
    tabs(null, pages),
    h(
      'div.pagebox',
      {},
      pages.map(page => page.el),
    ),
    inbox,
  ),
);
refresh();
setInterval(async () => {
  state = await ask('/api/state').catch(() => state);
  refresh();
}, 2000);
