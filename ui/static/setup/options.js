// A list to choose one entry from: [{ id, icon, name, detail, disabled }]
import { h, icon } from '../lib/dom.js';

export function options(entries, chosen, onchange) {
  const buttons = entries.map(entry =>
    h(
      'button.option',
      {
        type: 'button',
        role: 'radio',
        disabled: entry.disabled,
        onclick: () => {
          choose(entry.id);
          onchange(entry.id);
        },
      },
      icon(entry.icon || 'server'),
      h('span.lbl', {}, h('b', {}, entry.name), entry.detail && h('small', {}, entry.detail)),
      h('i.radio'),
    ),
  );
  const choose = id =>
    buttons.forEach((button, i) => button.setAttribute('aria-checked', String(entries[i].id === id)));
  choose(chosen);
  return { el: h('div.list.gaps', { role: 'radiogroup' }, buttons), choose };
}
