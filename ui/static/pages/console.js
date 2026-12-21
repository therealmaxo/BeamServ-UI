// The output of a server that BeamServ-UI runs itself, with a line to type commands
import { api, ofServer, post } from '../lib/api.js';
import { h } from '../lib/dom.js';
import { t } from '../lib/i18n.js';
import { field } from '../lib/inputs.js';

const MAX_LINES = 1200;

const severity = line => (/\[(ERROR|FATAL)\]/.test(line) ? 'bad' : /\[WARN/.test(line) ? 'warning' : '');

export function consoleView() {
  const output = h('div.lines', { tabindex: 0, role: 'log' });
  const nothing = h('p.hint', {}, t('No output yet'));
  const input = field(t('Command'), { icon: 'chevron-right', maxlength: 400 }, async line => {
    return (await post(ofServer('console'), { line })) !== null;
  });
  const el = h('section.panel.always', {}, nothing, output, input);
  let last = 0;
  let loading = false;

  async function load() {
    if (loading || document.hidden || !el.getClientRects().length) return;
    loading = true;
    try {
      const answer = await api(ofServer('console?after=' + last));
      if (answer.last < last) output.replaceChildren(); // BeamServ-UI was restarted
      last = answer.last;
      const atEnd = output.scrollHeight - output.scrollTop - output.clientHeight < 40;
      output.append(...answer.lines.map(line => h('div', { class: severity(line.text) }, line.text)));
      while (output.children.length > MAX_LINES) output.firstChild.remove();
      nothing.hidden = output.children.length > 0;
      if (atEnd) output.scrollTop = output.scrollHeight;
    } catch {
      // the next round tries again
    }
    loading = false;
  }

  const timer = setInterval(load, 900);
  return { el, load, destroy: () => clearInterval(timer) };
}
