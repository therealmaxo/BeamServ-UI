// Connects another machine that runs game servers. Only the small service of BeamServ-UI is installed there.
import { iconButton, wideButton } from '../lib/buttons.js';
import { copy } from '../lib/copy.js';
import { h } from '../lib/dom.js';
import { t } from '../lib/i18n.js';
import { plainField } from '../lib/inputs.js';
import { clearToasts, toast } from '../lib/toast.js';

const INSTALL =
  'curl -fsSL https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.sh | sudo sh -s -- --node';

// Something to enter elsewhere, with a button to copy it
export function code(line) {
  const text = h('pre.selectable', {}, line);
  return h(
    'div.code',
    {},
    text,
    iconButton('copy', t('Copy'), () => copy(line, text), 'small'),
  );
}

// connect(code) reaches the machine, throws the problem or returns what is known about it. onconnected gets that.
export function connectMachine(connect, onconnected) {
  const input = h('input', {
    placeholder: 'BSUI1-…',
    'aria-label': t('Code of the machine'),
    autocomplete: 'off',
    autocapitalize: 'none',
    spellcheck: 'false',
    onkeydown: event => {
      if (event.key !== 'Enter') return;
      event.preventDefault(); // it may stand in a larger form
      button.click();
    },
  });
  const button = wideButton('plug', t('Connect'), async () => {
    if (!input.value.trim()) {
      input.focus();
      return;
    }
    button.disabled = true;
    try {
      const machine = await connect(input.value);
      clearToasts();
      toast(t('{x} is connected', { x: machine.name }));
      await onconnected(machine);
    } catch (error) {
      toast(error.message, 'bad');
    }
    button.disabled = false;
  });
  return h(
    'div.reason',
    {},
    h('p', {}, t('Enter this on the other machine. It installs a small service there, without a website:')),
    code(INSTALL),
    h('p', {}, t('Then enter the code that it shows:')),
    plainField('key', input),
    button,
  );
}
