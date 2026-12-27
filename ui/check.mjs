// Finds texts without a translation and symbols that do not exist: node ui/check.mjs
import { readFileSync, readdirSync } from 'node:fs';
import icons from './static/lib/icons.js';

const root = new URL('../', import.meta.url);
const read = path => readFileSync(new URL(path, root), 'utf8');

function filesIn(folder, ending) {
  return readdirSync(new URL(folder, root), { recursive: true })
    .map(name => `${folder}${name}`.replaceAll('\\', '/'))
    .filter(name => name.endsWith(ending) && !name.endsWith('_test.go'));
}

const scripts = filesIn('ui/static/', '.js').map(read);
const programs = [...filesIn('internal/', '.go'), ...filesIn('cmd/', '.go')]
  .filter(name => !/auth\/device\.go$|-app\/(window|webkit|frame)_\w+\.go$/.test(name)) // names of browsers and system functions
  .map(read);
const stringsIn = (source, expression) => [...source.matchAll(expression)].map(match => match[1]);
const withoutEscapes = text => text.replace(/\\(.)/g, '$1');

// ---------------------------------------------------------------- Texts of the website

const QUOTED = `'((?:[^'\\\\]|\\\\.)*)'`;
const texts = new Set();
for (const script of scripts) {
  for (const text of stringsIn(script, new RegExp(`\\bt\\(\\s*${QUOTED}`, 'g')))
    texts.add(withoutEscapes(text));
  for (const call of script.matchAll(new RegExp(`\\bplural\\([^']*${QUOTED},\\s*${QUOTED}`, 'g'))) {
    texts.add(withoutEscapes(call[1]));
    texts.add(withoutEscapes(call[2]));
  }
}

// ---------------------------------------------------------------- Texts of the server: every string that reads like one

const TECHNICAL = [
  /^(SELECT|INSERT|UPDATE|DELETE|CREATE|ALTER|PRAGMA|VACUUM|DAV:|GET|POST|PUT|HEAD)\b/,
  /^[A-Z0-9_]+$/,
  /^(X|MIME|[A-Z][a-z]+)(-[A-Z][a-zA-Z]*)+$/, // Content-Type
  /\.(exe|toml|lua|json)$|^BeamMP-Server|\/$|\\r\\n|^[A-Z][a-z]+:$|_64$|\.arm64$/,
  /^(Accept|Authorization|Badger|Bearer|Basic|Cookie|Date|Depth|From|Origin|Prefer|Quiet|Range|Referer|Subject|To|Upgrade|Vary) ?$/,
  /^(ETag|Server-Name|Vehicles|Brand|Resources|Client|Freeroam|Ae|Oe|Ue|Deflate64|GetProcessMemoryInfo|XMLHttpRequest)$/,
  /^CEI[A-Z]\w+$|^(Name|Description|Map|MaxPlayers|MaxCars|Private|Debug)$/,
  /^(Cobalt Essentials.*|WebBridge.*|BeamMP|BeamMP Server|BeamServ-UI|BeamServ-UI: .*|Setup|Guest|PK.*|Rar!.*|Error:|Installed|Snow_menu|ToD|Changed\.|New password.*)$/,
  /^(This is the newest version already\.|Installed\. It runs after the next start\.|DPkg::.*|BeamServ-UI is running|The service of BeamServ-UI is running|BSUI1-|PRIVATE KEY)$/, // only printed in the console
];
const messages = new Set();
for (const program of programs) {
  const code = program.replace(/^\s*\/\/.*$/gm, '').replace(/`[^`]*`/g, '');
  for (const text of stringsIn(code, /"((?:[A-Z]|%s [a-z])(?:[^"\\\n]|\\.)*)"/g)) {
    if (!TECHNICAL.some(expression => expression.test(text)))
      messages.add(withoutEscapes(text).replace(/:( %s)*:? ?(%s)?$/, ''));
  }
}
for (const text of stringsIn(read('cmd/beamserv-ui-app/window_windows.go'), /errors\.New\("([^"]*)"\)/g))
  messages.add(text);
for (const app of filesIn('android/src/', '.java').map(read)) {
  for (const text of stringsIn(app, /\b(?:show|Refused)\("([A-Z][^"]*)"/g)) messages.add(text);
}
for (const text of stringsIn(read('bridge/WebBridge.lua'), /\berror\("([A-Z][^"]*)"\)/g)) messages.add(text);
const NAMES = [
  'Discord',
  'Telegram',
  'Webhook',
  'WebDAV',
  'Nextcloud',
  'Dropbox',
  'OneDrive',
  'Google Drive',
];
for (const name of NAMES) messages.delete(name);

// ---------------------------------------------------------------- Comparison

const problems = [];

const shape = text => text.replace(/%[sd]|\{\w+\}/g, '{}');
for (const file of filesIn('ui/static/lang/', '.json')) {
  const { words, patterns, plurals = {} } = JSON.parse(read(file));
  const shapes = new Set([...Object.keys(words), ...Object.keys(patterns)].map(shape));
  for (const text of texts) if (!(text in words)) problems.push(`${file}: ${text}`);
  for (const text of messages) if (!shapes.has(shape(text))) problems.push(`${file}: ${text}`);
  for (const [text, translation] of Object.entries({ ...words, ...patterns })) {
    const names = s => (s.match(/\{\w+\}/g) || []).toSorted().join();
    if (names(text) !== names(translation)) problems.push(`${file}: other placeholders: ${text}`);
    const used = texts.has(text) || [...messages].some(message => shape(message) === shape(text));
    if (!used) problems.push(`${file}: not used: ${text}`);
  }
  const language = file.match(/(\w+)\.json$/)[1];
  const forms = new Intl.PluralRules(language).resolvedOptions().pluralCategories;
  for (const [text, translations] of Object.entries(plurals)) {
    if (!texts.has(text)) problems.push(`${file}: not used: ${text}`);
    for (const form of forms) {
      if (!translations[form]?.includes('{n}')) problems.push(`${file}: lacks the form "${form}": ${text}`);
    }
  }
  if (forms.includes('few')) {
    for (const text of texts) {
      if (/^\{n\} \w+s$/.test(text) && !plurals[text])
        problems.push(`${file}: lacks forms for numbers: ${text}`);
    }
  }
}

const symbols = [
  ...scripts.flatMap(script =>
    stringsIn(script, /\b(?:icon: |(?:icon|iconButton|wideButton|empty|button|part)\(\s*)'([\w-]+)'/g),
  ),
  ...programs.flatMap(program => stringsIn(program, /\bIcon: "([\w-]+)"/g)),
  ...programs.flatMap(program => stringsIn(program, /^\t\{\w+, "[^"]+", "([\w-]+)", (?:true|false)\}/gm)), // events
];
for (const symbol of new Set(symbols)) if (!icons[symbol]) problems.push(`no such symbol: ${symbol}`);

console.log(problems.length ? problems.join('\n') : `${texts.size + messages.size} texts, all translated`);
process.exit(problems.length ? 1 : 0);
