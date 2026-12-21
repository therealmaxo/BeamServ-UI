import icons from './icons.js';

const SVG = 'http://www.w3.org/2000/svg';

// Creates an element: h('button.wide', { onclick: save }, 'Save'). Leaves out whatever is null or false.
export function h(tag, props = {}, ...children) {
  const [name, ...classes] = tag.split('.');
  const el = document.createElement(name || 'div');
  if (classes.length) el.className = classes.join(' ');
  for (const [key, value] of Object.entries(props)) {
    if (value != null && value !== false) set(el, key, value);
  }
  add(el, ...children);
  return el;
}

function set(el, key, value) {
  if (key.startsWith('on')) el.addEventListener(key.slice(2), value);
  else if (key === 'style') for (const [name, x] of Object.entries(value)) el.style.setProperty(name, x);
  else if (key === 'class') el.classList.add(...value.split(' ').filter(Boolean));
  else if (key === 'value') el.value = value;
  else el.setAttribute(key, value === true ? '' : value);
}

export function add(el, ...children) {
  el.append(...children.flat(Infinity).filter(child => child != null && child !== false));
}

export function svg(viewBox, cls, content) {
  const el = document.createElementNS(SVG, 'svg');
  el.setAttribute('viewBox', viewBox);
  el.setAttribute('class', cls);
  el.setAttribute('aria-hidden', 'true');
  el.innerHTML = content; // only ever constants from this code
  return el;
}

export function icon(name, cls = '') {
  const el = svg('0 0 24 24', ('i ' + cls).trim(), icons[name] || icons['circle-dot']);
  el.dataset.name = name;
  return el;
}

export function text(el, value) {
  value = String(value ?? '');
  if (el.textContent !== value) el.textContent = value;
}

export const layer = () => document.getElementById('layer');

export const isPhone = () => innerWidth <= 820;

// What scrolls: in a window without a title bar only the part below the header, see css/app.css
export const scroller = () => document.querySelector('.framed main') || document.documentElement;
