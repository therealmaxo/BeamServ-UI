// Shows as much of a long list as fits on the screen, so that nobody has to scroll.
// Pages turn with arrows, keys, the mouse wheel or by swiping.
import { iconButton } from './buttons.js';
import { h, isPhone, scroller, text } from './dom.js';
import { t } from './i18n.js';
import { renderList } from './list.js';
import { calm, glide, instant, SOFT } from './motion.js';
import { pageMark } from './pagemark.js';
import { isSheetOpen } from './sheet.js';

const MAX_DOTS = 12;
const NAV_HEIGHT = 48;
const DOT = 22; // from one dot to the next
const MARK = 14; // width of the coloured mark on them
const LINE = 150; // that replaces the dots if there are too many
const PAGE_GAP = 28; // between two pages while they slide

const isShown = el => el.getClientRects().length > 0;
const present = box => [...box.children].filter(el => !el._leaving && !el.classList.contains('nextpage'));

function distanceFromTop(el) {
  let y = 0;
  for (; el; el = el.offsetParent) y += el.offsetTop;
  return y;
}

// spare is how much room to leave below the list, minRows how many rows there are at least.
export function pager(box, { key, make, patch, minRows = 2, spare = 0 }) {
  let items = [];
  let page = 0;
  let perPage = 0;
  let columns = 0;
  let width = 0;
  let rowHeight = 0;
  let fullHeight = 0;
  let places = new Map(); // where the elements are, to let them glide when the width changes

  const led = h('i.led');
  const mark = pageMark(led);
  const dots = h('div.dots', {}, led);
  const counter = h('span.num');
  const previous = iconButton('chevron-left', t('Back'), () => turn(-1), 'small');
  const next = iconButton('chevron-right', t('Next'), () => turn(1), 'small');
  const nav = h('div.pages', { hidden: true }, previous, dots, counter, next);
  box.classList.add('paged');

  const pageCount = () => Math.max(1, Math.ceil(items.length / (perPage || 1)));

  function measureRow() {
    const existing = present(box)[0];
    if (existing) return existing.offsetHeight;
    const probe = make(items[0]);
    patch?.(probe, items[0]);
    box.append(probe);
    const height = probe.offsetHeight;
    probe.remove();
    return height;
  }

  function fit() {
    if (!items.length || !isShown(box)) return false;
    if (width !== box.clientWidth || !rowHeight) {
      rowHeight = measureRow();
      width = box.clientWidth;
    }
    const style = getComputedStyle(box);
    const gap = parseFloat(style.rowGap) || 0;
    columns = style.display === 'grid' ? style.gridTemplateColumns.split(' ').length : 1;
    const below = parseFloat(getComputedStyle(document.querySelector('main')).paddingBottom) + spare;
    const room = innerHeight - distanceFromTop(box) - below;
    const rowsIn = height => Math.max(minRows, Math.floor((height + gap + 1) / (rowHeight + gap)));
    let rows = rowsIn(room);
    if (rows * columns < items.length) rows = rowsIn(room - NAV_HEIGHT);
    fullHeight = rows * rowHeight + (rows - 1) * gap;
    const before = perPage;
    perPage = rows * columns;
    if (before && before !== perPage) page = Math.floor((page * before) / perPage);
    return true;
  }

  function draw(direction = 0) {
    if (slide) {
      slide.outdated = true; // catches up when the pages stand still
      return;
    }
    if (!items.length) {
      renderList(box, [], key, make, patch);
      box.style.minHeight = '';
      nav.hidden = true;
      return;
    }
    if (!fit()) return;
    const count = pageCount();
    page = Math.min(page, count - 1);
    renderList(box, items.slice(page * perPage, (page + 1) * perPage), key, make, patch, direction);
    box.style.minHeight = count > 1 ? fullHeight + 'px' : '';
    drawNav(count);
    places = new Map(present(box).map(el => [el, [el.offsetLeft, el.offsetTop]]));
  }

  function drawNav(count) {
    const wasHidden = nav.hidden;
    nav.hidden = count < 2;
    previous.disabled = page === 0;
    next.disabled = page === count - 1 && !self.loadMore;
    const isLong = count > MAX_DOTS;
    dots.classList.toggle('line', isLong);
    counter.hidden = !isLong;
    text(counter, `${page + 1} / ${count}`);
    const buttons = [...dots.querySelectorAll('button')];
    const wanted = isLong ? 0 : count;
    while (buttons.length > wanted) buttons.pop().remove();
    while (buttons.length < wanted) {
      const i = buttons.length;
      const dot = h('button', {
        type: 'button',
        'aria-label': t('Page {n}', { n: i + 1 }),
        onclick: () => turn(i - page),
      });
      buttons.push(dot);
      dots.append(dot);
    }
    buttons.forEach((dot, i) => dot.setAttribute('aria-current', String(i === page)));
    mark.go(...placeOf(page, count), !wasHidden && dots.dataset.count === String(count));
    dots.dataset.count = count;
  }

  // Where the coloured mark is for a page, and how wide
  function placeOf(at, count = pageCount()) {
    if (count <= MAX_DOTS) return [at * DOT + (DOT - MARK) / 2, MARK];
    const width = Math.max(LINE / count, 10);
    return [(at * (LINE - width)) / (count - 1), width];
  }

  async function turn(by) {
    if (by > 0 && page === pageCount() - 1) await self.loadMore?.();
    slide?.finish();
    const target = Math.min(pageCount() - 1, Math.max(0, page + by));
    if (target === page) return;
    if (isPhone() && !calm && isShown(box) && beginSlide(target)) {
      slide.settle(true);
      return;
    }
    page = target;
    draw(Math.sign(by));
  }

  // ---------------------------------------------------------------- Pages that follow the finger

  let slide = null; // while two pages are side by side

  // Puts another page next to the current one.
  function beginSlide(target) {
    if (target < 0 || target >= pageCount() || !perPage) return false;
    const from = page;
    const side = Math.sign(target - from);
    const other = h('div.nextpage', { 'aria-hidden': 'true' });
    other.classList.add(...[...box.classList].filter(name => name !== 'paged'));
    other.style.gridTemplateColumns = box.style.gridTemplateColumns;
    for (const item of items.slice(target * perPage, (target + 1) * perPage)) {
      const el = make(item);
      el._key = key(item);
      patch?.(el, item);
      other.append(el);
    }
    const distance = box.clientWidth + PAGE_GAP;
    other.style.left = side * distance + 'px';
    box.append(other);
    box.classList.add('sliding');
    let offset = 0;
    let settling = null;

    const end = turned => {
      settling?.cancel();
      box.style.translate = '';
      box.classList.remove('sliding');
      if (turned) {
        for (const el of [...box.children]) if (el !== other) el.remove();
        box.append(...other.children);
        page = target;
      }
      other.remove();
      const { outdated } = slide;
      slide = null;
      if (turned || outdated) draw();
      else drawNav(pageCount());
    };

    slide = {
      side,
      outdated: false,
      follow(dx) {
        offset = side > 0 ? Math.min(0, Math.max(-distance, dx)) : Math.max(0, Math.min(distance, dx));
        box.style.translate = offset + 'px';
        const [start, width] = placeOf(from);
        mark.between(start, placeOf(target)[0], width, Math.abs(offset) / distance);
      },
      // Goes on to the other page or back, as fast as the finger was.
      settle(turned, speed = 0) {
        const goal = turned ? -side * distance : 0;
        const rest = Math.abs(goal - offset);
        const ms = Math.min(420, Math.max(180, speed > 0.3 ? (rest / speed) * 2.2 : 420));
        mark.go(...placeOf(turned ? target : from), true);
        settling = box.animate([{ translate: offset + 'px' }, { translate: goal + 'px' }], {
          duration: instant ? 1 : ms,
          easing: SOFT,
          fill: 'forwards',
        });
        settling.onfinish = () => end(turned);
        slide.finish = () => end(turned);
      },
      finish: () => end(false),
    };
    return true;
  }

  // Cards that change their row because of a new width glide there.
  function refit() {
    const oldColumns = columns;
    const oldPlaces = places;
    draw();
    if (!oldColumns || oldColumns === columns || !isShown(box)) return;
    for (const [el, [x, y]] of oldPlaces) {
      if (!el.isConnected || el._leaving) continue;
      const dx = x - el.offsetLeft;
      const dy = y - el.offsetTop;
      if (dx || dy) glide(el, dx, dy);
    }
  }

  const onWidth = new ResizeObserver(() => {
    if (box.clientWidth !== width || !isShown(box)) refit();
  });
  const onResize = () => {
    rowHeight = 0;
    draw();
  };
  const onKey = event => {
    const typing = event.target.closest?.('input, select, [role=tablist], [role=slider]');
    if (nav.hidden || !isShown(nav) || isSheetOpen() || typing) return;
    const by = { ArrowRight: 1, PageDown: 1, ArrowLeft: -1, PageUp: -1 }[event.key];
    if (!by) return;
    event.preventDefault();
    turn(by);
  };
  onWidth.observe(box);
  addEventListener('regrid', refit);
  addEventListener('resize', onResize);
  addEventListener('keydown', onKey);
  turnByWheel(box, nav, turn);
  turnBySwipe(box, {
    begin(side) {
      if (nav.hidden || (slide && !slide.finish)) return null;
      slide?.finish();
      return beginSlide(page + side) ? slide : null;
    },
    active: () => !nav.hidden,
  });

  const self = {
    nav,
    loadMore: null, // gets called behind the last page
    set(list, { reset = false } = {}) {
      items = list;
      if (reset) {
        slide?.finish();
        page = 0;
      }
      draw();
    },
    goTo(wanted) {
      const index = items.findIndex(item => key(item) === wanted);
      if (index < 0) return;
      slide?.finish();
      fit();
      page = Math.floor(index / (perPage || 1));
      draw();
    },
    destroy() {
      onWidth.disconnect();
      removeEventListener('regrid', refit);
      removeEventListener('resize', onResize);
      removeEventListener('keydown', onKey);
    },
  };
  return self;
}

