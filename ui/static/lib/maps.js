// The maps a server can run: those of the game and those among the mods.
import { ofServer } from './api.js';
import { readable } from './format.js';
import { t } from './i18n.js';
import { live, me } from './state.js';

// Maps that come with the game
const GAME_MAPS = {
  gridmap_v2: 'Grid Map',
  west_coast_usa: 'West Coast',
  east_coast_usa: 'East Coast',
  italy: t('Italy'),
  utah: 'Utah',
  johnson_valley: 'Johnson Valley',
  hirochi_raceway: 'Hirochi Raceway',
  automation_test_track: t('Test Track'),
  industrial: t('Industrial'),
  jungle_rock_island: 'Jungle Rock',
  small_island: 'Small Island',
  driver_training: t('Driver Training'),
  derby: 'Derby',
};

export const mapId = file => file?.split('/')[2] || '';

export function allMaps() {
  const chosen = mapId(live.game?.server.map);
  const maps = new Map();
  for (const mod of live.mods || []) {
    for (const path of mod.ids.filter(id => id.startsWith('levels/'))) {
      const id = path.slice('levels/'.length);
      const picture = mod.thumb && `/api/${ofServer('thumbs/' + mod.thumb)}`;
      maps.set(id, { id, name: mod.title || readable(id), picture, isMod: true });
    }
  }
  for (const [id, name] of Object.entries(GAME_MAPS)) {
    // Files in ui/static/maps, named after the map: italy.webp
    const picture = me.maps?.includes(id) && new URL(`../maps/${id}.webp`, import.meta.url).pathname;
    if (!maps.has(id)) maps.set(id, { id, name, picture, isMod: false });
  }
  if (chosen && !maps.has(chosen)) maps.set(chosen, { id: chosen, name: readable(chosen), isMod: false });
  return [...maps.values()].map(map => ({ ...map, chosen: map.id === chosen }));
}

export const nameOfMap = file => {
  const id = mapId(file);
  return id && (allMaps().find(map => map.id === id)?.name || readable(id));
};
