import { api } from '../lib/api.js';
import { otherAddressButton } from '../lib/buttons.js';
import { app } from '../lib/app.js';
import { h, icon, isPhone } from '../lib/dom.js';
import { t } from '../lib/i18n.js';
import { eyeButton, plainField, toggle } from '../lib/inputs.js';
import { keepLanguage, languageButton } from '../lib/languages.js';
import { anim, calm, enter, shake, wait } from '../lib/motion.js';
import { toast } from '../lib/toast.js';
import { projectLink } from '../pages/website.js';

// The name the owner gave the website, or else the usual one
export const brand = title =>
  h('h1.brand', {}, title || 'BeamNG', !title && h('small', {}, t('Server Management')));

const MARKS = 41;
const RED_FROM = 33;

const dial = () =>
  h(
    'div.logindial',
    { 'aria-hidden': 'true' },
    Array.from({ length: MARKS }, (_, i) =>
      h('i', { class: i >= RED_FROM ? 'hot' : '', style: { '--angle': -120 + i * 6 + 'deg', '--n': i } }),
    ),
    h('b'),
  );

// Passwords must not cross the internet in plain text. Within a home network there is often no other way.
const isPrivate =
  /^(localhost|127\.|10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\.|\[|[^.]+$|.+\.(local|lan|home|internal|arpa)$)/;
const isExposed = () => location.protocol === 'http:' && !isPrivate.test(location.hostname);

// What somebody chooses here counts for their account as well, as soon as they are signed in.
const CHOSEN_LANGUAGE = 'language';

function chooseLanguage(code) {
  keepLanguage(code);
  sessionStorage.setItem(CHOSEN_LANGUAGE, code);
  location.reload();
}

async function takeLanguageAlong(account) {
  const language = sessionStorage.getItem(CHOSEN_LANGUAGE);
  if (!language) return;
  sessionStorage.removeItem(CHOSEN_LANGUAGE);
  account.prefs = { ...account.prefs, language };
  await api('profile', account.prefs).catch(() => {}); // it is only about the next time
}

const STAY = 'stay';

function staySwitch() {
  let stay = localStorage.getItem(STAY) !== 'no';
  const row = toggle(
    t('Stay signed in'),
    on => {
      stay = on;
      localStorage.setItem(STAY, on ? 'yes' : 'no');
    },
    { icon: 'lock' },
  );
  row.set(stay);
  return { row, wanted: () => stay };
}

export function showLogin(root, title, onsignedin) {
  const input = (name, label, autocomplete, type = 'text') =>
    h('input', {
      name,
      type,
      placeholder: label,
      'aria-label': label,
      autocomplete,
      autocapitalize: 'none',
      spellcheck: 'false',
      required: true,
    });
  const name = input('username', t('Name or e-mail'), 'username');
  const password = input('password', t('Password'), 'current-password', 'password');
  const start = h('button.ignite', { type: 'submit', 'aria-label': t('Sign in') }, icon('power'));
  const stay = staySwitch();
  const box = h(
    'div.loginbox',
    {},
    plainField('user', name),
    plainField('key', password, eyeButton(password)),
    stay.row,
    start,
  );
  const warning =
    isExposed() &&
    h(
      'p.hint.warn',
      {},
      icon('shield-alert'),
      t('This connection is not encrypted. Others could read your password.'),
    );

  const form = h(
    'form.login',
    {
      onsubmit: async event => {
        event.preventDefault();
        start.disabled = true;
        form.classList.add('busy');
        try {
          const account = await api('login', {
            name: name.value,
            password: password.value,
            stay: stay.wanted(),
            app: !!app,
          });
          form.classList.add('won');
          await takeLanguageAlong(account);
          await wait(calm ? 0 : 850);
          const away = [
            { opacity: 1, transform: 'none' },
            { opacity: 0, transform: 'scale(1.06)' },
          ];
          await anim(form, away, 260, 'ease-in', { fill: 'forwards' }).finished;
          onsignedin(account);
        } catch (error) {
          start.disabled = false;
          form.classList.remove('busy');
          toast(error.message, 'bad');
          shake(box);
          password.select();
        }
      },
    },
    otherAddressButton(),
    languageButton(chooseLanguage, { cls: 'corner' }),
    dial(),
    brand(title),
    warning,
    box,
    projectLink(),
  );
  root.replaceChildren(form);
  enter(form.querySelectorAll('.brand, .warn, .field, .row, .ignite, .project'), { step: 70 });
  if (!isPhone()) name.focus();
}
