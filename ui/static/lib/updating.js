// Shows how far an update is: a bar that fills up, and a green tick at the end.
import { h, layer, svg, text } from './dom.js';
import { t, translate } from './i18n.js';
import { SOFT, anim, leave, wait } from './motion.js';

const LONGEST_SILENCE = 2 * 60 * 1000; // while the program starts again

// How long the tick stays before it goes on.
export const TIME_TO_SEE = 1900;

// cancel closes the view after a problem.
export function updateView(headline, cancel) {
  const dial = svg(
    '0 0 120 120',
    'updatedial',
    `<circle class="u-wave" cx="60" cy="60" r="52"/><circle class="u-rail" cx="60" cy="60" r="52"/>
    <circle class="u-lap" cx="60" cy="60" r="52" pathLength="100"/>
    <g class="u-arrow"><path d="M60 36v36"/><path d="m45 58 15 15 15-15"/></g><path class="u-ground" d="M42 86h36"/>
    <path class="u-tick" pathLength="100" d="m39 62 15 15 28-31"/>
    <path class="u-mark" d="M60 38v28M60 80v.1"/>`,
  );
  const title = h('b', {}, headline);
  const line = h('small', { role: 'status' }, t('Starting'));
  const number = h('small.num');
  const bar = h('div.updatebar', { role: 'progressbar', 'aria-label': headline }, h('i'));
  const close = h('button.wide', { type: 'button', hidden: true, onclick: cancel }, t('Close'));
  const el = h(
    'div.updating',
    { 'data-state': 'run' },
    dial,
    title,
    bar,
    h('div.updateline', {}, line, number),
    close,
  );

  function to(state, headline, below) {
    el.dataset.state = state;
    text(title, headline);
    text(line, below);
    text(number, '');
  }

  return {
    el,
    show({ step, part }) {
      const percent = Math.round(part * 100);
      bar.classList.toggle('waiting', part >= 1);
      bar.style.setProperty('--done', part);
      bar.setAttribute('aria-valuenow', percent);
      text(line, translate(step));
      text(number, part > 0 && part < 1 ? percent + ' %' : '');
    },
    done(version) {
      this.show({ step: '', part: 1 });
      to('done', t('Done'), t('Version {x} is installed', { x: version }));
    },
    fail(message) {
      to('failed', t('That did not work'), message);
      close.hidden = false;
      close.focus();
    },
  };
}

// Asks again and again until isDone says so, and throws the problem if there is one.
// ask returns the progress, see internal/update/state.go. It may fail while the program starts again.
export async function followUpdate(view, ask, isDone) {
  let heard = performance.now();
  for (;;) {
    await wait(400);
    const answer = await ask().catch(() => null);
    if (answer) heard = performance.now();
    if (answer && isDone(answer)) return;
    if (answer?.progress.error) throw new Error(translate(answer.progress.error));
    if (answer && !answer.progress.step) throw new Error(t('The old version is still running'));
    if (performance.now() - heard > LONGEST_SILENCE) {
      throw new Error(t('The update takes longer than usual. Have a look at the log of BeamServ-UI'));
    }
    view.show(answer?.progress || { step: 'Restarting', part: 1 });
  }
}

// Runs an update in front of everything else. start begins it. version is the new one, or a function that
// tells it afterwards. Returns whether it worked.
export function watchUpdate({ headline, version, start, ask, isDone }) {
  return new Promise(resolve => {
    const focusedBefore = document.activeElement;
    const shade = h('div.shade.deep');
    const finish = worked => {
      removeEventListener('keydown', keepKeys, true);
      card.inert = true;
      leave(shade, {}, 260, 'ease');
      leave(card, { transform: 'scale(.97)' }, 220);
      if (focusedBefore?.isConnected) focusedBefore.focus({ preventScroll: true });
      resolve(worked);
    };
    const view = updateView(headline, () => finish(false));
    const card = h(
      'section.updatecard',
      { role: 'dialog', 'aria-modal': 'true', 'aria-label': headline, tabindex: -1 },
      view.el,
    );
    // There is nothing to do but to wait. After a problem there is one button, which has the focus.
    const keepKeys = event => {
      const failed = view.el.dataset.state === 'failed';
      if (failed && event.key === 'Escape') finish(false);
      if (failed && ['Enter', ' '].includes(event.key)) return;
      event.preventDefault();
      event.stopPropagation();
    };
    addEventListener('keydown', keepKeys, true);
    layer().append(shade, card);
    anim(shade, [{ opacity: 0 }, { opacity: 1 }], 300, 'ease');
    const small = { opacity: 0, transform: 'translateY(14px) scale(.98)' };
    anim(card, [small, { opacity: 1, transform: 'none' }], 420, SOFT);
    card.focus({ preventScroll: true });

    (async () => {
      try {
        await start();
        await followUpdate(view, ask, isDone);
        view.done(typeof version === 'function' ? version() : version);
        await wait(TIME_TO_SEE);
        finish(true);
      } catch (error) {
        view.fail(error.message);
      }
    })();
  });
}
