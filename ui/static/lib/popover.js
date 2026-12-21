// A small window next to the button that opened it. There is at most one.
import { h, layer } from './dom.js';
import { anim, leave } from './motion.js';
import { hideTooltip } from './tooltip.js';

const EDGE = 12;
let open = null;

export function togglePopover(anchor, build, options) {
  if (open?.anchor === anchor) closePopover();
  else openPopover(anchor, build, options);
}

function openPopover(anchor, build, { label, cls = '', align = 'center' }) {
  closePopover();
  hideTooltip();
  const box = h('div.popover', { role: 'dialog', 'aria-label': label, tabindex: -1, class: cls }, build());
  layer().append(box);
  open = { anchor, box };
  anchor.setAttribute('aria-expanded', 'true');
  const from = place(anchor, box, align);
  anim(
    box,
    [
      { opacity: 0, transform: `translateY(${from}px)` },
      { opacity: 1, transform: 'none' },
    ],
    220,
  );
  box.focus({ preventScroll: true });
}

// Below the button if there is room, otherwise above or beside it. Returns from where it should come in.
function place(anchor, box, align) {
  const r = anchor.getBoundingClientRect();
  const wanted = align === 'start' ? r.left : r.left + r.width / 2 - box.offsetWidth / 2;
  const left = Math.max(EDGE, Math.min(innerWidth - box.offsetWidth - EDGE, wanted));
  const roomBelow = innerHeight - r.bottom - 2 * EDGE;
  const roomAbove = r.top - 2 * EDGE;
  if (box.offsetHeight > Math.max(roomBelow, roomAbove) && r.left > box.offsetWidth + 2 * EDGE) {
    const height = Math.min(box.offsetHeight, innerHeight - 2 * EDGE);
    box.style.maxHeight = height + 'px';
    box.style.left = r.left - box.offsetWidth - EDGE + 'px';
    box.style.top = Math.min(Math.max(EDGE, r.top - height / 2), innerHeight - height - EDGE) + 'px';
    return 0;
  }
  const below = box.offsetHeight <= roomBelow || roomBelow >= roomAbove;
  box.style.maxHeight = Math.min(box.scrollHeight, below ? roomBelow : roomAbove) + 'px';
  box.style.left = left + 'px';
  box.style.top = (below ? r.bottom + 8 : r.top - box.offsetHeight - 8) + 'px';
  return below ? -6 : 6;
}

export function closePopover() {
  if (!open) return;
  const { anchor, box } = open;
  open = null;
  anchor.setAttribute('aria-expanded', 'false');
  const hadFocus = box.contains(document.activeElement);
  box.inert = true;
  leave(box, {}, 120);
  if (hadFocus && anchor.isConnected) anchor.focus({ preventScroll: true });
}

const outside = target => open && !open.box.contains(target) && !open.anchor.contains(target);

addEventListener('pointerdown', event => outside(event.target) && closePopover(), true);
addEventListener('scroll', event => outside(event.target) && closePopover(), true);
addEventListener('resize', closePopover);
addEventListener('keydown', closeByKeyboard, true);

// Whatever lies below, such as a sheet, must not react to the same key.
function closeByKeyboard(event) {
  if (!open) return;
  const focusable = [...open.box.querySelectorAll('button, a')];
  const leavesByTab =
    event.key === 'Tab' &&
    (event.shiftKey || document.activeElement === focusable.at(-1) || !focusable.length);
  if (event.key !== 'Escape' && !leavesByTab) return;
  event.preventDefault();
  event.stopImmediatePropagation();
  closePopover();
}
