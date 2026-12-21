// Small things that several pages use.
import { h, icon, svg } from './dom.js';
import { t } from './i18n.js';

export const empty = (symbol, line) => h('div.empty', {}, icon(symbol), h('span', {}, line));

// A circle that fills up. set() takes a value from 0 to 1.
export function ring(cls = '') {
  const circle = '<circle cx="20" cy="20" r="17" pathLength="100"/>';
  const el = svg(
    '0 0 40 40',
    ('ring ' + cls).trim(),
    circle + circle.replace('<circle', '<circle class="v"'),
  );
  el.set = part => el.style.setProperty('--v', Math.round(part * 1000) / 10);
  return el;
}

const RANKS = {
  owner: ['crown', 'Owner'],
  admin: ['star', 'Admin'],
  mod: ['wrench', 'Mod'],
  default: ['user', t('Player')],
  guest: ['user-x', t('Guest')],
  inactive: ['hourglass', t('Waiting|group')],
};
export const groupIcon = group => RANKS[group]?.[0] || 'tag';
export const groupName = group => RANKS[group]?.[1] || group;

// The rights of an account, see internal/auth
export const RIGHTS = {
  players: ['users', t('Players')],
  sky: ['cloud-sun', t('Sky')],
  rules: ['shield', t('Rules')],
  settings: ['server', t('Server settings')],
  upload: ['upload', t('Upload mods')],
  delete: ['trash-2', t('Delete mods')],
  download: ['download', t('Download mods')],
  start: ['power', t('Start')],
  stop: ['square', t('Stop')],
  restart: ['rotate-cw', t('Restart')],
  accounts: ['key-round', t('Accounts')],
};
