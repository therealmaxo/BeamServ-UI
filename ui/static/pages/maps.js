import { command } from '../lib/api.js';
import { h, icon, text } from '../lib/dom.js';
import { t } from '../lib/i18n.js';
import { searchField } from '../lib/inputs.js';
import { allMaps } from '../lib/maps.js';
import { anim, wait } from '../lib/motion.js';
import { pager } from '../lib/pager.js';
import { empty } from '../lib/parts.js';
import { live } from '../lib/state.js';
import { segment } from '../lib/tabs.js';

const FILTERS = {
  all: () => true,
  game: map => !map.isMod,
  mods: map => map.isMod,
};

const REST = 2500; // ms until another map can be chosen
const LONGEST_WAIT = 6000; // ms until the game tells that it has the new one

const chooseMap = map =>
  command(
    'setcfg',
    ['Map', `/levels/${map.id}/info.json`],
    t('{x} for everybody who joins from now on', { x: map.name }),
  );

export default {
  id: 'map',
  title: t('Map'),
  icon: 'map',
  right: 'settings',
  mount(root) {
    let filter = 'all';
    let wanted = '';
    let resting = false; // a map was just chosen
    const filters = segment(
      [
        { value: 'all', icon: 'layout-dashboard', label: t('All') },
        { value: 'game', icon: 'car-front', label: t('From the game') },
        { value: 'mods', icon: 'package', label: t('From mods') },
      ],
      value => {
        filter = value;
        draw(true);
      },
      { label: t('Kind') },
    );
    filters.set(filter);
    const search = searchField(t('Search maps'), name => {
      wanted = name;
      draw(true);
    });

    // What runs right now
    const picture = h('div.nowpic', {}, icon('mountain'));
    const name = h('b.big');
    const origin = h('small');
    const now = h(
      'section.nowmap',
      {},
      picture,
      h('div.nowtext', {}, h('small', {}, t('Running now')), name, origin),
    );

    const tiles = h('div.maps', { 'data-own-motion': true });

    // The tiles stay while the maps change, so a click has to look at how things are now.
    const find = id => allMaps().find(map => map.id === id);
    async function choose(id, tile) {
      const map = find(id);
      if (resting || !map || map.chosen) return;
      resting = true;
      tiles.classList.add('resting');
      tile.classList.add('next');
      anim(tile.querySelector('.fill'), [{ transform: 'scaleX(0)' }, { transform: 'none' }], REST, 'linear');
      const began = performance.now();
      if (await chooseMap(map)) {
        await wait(REST - (performance.now() - began));
        while (!find(id)?.chosen && performance.now() - began < LONGEST_WAIT) await wait(150);
      }
      resting = false;
      tiles.classList.remove('resting');
      tile.classList.remove('next');
    }
    const makeTile = map =>
      h(
        'button.map',
        {
          type: 'button',
          style: map.picture ? { 'background-image': `url("${map.picture}")` } : {},
          onclick: event => choose(map.id, event.currentTarget),
        },
        !map.picture && icon('mountain'),
        h('b', {}, map.name),
        h('i.tick', {}, icon('check')),
        h('i.fill'),
      );

    const nothing = empty('map', t('Nothing found'));
    const pages = pager(tiles, { key: map => map.id, make: makeTile, patch: showTile });
    root.append(now, h('section.bar', {}, filters, search), tiles, pages.nav, nothing);

    let shown = '';
    function showNow(map) {
      now.hidden = !map;
      if (!map || shown === map.id + map.picture) return;
      const isFirst = !shown;
      shown = map.id + map.picture;
      picture.style.backgroundImage = map.picture ? `url("${map.picture}")` : '';
      picture.classList.toggle('none', !map.picture);
      text(name, map.name);
      text(origin, map.isMod ? t('From mods') : t('From the game'));
      if (!isFirst) anim(now, [{ opacity: 0.3 }, { opacity: 1 }], 400, 'ease');
    }

    let turnedToChosen = false;
    function draw(reset = false) {
      const all = allMaps();
      showNow(all.find(map => map.chosen));
      const maps = all.filter(map => FILTERS[filter](map) && map.name.toLowerCase().includes(wanted));
      nothing.hidden = maps.length > 0;
      pages.set(maps, { reset });
      if (turnedToChosen || !live.mods || !tiles.children.length) return;
      turnedToChosen = true;
      pages.goTo(all.find(map => map.chosen)?.id);
    }

    return {
      destroy: pages.destroy,
      update() {
        root.classList.toggle('dead', !live.game);
        if (live.game) draw();
      },
    };
  },
};

const showTile = (tile, map) => tile.setAttribute('aria-pressed', String(map.chosen));
