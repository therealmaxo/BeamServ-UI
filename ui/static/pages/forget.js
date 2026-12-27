// Deleting a player from the list and the whitelist
import { command } from '../lib/api.js';
import { t } from '../lib/i18n.js';
import { bridgeCan, knownPlayer, onlinePlayer } from '../lib/state.js';
import { toast } from '../lib/toast.js';

const NEEDS_BRIDGE = 3;

export function mayForget(name) {
  const known = knownPlayer(name);
  return !!known && !onlinePlayer(name) && !known.banned && !known.tempBan;
}

export async function forget(name) {
  if (!bridgeCan(NEEDS_BRIDGE)) {
    toast(t('Restart the game server once, then this works'), 'bad');
    return false;
  }
  return command('forget', [name], t('{name} is deleted', { name }));
}
