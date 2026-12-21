// Explains the two kinds of levels, with the values of this very server.
import { h, icon } from '../lib/dom.js';
import { t } from '../lib/i18n.js';
import { infoButton, paragraphs } from '../lib/info.js';
import { groupIcon, groupName } from '../lib/parts.js';
import { list, live } from '../lib/state.js';

const groupTable = (key, fallback) =>
  h(
    'div.levels',
    {},
    list(live.game?.groups)
      .toSorted((a, b) => (a[key] ?? fallback) - (b[key] ?? fallback))
      .map(group => [
        h('b', {}, String(group[key] ?? fallback)),
        icon(groupIcon(group.name)),
        h('span', {}, groupName(group.name)),
      ]),
  );

// Cobalt: what players may do
export const levelInfo = () =>
  infoButton(t('Level'), () => [
    paragraphs(t('A number for how much somebody may do in the game. Higher means more.')),
    h('h4', {}, t('Levels of your groups')),
    groupTable('level', 0),
    h('h4', {}, t('How it works')),
    h(
      'ul',
      {},
      [
        t('Players get the level of their group. If you set one for a single player, that one counts.'),
        t(
          'Rules say from which level something is allowed, for example 2 cars from level 3. The highest step a player reaches counts.',
        ),
        t('Chat commands: from level 5 /kick, /mute and /whitelist, from level 10 /ban and /setgroup.'),
        t('Nobody can kick or ban somebody with a higher level.'),
      ].map(line => h('li', {}, line)),
    ),
    paragraphs(
      t('In most cases it is enough to choose a group: Mod for helpers, Admin for friends you trust fully.'),
    ),
  ]);

// CEI: which parts of its window show up in the game
export const ceiLevelInfo = () =>
  infoButton(t('CEI level'), () => [
    paragraphs(
      t(
        'CEI is the window with the tools in the game. This level only decides what somebody sees in it, from 0 (hardly anything) to 4 (everything).',
      ),
      t(
        'It has nothing to do with the normal level. Which part needs which CEI level is set under Server, In game.',
      ),
    ),
    h('h4', {}, t('CEI levels of your groups')),
    groupTable('UI', 1),
  ]);

// The steps on the page with the rules
export const stepInfo = (title, example) =>
  infoButton(title, () => [
    paragraphs(
      t(
        'Each step starts at a level and counts up to the next one. The highest step a player reaches decides.',
      ),
      example,
      t('Guests and players usually have level 1, mods 5, admins 10.'),
    ),
  ]);
