// Shows how far the installation of a server is.
import { h, text } from '../lib/dom.js';
import { t, translate } from '../lib/i18n.js';
import { wait } from '../lib/motion.js';
import { ring } from '../lib/parts.js';

export function progressStep() {
  const circle = ring('large');
  const headline = h('b', {}, t('Setting up'));
  const part = h('small');
  return {
    el: h('section.panel.step.run', {}, circle, headline, part),

    // Asks again and again until it is done. Throws the problem if there is one.
    async follow(ask) {
      for (;;) {
        await wait(500);
        const state = await ask().catch(() => null); // it may just be busy
        if (!state) continue;
        if (state.error) throw new Error(translate(state.error));
        circle.set(state.done ? 1 : state.part);
        text(part, translate(state.step));
        if (!state.done) continue;
        text(headline, t('Here we go'));
        text(part, '');
        return state;
      }
    },
  };
}
