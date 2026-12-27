// Leads through forms one after the other, with a way back.
import { iconButton } from '../lib/buttons.js';
import { h, icon, isPhone } from '../lib/dom.js';
import { t } from '../lib/i18n.js';
import { anim, enter, leave, shake } from '../lib/motion.js';
import { clearToasts, toast } from '../lib/toast.js';

// steps are functions by name that return the element of a step. path() returns the names of all
// steps that lie ahead and behind, for the dots above.
export function createWalk(stage, { steps, path }) {
  const dots = h('div.steps', { 'aria-hidden': 'true' });
  let current = '';
  let behind = [];

  function show(name, direction = 1) {
    current = name;
    clearToasts(); // they belong to the step before
    const old = stage.firstElementChild;
    const el = steps[name]();
    if (old) {
      old.inert = true;
      Object.assign(old.style, { position: 'absolute', inset: '0 0 auto' });
      leave(old, { transform: `translateX(${-direction * 24}px)` }, 150);
    }
    stage.append(el);
    if (old)
      anim(
        el,
        [
          { opacity: 0, transform: `translateX(${direction * 24}px)` },
          { opacity: 1, transform: 'none' },
        ],
        320,
      );
    else enter([el]);
    const names = path();
    dots.replaceChildren(...names.map((_, i) => h('i', { class: i <= names.indexOf(name) ? 'on' : '' })));
    if (!isPhone()) el.querySelector('input')?.focus({ preventScroll: true });
  }

  // Draws the step that is open again, as after a change of the language
  function redraw() {
    clearToasts();
    stage.replaceChildren(steps[current]());
  }

  function back() {
    const name = behind.pop();
    if (name) show(name, -1);
  }

  return {
    stage,
    dots,
    show,
    redraw,
    isAt: name => name === current,
    go(name) {
      behind.push(current);
      show(name);
    },

    // A step with fields. next() runs when they are filled in; if it throws, the step stays.
    form(symbol, title, children, next, label = t('Next')) {
      const submit = h('button.wide.prime', { type: 'submit' }, h('span', {}, label), icon('chevron-right'));
      const goBack = behind.length > 0 && iconButton('chevron-left', t('Back'), back, 'big');
      const onsubmit = async event => {
        event.preventDefault();
        if (submit.disabled) return;
        submit.disabled = true;
        el.classList.add('busy');
        try {
          await next();
        } catch (error) {
          toast(error.message, 'bad');
          shake(el);
        }
        submit.disabled = false;
        el.classList.remove('busy');
      };
      const el = h(
        'form.panel.step',
        { onsubmit },
        h('h2', {}, icon(symbol), title),
        children,
        h('div.stepfoot', {}, goBack, submit),
      );
      return el;
    },
  };
}
