// Texts are written in English right in the code. Every other language is a file in lang/, which the
// server uses as well for its notifications. "Waiting|group" means the text "Waiting"; the part behind
// the bar only tells translators apart what is meant.

export const LANGUAGES = {
  en: { name: 'English', locale: 'en-GB' },
  de: { name: 'Deutsch', locale: 'de-DE' },
  es: { name: 'Español', locale: 'es-ES' },
  fr: { name: 'Français', locale: 'fr-FR' },
  it: { name: 'Italiano', locale: 'it-IT' },
  pl: { name: 'Polski', locale: 'pl-PL' },
  pt: { name: 'Português', locale: 'pt-BR' },
  ru: { name: 'Русский', locale: 'ru-RU' },
};

const ofBrowser = navigator.languages.map(code => code.slice(0, 2).toLowerCase());

export let language;
export let locale;
let words;
let patterns; // [{ expression, to }]
let plurals; // other languages may need more than two forms for numbers, so these are separate from the words
let formOf;
let hasComma;

// Everything that is drawn from now on is in this language.
export async function useLanguage(code) {
  const texts = code === 'en' ? {} : await load(code);
  language = code;
  locale = LANGUAGES[code].locale;
  ({ words = {}, plurals = {} } = texts);
  patterns = Object.entries(texts.patterns || {}).map(([from, to]) => {
    const expression = escape(from).replace(/\\\{(\w+)\\\}/g, '(?<$1>.+)');
    return { expression: new RegExp(`^${expression}$`), to };
  });
  formOf = new Intl.PluralRules(locale);
  hasComma = (1.5).toLocaleString(locale).includes(',');
  document.documentElement.lang = code;
}

const escape = text => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');

async function load(code) {
  try {
    return await (await fetch(new URL(`../lang/${code}.json`, import.meta.url))).json();
  } catch {
    return {}; // English is better than nothing
  }
}

const fill = (text, values) => text.replace(/\{(\w+)\}/g, (all, name) => values[name] ?? all);

export function t(text, values = {}) {
  const translated = plurals[text]?.[formOf.select(values.n)] ?? words[text];
  return fill(translated ?? text.split('|')[0], values);
}

export const plural = (n, one, many) => t(n === 1 && !plurals[many] ? one : many, { n });

// Translates a message from the server. Messages may be joined by " · " or ": ".
export function translate(message) {
  if (!message || language === 'en') return message || '';
  if (words[message]) return words[message];
  for (const { expression, to } of patterns) {
    const found = message.match(expression);
    if (found) return fill(to, found.groups);
  }
  for (const separator of [' · ', ': ']) {
    const at = message.indexOf(separator);
    if (at >= 0) {
      return translate(message.slice(0, at)) + separator + translate(message.slice(at + separator.length));
    }
  }
  return message;
}

export const decimal = number => (hasComma ? String(number).replace('.', ',') : String(number));

await useLanguage([window.theme.now.language, ...ofBrowser].find(code => code in LANGUAGES) || 'en');
