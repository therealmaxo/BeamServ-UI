import { h } from './dom.js';
import { t } from './i18n.js';
import { toast } from './toast.js';

// The clipboard of the browser only works with HTTPS. Without it, the old way is left.
// near is an element beside which the text may be put for a moment.
export async function copy(line, near) {
  if (await modern(line)) return toast(t('Copied'));
  const helper = h('textarea', { readonly: true, style: { position: 'fixed', opacity: 0 } });
  helper.value = line;
  near.after(helper);
  helper.select();
  const done = document.execCommand('copy');
  helper.remove();
  return done ? toast(t('Copied')) : toast(t('That did not work'), 'bad');
}

async function modern(line) {
  try {
    await navigator.clipboard.writeText(line);
    return true;
  } catch {
    return false;
  }
}
