import { h, icon } from './dom.js';
import { glide, move, SOFT } from './motion.js';

// The coloured mark that glides to the chosen button. It stands right at once when it first shows up
// and when sizes change.
export function marker(box, findChosen) {
  const led = h('i.led');
  let shown = false;
  let glidesUntil = 0;
  const place = (mayGlide = false) => {
    const button = findChosen();
    const glides = mayGlide && shown && !!button;
    if (!mayGlide && Date.now() < glidesUntil) return;
    if (glides) glidesUntil = Date.now() + 360;
    else led.style.transition = 'none';
    led.style.opacity = button ? 1 : 0;
    if (button) {
      led.style.width = button.offsetWidth + 'px';
      led.style.height = button.offsetHeight + 'px';
      led.style.transform = `translate(${button.offsetLeft}px, ${button.offsetTop}px)`;
    }
    if (!glides) {
      led.getBoundingClientRect(); // applies the styles before transitions are back
      led.style.transition = '';
    }
    shown = !!button?.offsetWidth;
  };
  new ResizeObserver(() => place()).observe(box);
  return { led, place };
}

// Choose one of a few options: [{ value, icon or text, label, tip }]
export function segment(options, onchange, { right = true, label = '' } = {}) {
  let chosen;
  let settlesAt = 0;
  const find = () => buttons.find(button => button.dataset.value === String(chosen));
  const show = value => {
    if (value === chosen) return;
    chosen = value;
    const button = find();
    for (const other of buttons) other.setAttribute('aria-checked', String(other === button));
    mark.place(true);
  };
  const buttons = options.map(option =>
    h(
      'button',
      {
        type: 'button',
        role: 'radio',
        'aria-label': option.label,
        'data-tip': option.icon ? option.label : null,
        'data-value': option.value,
        disabled: !right,
        onclick: () => {
          settlesAt = Date.now() + 2500;
          show(option.value);
          onchange(option.value);
        },
      },
      option.icon ? icon(option.icon) : h('span', {}, option.text),
    ),
  );
  const box = h('div.segment', { role: 'radiogroup', 'aria-label': label });
  const mark = marker(box, find);
  box.append(mark.led, ...buttons);
  box.set = value => {
    if (Date.now() > settlesAt) show(value);
  };
  return box;
}

export const textOptions = pairs => pairs.map(([value, text]) => ({ value, text, label: text }));

// ---------------------------------------------------------------- Tabs of a page or a sheet

// Where the website is right now. The open tab is part of the address.
export const route = { page: '', tab: '' };
const lastTabs = new Map();

// Items are { id, icon, label, el, onshow }. Without the name of a page, the address stays as it is.
export function tabs(page, items) {
  items = items.filter(Boolean);
  const bar = h('div.tabs', { role: 'tablist' });
  const mark = marker(bar, () => buttons[open]);
  let open = -1;

  const show = (index, animated = true) => {
    if (index === open) return;
    const direction = Math.sign(index - open);
    const next = items[index];
    const before = animated ? buttons.map(button => button.getBoundingClientRect().left) : [];
    if (open >= 0) items[open].el.hidden = true;
    next.el.hidden = false;
    open = index;
    buttons.forEach((button, i) => {
      button.setAttribute('aria-selected', String(i === index));
      button.tabIndex = i === index ? 0 : -1;
    });
    mark.place(animated);
    if (page) remember(page, next.id, index === 0);
    next.onshow?.();
    if (!animated) return;
    // On phones only the open tab shows its name, so the others move
    before.forEach((left, i) => {
      const dx = left - buttons[i].getBoundingClientRect().left;
      if (Math.abs(dx) > 1) glide(buttons[i], dx, 0);
    });
    const from = { opacity: 0, transform: `translateX(${direction * 16}px)` };
    move(next.el, [from, { opacity: 1, transform: 'none' }], 300, SOFT);
  };

  const buttons = items.map(({ id, icon: symbol, label }, i) =>
    h(
      'button',
      { type: 'button', role: 'tab', 'data-tab': id, 'aria-label': label, onclick: () => show(i) },
      icon(symbol),
      h('span', {}, label),
    ),
  );
  bar.append(mark.led, ...buttons);
  bar.onkeydown = event => {
    const step = { ArrowRight: 1, ArrowLeft: -1 }[event.key];
    if (!step) return;
    event.stopPropagation();
    show((open + step + items.length) % items.length);
    buttons[open].focus();
  };
  for (const item of items) {
    item.el.hidden = true;
    item.el.dataset.tab = item.id;
  }
  bar.show = id =>
    show(
      Math.max(
        0,
        items.findIndex(item => item.id === id),
      ),
    );

  const wanted = page && ((route.page === page && route.tab) || lastTabs.get(page));
  show(
    Math.max(
      0,
      items.findIndex(item => item.id === wanted),
    ),
    false,
  );
  return bar;
}

function remember(page, tab, isFirst) {
  lastTabs.set(page, tab);
  route.tab = tab;
  const isOpen = location.pathname.split('/')[1] === page;
  if (isOpen) history.replaceState({}, '', `/${page}${isFirst ? '' : '/' + tab}`);
}
