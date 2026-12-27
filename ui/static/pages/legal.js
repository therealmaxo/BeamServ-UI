// Licenses and rights: of the program itself, of pictures and of what others made
import { h, icon } from '../lib/dom.js';
import { t } from '../lib/i18n.js';
import { link } from '../lib/info.js';
import { me } from '../lib/state.js';
import { REPOSITORY } from './website.js';

const file = name => new URL(`../vendor/${name}`, import.meta.url).pathname;

const part = (symbol, title, ...content) =>
  h('section.panel.legal', {}, h('h2', {}, icon(symbol), title), ...content);

export function legalView() {
  const used = [
    ['Lucide', 'ISC', 'LUCIDE-LICENSE.txt'],
    ['Saira', 'OFL', 'SAIRA-LICENSE.txt'],
    ['Exo 2', 'OFL', 'EXO2-LICENSE.txt'],
    [t('Go libraries'), t('several'), 'GO-LICENSES.txt'],
  ];
  return {
    el: h(
      'div.duo.always',
      {},
      part(
        'scale',
        t('License'),
        h('p', {}, '© 2026 MXS'),
        h(
          'p',
          {},
          t(
            'BeamServ-UI is free software under the GNU General Public License, version 3. You may use, change and share it under the same terms. It comes without any warranty.',
          ),
        ),
        link(`${REPOSITORY}/blob/main/LICENSE`, 'GPL-3.0'),
        link(REPOSITORY, t('Source code')),
      ),
      part(
        'image',
        t('Rights to pictures'),
        me.maps?.length > 0 &&
          h(
            'p',
            {},
            t(
              'The pictures of the maps from BeamNG.drive belong to BeamNG GmbH. They are not under the GPL. Nobody may use them elsewhere without permission from BeamNG GmbH.',
            ),
          ),
        h('p', {}, t('Pictures of mods belong to the authors of the mods.')),
      ),
      part(
        'badge-check',
        t('Names and brands'),
        h(
          'p',
          {},
          t(
            'BeamServ-UI is a community project. It is not connected to BeamNG GmbH, BeamMP, Pterodactyl or the authors of Cobalt Essentials. Their names and brands belong to them.',
          ),
        ),
      ),
      part(
        'package',
        t('Made with'),
        ...used.map(([name, license, text]) =>
          h('div.row', {}, h('span.lbl', {}, name), link(file(text), license)),
        ),
      ),
    ),
  };
}
