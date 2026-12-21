import { enter, glide, leave, stopMoving } from './motion.js';

const isShown = el => el.getClientRects().length > 0;
const itemsIn = box => [...box.children].filter(el => el._key !== undefined && !el._leaving);

// Keeps the children of a box in line with data. What is new fades in, what is gone fades out, the rest
// glides to its place. With a direction (-1 or 1) it turns a page: the old leaves to one side, the new
// comes in from the other.
export function renderList(box, items, keyOf, make, patch, direction = 0) {
  const have = new Map(itemsIn(box).map(el => [el._key, el]));
  const keys = items.map(keyOf);
  const same = keys.length === have.size && [...have.keys()].every((key, i) => key === keys[i]);
  if (same) {
    items.forEach((item, i) => patch?.(have.get(keys[i]), item));
    return;
  }
  const wasEmpty = have.size === 0;
  const visible = !wasEmpty && isShown(box);
  const before = new Map();
  if (visible) for (const [key, el] of have) before.set(key, el.getBoundingClientRect());

  removeMissing(box, have, new Set(keys), before, direction);

  const fresh = [];
  items.forEach((item, i) => {
    let el = have.get(keys[i]);
    if (!el) {
      el = make(item);
      el._key = keys[i];
      fresh.push(el);
      have.set(keys[i], el);
    }
    patch?.(el, item);
    if (box.children[i] !== el) box.insertBefore(el, box.children[i] || null);
  });

  if (visible) moveToNewPlaces(have, before);
  if (visible || wasEmpty) enter(fresh, direction ? { step: 10, x: direction * 24, y: 0 } : {});
}

function removeMissing(box, have, wanted, before, direction) {
  const visible = before.size > 0;
  const frame = box.getBoundingClientRect();
  if (visible) for (const el of have.values()) stopMoving(el);
  for (const [key, el] of have) {
    if (wanted.has(key)) continue;
    have.delete(key);
    if (!visible) {
      el.remove();
      continue;
    }
    const rect = before.get(key);
    el._leaving = true;
    el.inert = true;
    Object.assign(el.style, {
      position: 'absolute',
      left: rect.left - frame.left - box.clientLeft + box.scrollLeft + 'px',
      top: rect.top - frame.top - box.clientTop + box.scrollTop + 'px',
      width: rect.width + 'px',
      height: rect.height + 'px',
      margin: 0,
      pointerEvents: 'none',
    });
    box.append(el);
    if (direction) leave(el, { transform: `translateX(${-direction * 24}px)` }, 140);
    else leave(el, { transform: 'scale(.96)' }, 180);
  }
}

function moveToNewPlaces(elements, before) {
  for (const [key, el] of elements) {
    const old = before.get(key);
    if (!old) continue;
    const now = el.getBoundingClientRect();
    const dx = old.left - now.left;
    const dy = old.top - now.top;
    const nearScreen = Math.min(now.top, old.top) < innerHeight + 100;
    if (Math.abs(dx) + Math.abs(dy) > 1 && nearScreen) glide(el, dx, dy, 360);
  }
}
