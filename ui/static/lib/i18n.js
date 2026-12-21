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
export const language = [window.theme.now.language, ...ofBrowser].find(code => code in LANGUAGES) || 'en';
export const locale = LANGUAGES[language].locale;
document.documentElement.lang = language;

// Other languages may need more than two forms for numbers, so these are separate from the words.
const {
  words,
  patterns,
  plurals = {},
} = language === 'en' ? { words: {}, patterns: {} } : await load(language);

async function load(code) {
  try {
    return await (await fetch(new URL(`../lang/${code}.json`, import.meta.url))).json();
  } catch {
    return { words: {}, patterns: {} }; // English is better than nothing
  }
}

const fill = (text, values) => text.replace(/\{(\w+)\}/g, (all, name) => values[name] ?? all);
const formOf = new Intl.PluralRules(locale);

export function t(text, values = {}) {
  const translated = plurals[text]?.[formOf.select(values.n)] ?? words[text];
  return fill(translated ?? text.split('|')[0], values);
}

export const plural = (n, one, many) => t(n === 1 && !plurals[many] ? one : many, { n });

const escape = text => text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
const matchers = Object.entries(patterns).map(([from, to]) => {
  const expression = escape(from).replace(/\\\{(\w+)\\\}/g, '(?<$1>.+)');
  return { expression: new RegExp(`^${expression}$`), to };
});

// Translates a message from the server. Messages may be joined by " · " or ": ".
export function translate(message) {
  if (!message || language === 'en') return message || '';
  if (words[message]) return words[message];
  for (const { expression, to } of matchers) {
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

const hasComma = (1.5).toLocaleString(locale).includes(',');
export const decimal = number => (hasComma ? String(number).replace('.', ',') : String(number));
