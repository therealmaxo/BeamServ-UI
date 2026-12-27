// The first page of the apps for Windows, Linux and Android: which BeamServ-UI should it show?
// The app itself answers the requests below. They are all GET, as Android does not hand over more than the address.
import '../lib/app.js';
import { iconButton, wideButton } from '../lib/buttons.js';
import { h, icon, isPhone } from '../lib/dom.js';
import { language, t, translate } from '../lib/i18n.js';
import { infoButton, paragraphs } from '../lib/info.js';
import { plainField } from '../lib/inputs.js';
import { keepLanguage, languageButton } from '../lib/languages.js';
import { enter, shake, wait } from '../lib/motion.js';
import { toast } from '../lib/toast.js';
import { TIME_TO_SEE, followUpdate, updateView } from '../lib/updating.js';
import { projectLink } from '../pages/website.js';

const HERE = 'here'; // stands for the servers on this computer
const root = document.getElementById('app');
const wantsToChoose = location.hash === '#choose';

async function ask(what, values = {}) {
  const address = new URL('../api/' + what, location);
  address.search = new URLSearchParams(values);
  const answer = await (await fetch(address)).json();
  if (answer.error) throw new Error(translate(answer.error));
  return answer;
}

const addressInfo = () =>
  infoButton(t('Address'), () =>
    paragraphs(
      t('The address you also use in the browser, for example beam.example.com.'),
      t('At home it can also be the IP address with the port, for example 192.168.1.20:3010.'),
    ),
  );

const hostInfo = () =>
  infoButton(t('Run servers on this computer'), () =>
    paragraphs(
      t('Then this computer is the game server. No other machine is needed.'),
      t('Your servers run as long as this window is open.'),
    ),
  );

// Shows an update of the app itself. Afterwards the app starts again.
function showUpdate() {
  const view = updateView(t('Update the app'), () => location.replace(location.pathname));
  root.replaceChildren(h('div.setup.start', {}, h('section.panel.startbox.updatebox', {}, view.el)));
  enter(root.querySelectorAll('.panel'));
  return view;
}

async function watchInstallation() {
  const view = showUpdate();
  let version = '';
  try {
    await followUpdate(
      view,
      () => ask('update'),
      answer => {
        version = answer.version;
        return answer.progress.part === 1;
      },
    );
    view.done(version);
  } catch (error) {
    view.fail(error.message);
  }
}

function show({ version, canHost, hosting, places, update }) {
  const input = h('input', {
    type: 'url',
    inputmode: 'url',
    placeholder: 'beam.example.com',
    'aria-label': t('Address'),
    autocomplete: 'off',
    autocapitalize: 'none',
    spellcheck: 'false',
    required: true,
  });
  const form = h(
    'form.list.gaps',
    { novalidate: true, onsubmit: event => event.preventDefault() },
    h('small.overline', {}, t('Address'), addressInfo()),
    plainField('link', input),
    h(
      'button.wide.prime',
      { type: 'submit', onclick: () => open(input.value) },
      h('span', {}, t('Connect')),
      icon('chevron-right'),
    ),
  );
  const box = h('section.panel.startbox', {}, form, places.length > 0 && placeList(places));

  async function go(what, values) {
    if (box.inert) return;
    box.inert = true;
    root.firstChild.classList.add('busy');
    try {
      location.href = (await ask(what, values)).address;
    } catch (error) {
      toast(error.message, 'bad');
      shake(box);
    }
    box.inert = false;
    root.firstChild.classList.remove('busy');
  }
  const open = address => {
    if (address === HERE) go('host');
    else if (address.trim()) go('open', { address });
    else input.focus();
  };

  function placeList(places) {
    return h(
      'div.list',
      {},
      places.map(place => {
        const host = place.address.replace(/^https?:\/\//, '');
        const row = h(
          'div.person',
          {},
          h('button.open', {
            type: 'button',
            'aria-label': place.name || host,
            onclick: () => open(place.address),
          }),
          h('i.ava.on', {}, icon('server')),
          h('div.lbl', {}, h('b', {}, place.name || host), place.name && h('small', {}, host)),
          iconButton(
            'x',
            t('Remove from this list'),
            async () => {
              await ask('forget', { address: place.address });
              row.remove();
            },
            'small',
          ),
        );
        return row;
      }),
    );
  }

  const host =
    canHost &&
    h(
      'div.host',
      {},
      wideButton(
        'monitor',
        hosting ? t('Your servers on this computer') : t('Run servers on this computer'),
        () => go('host'),
      ),
      hostInfo(),
    );
  const newer =
    update &&
    wideButton('circle-arrow-up', t('Install version {x}', { x: update }), async () => {
      await ask('install');
      watchInstallation();
    });
  root.replaceChildren(
    h(
      'div.setup.start',
      {},
      h(
        'div.setuptop',
        {},
        h('h1.brand', {}, 'BeamServ-UI', h('small', {}, t('Version {x}', { x: version }))),
        languageButton(code => {
          keepLanguage(code);
          location.reload();
        }),
      ),
      box,
      host,
      newer,
      projectLink(),
    ),
  );
  enter(root.querySelectorAll('.setuptop, .panel, .host, .project'), { step: 60 });
  if (!isPhone() && !places.length) input.focus();
}

// Goes to the last address without showing the form. Only the name of the app is there meanwhile.
async function goOn(address) {
  const line = h('small', {}, t('Connecting'));
  const splash = h('div.setup.splash', {}, h('h1.brand', {}, 'BeamServ-UI', line), h('i.runner'));
  root.replaceChildren(splash);
  const slow = setTimeout(() => {
    splash.append(wideButton('link', t('Another address'), () => (location.hash = '#choose'), 'ghost'));
    enter([splash.lastChild]);
  }, 4000);
  try {
    location.href = (await (address === HERE ? ask('host') : ask('open', { address }))).address;
  } finally {
    clearTimeout(slow);
  }
}

async function begin() {
  const state = await ask('state', { language });
  if (state.updated) {
    showUpdate().done(state.updated);
    await wait(TIME_TO_SEE);
  }
  const mayGoOn = state.last && !state.notice && !wantsToChoose;
  const problem = state.notice
    ? translate(state.notice)
    : mayGoOn && (await goOn(state.last).catch(error => error.message));
  if (!mayGoOn || problem) show(state);
  if (problem) toast(problem, 'bad');
}

addEventListener('hashchange', () => location.reload());
if (location.hash === '#update') watchInstallation();
else begin();
