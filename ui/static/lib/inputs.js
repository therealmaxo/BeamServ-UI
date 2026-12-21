// Controls that show a value from the server and send a new one. All of them have set(value).
import { newestOnly } from './api.js';
import { h, icon, text } from './dom.js';
import { t } from './i18n.js';
import { anim } from './motion.js';

// After a change, values from the server are ignored for a moment: they may still be the old ones.
const SETTLE = 2500;

// The explanation stays in the same line as the last word.
function label(name, info) {
  const words = name.split(' ');
  const last = words.pop();
  return h(
    'span.lbl',
    {},
    words.map(word => word + ' '),
    h('span.together', {}, last, info),
  );
}

// ---------------------------------------------------------------- On and off

function makeSwitch(button, onchange) {
  let wanted;
  let settlesAt = 0;
  const show = on => button.setAttribute('aria-checked', String(!!on));
  button.onclick = async () => {
    wanted = button.getAttribute('aria-checked') !== 'true';
    settlesAt = Date.now() + SETTLE;
    show(wanted);
    if ((await onchange(wanted)) === false) {
      settlesAt = 0;
      show(!wanted);
    }
  };
  return on => {
    if (Date.now() < settlesAt && !!on !== wanted) return;
    settlesAt = 0;
    show(on);
  };
}

export function toggle(name, onchange, { icon: symbol, right = true, info } = {}) {
  const button = h(
    'button.switch',
    { type: 'button', role: 'switch', 'aria-label': name, 'aria-checked': 'false', disabled: !right },
    h('i'),
  );
  const row = h('div.row', {}, symbol && icon(symbol), label(name, info), button);
  row.set = makeSwitch(button, onchange);
  return row;
}

// The same as a tile, for groups of similar switches
export function pill(name, onchange, { icon: symbol, right = true } = {}) {
  const props = { type: 'button', role: 'switch', 'aria-checked': 'false', disabled: !right };
  const button = h('button.pill', props, icon(symbol), h('span', {}, name));
  button.set = makeSwitch(button, onchange);
  return button;
}

// ---------------------------------------------------------------- Numbers

const SLIDER_STEPS = 1000;

// With a curve above 1, small values get more room than large ones.
export function slider(
  name,
  { icon: symbol, min, max, step = 1, curve = 1, format = String, right = true, info },
  onchange,
) {
  const toPosition = value => {
    const part = (Math.min(max, Math.max(min, value)) - min) / (max - min);
    return Math.round(part ** (1 / curve) * SLIDER_STEPS);
  };
  const toValue = position => {
    const value = min + (position / SLIDER_STEPS) ** curve * (max - min);
    return Number((Math.round(value / step) * step).toFixed(6));
  };
  const output = h('output');
  const input = h('input', {
    type: 'range',
    min: 0,
    max: SLIDER_STEPS,
    'aria-label': name,
    disabled: !right,
  });
  const send = newestOnly(onchange);
  let settlesAt = 0;

  const paint = value => {
    input.style.setProperty('--f', input.value / SLIDER_STEPS);
    input.setAttribute('aria-valuetext', format(value));
    text(output, format(value));
  };
  input.oninput = () => {
    settlesAt = Date.now() + SETTLE;
    const value = toValue(input.value);
    paint(value);
    send(value);
  };
  const row = h('div.row.slide', {}, symbol && icon(symbol), label(name, info), output, input);
  row.set = value => {
    if (value == null || Date.now() < settlesAt) return;
    input.value = toPosition(Number(value));
    paint(Number(value));
  };
  return row;
}

export function stepper(name, { icon: symbol, min = 0, max = 1000, right = true, info } = {}, onchange) {
  let value = 0;
  let settlesAt = 0;
  let timer = 0;
  const input = h('input', { type: 'text', inputmode: 'numeric', 'aria-label': name, disabled: !right });

  const change = wanted => {
    if (!Number.isFinite(wanted)) {
      input.value = value;
      return;
    }
    const direction = Math.sign(wanted - value);
    value = Math.min(max, Math.max(min, Math.round(wanted)));
    input.value = value;
    settlesAt = Date.now() + SETTLE;
    if (direction) {
      const from = { transform: `translateY(${direction * 5}px)`, opacity: 0.4 };
      anim(input, [from, { transform: 'none', opacity: 1 }], 180);
    }
    clearTimeout(timer);
    timer = setTimeout(() => onchange(value), 450);
  };
  input.onchange = () => change(parseInt(input.value, 10));

  const button = (symbolName, hint, by) =>
    h(
      'button',
      { type: 'button', 'aria-label': hint, disabled: !right, onclick: () => change(value + by) },
      icon(symbolName),
    );
  const less = button('minus', t('{x}: less', { x: name }), -1);
  const more = button('plus', t('{x}: more', { x: name }), 1);
  const row = h(
    'div.row',
    {},
    symbol && icon(symbol),
    label(name, info),
    h('div.stepper', {}, less, input, more),
  );
  row.set = next => {
    if (next == null || Date.now() < settlesAt || document.activeElement === input) return;
    value = Number(next);
    input.value = value;
  };
  return row;
}

// ---------------------------------------------------------------- Text

// A line of text with its own button to send it. With keep it goes on showing what was sent,
// with mayBeEmpty an empty text is fine as well.
export function field(name, options, onsend) {
  const { icon: symbol, go = 'check', right = true, keep = false, mayBeEmpty = false, ...props } = options;
  const input = h('input', {
    type: 'text',
    placeholder: name,
    'aria-label': name,
    autocomplete: 'off',
    spellcheck: 'false',
    disabled: !right,
    ...props,
  });
  const send = h(
    'button.go',
    { type: 'submit', 'aria-label': t('{x}: send', { x: name }), disabled: !right },
    icon(go),
  );
  let known = '';
  const mark = () => form.classList.toggle('dirty', input.value !== known);
  const form = h(
    'form.field',
    {
      onsubmit: async event => {
        event.preventDefault();
        const value = input.value.trim();
        if ((!value && !mayBeEmpty) || (await onsend(value)) === false) return;
        known = keep ? input.value : '';
        input.value = known;
        mark();
      },
    },
    symbol && icon(symbol),
    input,
    send,
  );
  input.oninput = mark;
  form.input = input;
  form.set = value => {
    if (document.activeElement === input || form.classList.contains('dirty')) return;
    known = input.value = value ?? '';
  };
  return form;
}

export function searchField(name, onchange) {
  const find = event => onchange(event.target.value.trim().toLowerCase());
  const input = h('input', { type: 'search', placeholder: t('Search'), 'aria-label': name, oninput: find });
  return h('label.field.find', {}, icon('search'), input);
}

// A plain input with a symbol, for forms that are sent as a whole
export function plainField(symbol, input, ...more) {
  return h('label.field', {}, icon(symbol), input, ...more);
}

// Makes a password readable and unreadable again.
export function eyeButton(...inputs) {
  const button = h('button.ib.small', { type: 'button', 'aria-label': t('Show password') }, icon('eye'));
  button.onclick = () => {
    const show = inputs[0].type === 'password';
    for (const input of inputs) input.type = show ? 'text' : 'password';
    button.replaceChildren(icon(show ? 'eye-off' : 'eye'));
    inputs.at(-1).focus();
  };
  return button;
}
