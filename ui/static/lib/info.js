import { h, icon } from './dom.js';
import { t, translate } from './i18n.js';
import { togglePopover } from './popover.js';

// A small button that explains the option next to it. The content is built when it opens.
export function infoButton(title, build) {
  const label = t('Explanation: {x}', { x: title });
  const button = h(
    'button.info-button',
    {
      type: 'button',
      'aria-label': label,
      'aria-expanded': 'false',
      onclick: event => {
        event.preventDefault(); // it may be within a label
        event.stopPropagation();
        togglePopover(button, () => [h('h3', {}, icon('info'), title), build()], { label, cls: 'info' });
      },
    },
    icon('info'),
  );
  return button;
}

export const paragraphs = (...texts) => texts.map(text => h('p', {}, text));

export const link = (url, label) =>
  h('a.link', { href: url, target: '_blank', rel: 'noopener noreferrer' }, label, icon('external-link'));

// Explains how to set up a kind of source or notification, see internal/form.
export const helpFor = kind =>
  infoButton(kind.name, () => [
    h('p', {}, translate(kind.summary)),
    h(
      'ol',
      {},
      kind.help.map(step => h('li', {}, translate(step))),
    ),
    kind.helpUrl && link(kind.helpUrl, t('Open the page for it')),
  ]);
