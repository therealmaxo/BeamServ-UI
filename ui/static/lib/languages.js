// The button that shows the language and opens a list to choose another one.
import { h, icon, text } from './dom.js';
import { LANGUAGES, language, t } from './i18n.js';
import { closePopover, togglePopover } from './popover.js';

const AUTO = 'auto';

// With mayFollow, the list also offers the language of the browser.
export function languageButton(onchange, { mayFollow = false, cls = '' } = {}) {
  let chosen = language;
  const codes = [...(mayFollow ? [AUTO] : []), ...Object.keys(LANGUAGES)];
  const nameOf = code => (code === AUTO ? t('Like the browser') : LANGUAGES[code].name);

  const row = code =>
    h(
      'button.menu-row',
      {
        type: 'button',
        lang: code === AUTO ? null : code,
        'aria-current': code === chosen ? 'true' : null,
        onclick: () => {
          closePopover();
          if (code !== chosen) onchange(code);
        },
      },
      h('span.lbl', {}, nameOf(code)),
      code === chosen && icon('check'),
    );

  const name = h('span');
  const button = h(
    'button.language',
    {
      type: 'button',
      class: cls,
      'aria-expanded': 'false',
      'aria-label': t('Language'),
      onclick: () => togglePopover(button, () => codes.map(row), { label: t('Language'), cls: 'menu' }),
    },
    icon('globe'),
    name,
    icon('chevron-down', 'chev'),
  );
  button.set = code => {
    chosen = code;
    text(name, nameOf(code));
  };
  button.set(chosen);
  return button;
}

// Remembers the language on this device, also before anybody has signed in.
export function keepLanguage(code) {
  window.theme.keep({ ...window.theme.now, language: code });
}