// One turn of the wheel is one page, no matter how long a touchpad keeps sending events.
function turnByWheel(box, nav, turn) {
  let lastEvent = 0;
  let lastTurn = 0;
  box.addEventListener(
    'wheel',
    event => {
      const sideways = Math.abs(event.deltaX) > Math.abs(event.deltaY);
      const by = sideways ? event.deltaX : event.deltaY;
      const page = scroller();
      const pageScrolls = page.scrollHeight > page.clientHeight + 4;
      if (nav.hidden || event.ctrlKey || (!sideways && pageScrolls)) return;
      event.preventDefault();
      const time = Date.now();
      const isNew = time - lastEvent > 140;
      const isNotch = Math.abs(by) >= 80 && time - lastTurn > 420;
      lastEvent = time;
      if (Math.abs(by) < 4 || !(isNew || isNotch) || time - lastTurn < 220) return;
      lastTurn = time;
      turn(Math.sign(by));
    },
    { passive: false },
  );
}

// begin(side) puts the next (1) or previous (-1) page beside the current one and returns how to move them,
// or null at the end of the list. There, the list only gives way a little.
function turnBySwipe(box, { active, begin }) {
  let start = null;
  let pages = null;
  let dx = 0;
  let speed = 0;
  let last = null;
  const passive = { passive: true };

  box.addEventListener(
    'touchstart',
    ({ touches }) => {
      start = active() && touches.length === 1 ? { x: touches[0].clientX, y: touches[0].clientY } : null;
      pages = null;
      dx = speed = 0;
    },
    passive,
  );
  box.addEventListener(
    'touchmove',
    event => {
      if (!start) return;
      const x = event.touches[0].clientX - start.x;
      const y = event.touches[0].clientY - start.y;
      if (!last && Math.abs(x) <= 8 && Math.abs(y) <= 8) return;
      if (!last) {
        if (Math.abs(x) < Math.abs(y) * 1.2) {
          start = null; // scrolls the page
          return;
        }
        start.x += Math.sign(x) * 8; // the list does not jump when it starts to move
        last = { x: 0, at: event.timeStamp };
      }
      dx = event.touches[0].clientX - start.x;
      const passed = event.timeStamp - last.at;
      if (passed > 0) speed = speed * 0.4 + ((dx - last.x) / passed) * 0.6;
      last = { x: dx, at: event.timeStamp };
      const side = -Math.sign(dx);
      if (pages && side && pages.side !== side) {
        pages.finish();
        pages = null;
      }
      if (!pages && side) pages = begin(side);
      if (pages) pages.follow(dx);
      else box.style.translate = Math.sign(dx) * Math.min(46, Math.abs(dx) * 0.18) + 'px';
    },
    passive,
  );
  const release = event => {
    const moved = last;
    last = null;
    if (!start || !moved) return;
    start = null;
    if (event.timeStamp - moved.at > 90) speed = 0; // the finger rested before it was lifted
    if (pages) {
      const along = -pages.side * speed;
      const far = Math.abs(dx) > box.clientWidth * 0.32;
      pages.settle(event.type === 'touchend' && (along > 0.25 || (far && along > -0.25)), Math.abs(speed));
      pages = null;
      return;
    }
    const reached = box.style.translate;
    box.style.translate = '';
    if (!calm && reached)
      box.animate([{ translate: reached }, { translate: '0px' }], { duration: 320, easing: SOFT });
  };
  box.addEventListener('touchend', release);
  box.addEventListener('touchcancel', release);
}
