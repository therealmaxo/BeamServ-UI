// The frame of the window, drawn within the page: window.go runs this in every page before anything else.
// tell(text) sends a text to the program. sides are the edges at which the page has to resize the window,
// as the system does not do it there. bordered draws a thin line around the window.
// eslint-disable-next-line no-unused-vars
function frame({ tell, sides, bordered }) {
  if (window !== window.top) return;
  // zoom(factor) makes all pages larger or smaller, zoomed is the factor now. See ui/static/lib/app.js
  window.beamservApp = {
    framed: true,
    start: () => tell('start'),
    zoom: how => tell('zoom-' + how),
    zoomed: 1,
  };

  // Other websites open in the browser
  addEventListener(
    'click',
    event => {
      const link = event.target.closest?.('a[target="_blank"]');
      if (!link) return;
      event.preventDefault();
      tell(link.href);
    },
    true,
  );

  // The menu of the browser only helps where there is text
  addEventListener('contextmenu', event => {
    const [target] = event.composedPath();
    if (!target.closest?.('input, textarea') && !String(getSelection())) event.preventDefault();
  });

  // ---------------------------------------------------------------- Size of the pages, as in a browser

  addEventListener(
    'keydown',
    event => {
      const how = { '+': 'in', '=': 'in', '-': 'out', 0: 'reset' }[event.key];
      if (!how || !(event.ctrlKey || event.metaKey) || event.altKey) return;
      event.preventDefault();
      tell('zoom-' + how);
    },
    true,
  );
  let wheeled = 0;
  addEventListener(
    'wheel',
    event => {
      if (!event.ctrlKey) return;
      event.preventDefault();
      if (event.timeStamp - wheeled < 150) return; // one step for each turn of the wheel
      wheeled = event.timeStamp;
      tell(event.deltaY < 0 ? 'zoom-in' : 'zoom-out');
    },
    { capture: true, passive: false },
  );

  // ---------------------------------------------------------------- The top of the page moves the window

  const BAR = 64;
  const CONTROLS = 'a, button, input, textarea, select, label, [role], [tabindex]';
  let pressed = null;
  const inBar = event => event.button === 0 && event.clientY < BAR && !event.target.closest?.(CONTROLS);

  addEventListener('mousedown', event => (pressed = inBar(event) ? event : null), true);
  addEventListener('mouseup', () => (pressed = null), true);
  addEventListener('dblclick', event => inBar(event) && tell('maximize'), true);
  addEventListener(
    'mousemove',
    event => {
      if (!pressed) return;
      const far = Math.hypot(event.screenX - pressed.screenX, event.screenY - pressed.screenY) > 3;
      if (event.buttons !== 1) pressed = null;
      else if (far) {
        pressed = null;
        getSelection().removeAllRanges();
        tell('drag');
      }
    },
    true,
  );

  // ---------------------------------------------------------------- Buttons and edges

  // In a shadow root, so that neither the page nor the frame changes how the other one looks
  const STYLE = `
    :host { all: initial; }
    :host, div { position: fixed; z-index: 2147483647; }
    .buttons { top: 0; right: 6px; display: flex; color: var(--ink, #f4f1ee); transition: opacity .2s; }
    .idle .buttons { opacity: .45; }
    button { all: unset; box-sizing: border-box; width: 42px; height: 58px; padding: 12px 2px 8px; }
    button:last-child { width: 50px; margin-right: -6px; padding-right: 8px; }
    svg { display: block; box-sizing: border-box; width: 38px; height: 38px; padding: 11px; border-radius: calc(13px * var(--rounding, 1));
      fill: none; stroke: currentColor; stroke-width: 2.4; stroke-linecap: round; stroke-linejoin: round; transition: background .15s, color .15s; }
    button:hover svg { background: #ffffff14; }
    button:last-child:hover svg { background: var(--accent, #ff1f2d); color: var(--on-accent, #fff); }
    button:active svg { opacity: .7; }
    button:focus-visible svg { outline: 2px solid var(--accent, #ff1f2d); }
    .update { width: auto; padding: 16px 8px 12px; font: 600 13px/30px Saira, system-ui, sans-serif; }
    .update[hidden] { display: none; }
    .update span { display: flex; align-items: center; gap: 6px; padding: 0 12px 0 8px; border-radius: calc(15px * var(--rounding, 1));
      background: var(--accent, #ff1f2d); color: var(--on-accent, #fff); }
    .update svg { width: 18px; height: 18px; padding: 0; background: none !important; }
    .update.busy { opacity: .6; pointer-events: none; }
    .update.busy svg { animation: turn 1s linear infinite; }
    @keyframes turn { to { transform: rotate(1turn); } }
    .border { inset: 0; border: 1px solid var(--line, #222228); pointer-events: none; }
    .n, .s { left: 0; right: 0; height: 5px; cursor: ns-resize; }
    .w, .e { top: 0; bottom: 0; width: 5px; cursor: ew-resize; }
    .nw, .se { width: 12px; height: 12px; cursor: nwse-resize; }
    .ne, .sw { width: 12px; height: 12px; cursor: nesw-resize; }
    .n, .ne, .nw { top: 0; }
    .s, .se, .sw { bottom: 0; }
    .w, .nw, .sw { left: 0; }
    .e, .ne, .se { right: 0; }
    .full .edge, .full .border { display: none; }
    .zoom { top: 58px; right: 14px; padding: 4px 10px; border-radius: calc(10px * var(--rounding, 1)); background: var(--panel, #141417);
      color: var(--ink, #f4f1ee); font: 600 13px/20px Saira, system-ui, sans-serif; box-shadow: 0 6px 20px #0008;
      opacity: 0; transform: translateY(-4px); transition: opacity .2s, transform .2s; pointer-events: none; }
    .zoom.on { opacity: 1; transform: none; }`;
  const SVG = 'http://www.w3.org/2000/svg';
  const LINE = 'M4 12h16';
  const SQUARE = 'M7 4h10a3 3 0 0 1 3 3v10a3 3 0 0 1-3 3H7a3 3 0 0 1-3-3V7a3 3 0 0 1 3-3Z';
  const TWO_SQUARES =
    'M6 8h7a3 3 0 0 1 3 3v7a3 3 0 0 1-3 3H6a3 3 0 0 1-3-3v-7a3 3 0 0 1 3-3ZM9 3h9a3 3 0 0 1 3 3v9';
  const CROSS = 'M5 5l14 14M19 5L5 19';
  const ARROWS = 'M20 12a8 8 0 0 1-14 5.3L4 15M4 12a8 8 0 0 1 14-5.3L20 9M4 20v-5h5M20 4v5h-5';

  const all = document.createElement('div');
  const make = (tag, cls) => {
    const el = document.createElement(tag);
    el.className = cls;
    return el;
  };
  const button = (message, drawing) => {
    const el = make('button', message);
    el.type = 'button';
    el.tabIndex = -1; // the keyboard has its own ways, such as Alt+F4
    el.onclick = () => tell(message);
    el.draw = d => {
      const svg = document.createElementNS(SVG, 'svg');
      const path = document.createElementNS(SVG, 'path');
      svg.setAttribute('viewBox', '0 0 24 24');
      path.setAttribute('d', d);
      svg.append(path);
      el.replaceChildren(svg);
    };
    el.draw(drawing);
    return el;
  };
  const update = button('update', ARROWS);
  const number = make('span', '');
  number.append(update.firstChild, '');
  update.append(number);
  update.hidden = true;
  const buttons = [button('minimize', LINE), button('maximize', SQUARE), button('close', CROSS)];
  const box = make('div', 'buttons');
  box.append(update, ...buttons);
  const zoom = make('div', 'zoom');
  let zoomTimer = 0;
  if (bordered) all.append(make('div', 'border'));
  all.append(box, zoom);
  for (const side of sides) {
    const edge = make('div', `edge ${side}`);
    edge.onmousedown = event => {
      if (event.button !== 0) return;
      event.preventDefault();
      tell('size-' + side);
    };
    all.append(edge);
  }

  const idle = () => all.classList.toggle('idle', !document.hasFocus());
  addEventListener('focus', idle);
  addEventListener('blur', idle);

  // The program calls this when the window changes, and once for each page that asks with tell('frame')
  window.beamservFrame = state => {
    const { words, maximized } = state;
    all.classList.toggle('full', maximized);
    buttons[1].draw(maximized ? TWO_SQUARES : SQUARE);
    const names = [words.minimize, maximized ? words.restore : words.maximize, words.close];
    names.forEach((name, i) => buttons[i].setAttribute('aria-label', name));
    update.hidden = !state.update;
    update.title = words.update;
    update.classList.toggle('busy', state.updating);
    number.lastChild.data = state.update;
    const first = !all.dataset.zoomed; // a new page shows no number
    if (first || state.zoom !== window.beamservApp.zoomed) {
      all.dataset.zoomed = '1';
      window.beamservApp.zoomed = state.zoom;
      dispatchEvent(new Event('zoom'));
      if (!first) {
        zoom.textContent = Math.round(state.zoom * 100) + ' %';
        zoom.classList.add('on');
        clearTimeout(zoomTimer);
        zoomTimer = setTimeout(() => zoom.classList.remove('on'), 1200);
      }
    }
    document.documentElement.style.setProperty('--frame', box.offsetWidth + 'px'); // see ui/static/css/app.css
  };

  function show() {
    const host = document.createElement('beamserv-frame');
    const root = host.attachShadow({ mode: 'closed' });
    const style = new CSSStyleSheet(); // the rules of a website for styles do not apply to it
    style.replaceSync(STYLE);
    root.adoptedStyleSheets = [style];
    root.append(all);
    document.documentElement.append(host);
    tell('frame');
  }
  if (document.documentElement) show();
  else
    new MutationObserver((_, observer) => {
      if (!document.documentElement) return;
      observer.disconnect();
      show();
    }).observe(document, { childList: true });
}
