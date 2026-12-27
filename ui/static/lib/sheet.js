// A sheet that slides in from the right, or from below on phones. There is at most one.
import { iconButton } from './buttons.js';
import { h, isPhone, layer } from './dom.js';
import { t } from './i18n.js';
import { anim, leave, still } from './motion.js';
import { closePopover } from './popover.js';
import { hideTooltip } from './tooltip.js';

const FOCUSABLE = 'button:not(:disabled), input:not(:disabled), select, a[href]';
let open = null;

export const isSheetOpen = () => open !== null;
export const updateSheet = () => open?.update?.();

export function closeSheet() {
  const sheet = open;
  open = null;
  sheet?.close();
}

// build fills the body and, with buttons, the foot of the sheet. It may return a function that runs whenever there is new data.
export function openSheet(title, build) {
  closeSheet();
  hideTooltip();
  closePopover();
  const focusedBefore = document.activeElement;
  const shade = h('div.shade', { onclick: closeSheet });
  const body = h('div.sheetbody');
  const foot = h('div.sheetfoot');
  const panel = h(
    'section.sheet',
    { role: 'dialog', 'aria-modal': 'true', 'aria-label': title, tabindex: -1 },
    h('div.grab'),
    iconButton('x', t('Close'), closeSheet, 'close'),
    body,
    foot,
  );
  body.onscroll = () => panel.classList.toggle('scrolled', body.scrollTop > 16);
  still(panel);
  layer().append(shade, panel);
  const update = build(body, foot);
  if (!foot.children.length) foot.hidden = true;

  const outside = isPhone() ? 'translateY(100%)' : 'translateX(calc(100% + 20px))';
  anim(shade, [{ opacity: 0 }, { opacity: 1 }], 260, 'ease');
  anim(panel, [{ transform: outside }, { transform: 'none' }], 380);
  panel.focus({ preventScroll: true });

  const onKey = event => {
    if (event.key === 'Escape') closeSheet();
    if (event.key === 'Tab') keepFocusIn(panel, event);
  };
  addEventListener('keydown', onKey);
  if (isPhone()) closeBySwipe(panel);

  open = {
    update,
    close() {
      removeEventListener('keydown', onKey);
      closePopover();
      panel.inert = true;
      leave(shade, {}, 220, 'ease');
      leave(panel, { transform: outside, opacity: 1 }, 260, 'cubic-bezier(.4, 0, .8, .5)');
      if (focusedBefore?.isConnected) focusedBefore.focus({ preventScroll: true });
    },
  };
}

function keepFocusIn(panel, event) {
  const all = [...panel.querySelectorAll(FOCUSABLE)].filter(el => el.offsetParent && el.tabIndex >= 0);
  const [from, to] = event.shiftKey ? [all[0], all.at(-1)] : [all.at(-1), all[0]];
  if (document.activeElement !== from && document.activeElement !== panel) return;
  event.preventDefault();
  to.focus();
}

function closeBySwipe(panel) {
  let start = null;
  let dy = 0;
  panel.addEventListener('pointerdown', event => {
    if (!event.target.closest('.grab')) return;
    start = event.clientY;
    dy = 0;
    panel.setPointerCapture(event.pointerId);
    panel.getAnimations().forEach(animation => animation.cancel());
  });
  panel.addEventListener('pointermove', event => {
    if (start === null) return;
    dy = Math.max(0, event.clientY - start);
    panel.style.transform = `translateY(${dy}px)`;
  });
  const release = () => {
    if (start === null) return;
    start = null;
    if (dy > 90) {
      closeSheet();
      return;
    }
    panel.style.transform = '';
    anim(panel, [{ transform: `translateY(${dy}px)` }, { transform: 'none' }], 260);
  };
  panel.addEventListener('pointerup', release);
  panel.addEventListener('pointercancel', release);
}
