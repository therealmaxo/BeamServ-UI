// Draws the settings of a source or notification channel as the server describes them, see internal/form.
import { h, icon } from './dom.js';
import { t, translate } from './i18n.js';
import { eyeButton } from './inputs.js';

const INPUT_TYPES = { url: 'url', password: 'password', number: 'number' };
const PLAIN = { autocomplete: 'off', autocapitalize: 'none', spellcheck: 'false' };

// values() returns what was typed in. Passwords that are set already may stay empty.
export function settingsForm(kind, settings = {}, secrets = []) {
  const inputs = kind.fields.map(field => [field.key, makeInput(field, settings[field.key], secrets)]);
  const rows = kind.fields.map((field, i) => {
    const input = inputs[i][1];
    const name = translate(field.label) + (field.optional ? ` (${t('optional')})` : '');
    input.setAttribute('aria-label', name);
    return h(
      'div.named',
      {},
      h('small', {}, name),
      h(
        'label.field',
        {},
        icon(field.icon),
        input,
        field.type === 'password' && eyeButton(input),
        field.type === 'select' && icon('chevron-down'),
      ),
    );
  });
  return { rows, values: () => Object.fromEntries(inputs.map(([key, input]) => [key, input.value])) };
}

function makeInput(field, value = field.default || '', secrets) {
  if (field.type === 'select') {
    const options = field.options.map(o => h('option', { value: o.value }, translate(o.label)));
    const select = h('select', {}, options);
    select.value = value;
    return select;
  }
  const isSet = secrets.includes(field.key);
  return h('input', {
    ...PLAIN,
    type: INPUT_TYPES[field.type] || 'text',
    autocomplete: field.type === 'password' ? 'new-password' : 'off',
    placeholder: isSet ? t('unchanged') : field.placeholder,
    maxlength: field.type === 'number' ? null : 2000,
    required: !field.optional && !isSet && !field.default,
    value,
  });
}

// The choice of kinds as tiles, each with its explanation next to it
export const kindTile = (kind, help, onclick) =>
  h(
    'div.kind',
    {},
    h('button.open', { type: 'button', 'aria-label': kind.name, onclick }),
    icon(kind.icon),
    h('b', {}, translate(kind.name)),
    h('small', {}, translate(kind.summary)),
    help,
  );
