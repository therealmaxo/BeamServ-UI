// Settings of the website itself, updates and the link to the project
import { api, attempt, post } from '../lib/api.js';
import { wideButton } from '../lib/buttons.js';
import { h, icon, text } from '../lib/dom.js';
import { ago } from '../lib/format.js';
import { decimal, t, translate } from '../lib/i18n.js';
import { infoButton, paragraphs } from '../lib/info.js';
import { field, slider } from '../lib/inputs.js';
import { languageButton } from '../lib/languages.js';
import { wait } from '../lib/motion.js';
import { me } from '../lib/state.js';
import { segment, textOptions } from '../lib/tabs.js';
import { toast } from '../lib/toast.js';
import { machinesPanel } from './machines.js';

export const REPOSITORY = 'https://github.com/therealmaxo/BeamServ-UI';

export const projectLink = () =>
  h(
    'a.project',
    { href: REPOSITORY, target: '_blank', rel: 'noopener noreferrer' },
    icon('github'),
    'BeamServ-UI',
  );

const choice = (symbol, name, control, info) =>
  h('div.row.choice', {}, icon(symbol), h('span.lbl', {}, name, info), control);

const rateInfo = () =>
  infoButton(t('Download speed'), () =>
    paragraphs(
      t('All downloads from this website together do not get faster than this.'),
      t(
        'That keeps room for the game if many friends fetch mods at the same time. Some home routers even give up under full load.',
      ),
    ),
  );

const updatesInfo = () =>
  infoButton(t('Updates'), () => [
    paragraphs(t('BeamServ-UI looks once a day at GitHub for a new version.')),
    h(
      'ul',
      {},
      [
        t(
          'Automatic: installs it while nobody is playing. BeamMP servers that BeamServ-UI runs itself are updated too.',
        ),
        t('Tell me: only shows that there is one.'),
        t('Off: does not ask GitHub.'),
      ].map(line => h('li', {}, line)),
    ),
    paragraphs(
      t(
        'Every file is compared with its checksum. Servers that BeamServ-UI runs itself restart during an update, servers in a Pterodactyl panel keep running.',
      ),
      t(
        'In Docker, BeamServ-UI cannot replace itself. Get new versions with: docker compose pull && docker compose up -d',
      ),
    ),
  ]);

export function websiteView() {
  const title = field(
    t('Name of the website'),
    { icon: 'tag', maxlength: 60, keep: true, mayBeEmpty: true },
    async value => {
      if (!(await post('site', { title: value }, t('Saved')))) return false;
      me.title = value;
    },
  );
  const rate = slider(
    t('Download speed'),
    {
      icon: 'download',
      min: 0,
      max: 125,
      curve: 2,
      format: v => (v ? `${decimal(v)} ${t('MB/s')}` : t('unlimited')),
      info: rateInfo(),
    },
    value => post('site', { rate: value }),
  );
  const language = languageButton(async code => {
    if (await post('site', { language: code }, t('Saved'))) language.set(code);
  });
  const updates = updatesPanel();
  const machines = machinesPanel();
  return {
    el: h(
      'div.duo.always',
      {},
      h(
        'section.panel',
        {},
        h('h2', {}, icon('globe'), t('Website')),
        title,
        rate,
        choice('bell', t('Language of notifications'), language),
      ),
      updates.el,
      machines.el,
    ),
    async load() {
      const site = await attempt(api('site'));
      if (!site) return;
      title.set(site.title);
      rate.set(site.rate);
      language.set(site.language);
      updates.show(site.update);
      machines.load(site.update.version);
    },
  };
}

function updatesPanel() {
  const version = h('span.lbl');
  const news = h('p.hint');
  const mode = segment(
    textOptions([
      ['auto', t('Automatic')],
      ['tell', t('Tell me')],
      ['off', t('Off')],
    ]),
    value => post('site', { updates: value }, t('Saved')),
    { label: t('Updates') },
  );
  const check = wideButton(
    'refresh-cw',
    t('Look now'),
    async () => {
      check.disabled = true;
      const status = await post('update/check', {});
      check.disabled = false;
      if (status) show(status);
    },
    'ghost',
  );
  let installed = '';
  const install = wideButton(
    'circle-arrow-up',
    '',
    async () => {
      install.disabled = true;
      const started = await post(
        'update/install',
        {},
        t('Update is running, the website is back in a moment'),
      );
      if (started) await otherVersionThan(installed);
      install.disabled = false;
    },
    'prime',
  );

  function show(status) {
    installed = status.version;
    const isRelease = /^\d/.test(status.version);
    text(version, isRelease ? t('Version {x}', { x: status.version }) : status.version);
    mode.set(status.mode);
    news.classList.toggle('warn', !!status.error);
    text(news, describe(status));
    install.hidden = !status.available || ['docker', 'hand'].includes(status.way);
    text(install.querySelector('span'), t('Install version {x}', { x: status.latest }));
  }

  return {
    show,
    el: h(
      'section.panel',
      {},
      h('h2', {}, icon('package'), 'BeamServ-UI', updatesInfo()),
      h('div.row', {}, icon('badge-check'), version, projectLink()),
      choice('refresh-cw', t('Updates'), mode),
      news,
      h('div.ends', {}, check, install),
    ),
  };
}

function describe(status) {
  if (status.error) return translate(status.error);
  if (status.available && status.way === 'docker') {
    return t('Version {x} is available. Get it with: docker compose pull && docker compose up -d', {
      x: status.latest,
    });
  }
  if (status.available && status.way === 'hand') {
    return t('Version {x} is available. Download it from GitHub.', { x: status.latest });
  }
  if (status.available) return t('Version {x} is available', { x: status.latest });
  return status.checked ? `${t('Up to date')} · ${t('checked {x}', { x: ago(status.checked) })}` : '';
}

// Waits until the new version answers and opens the website again.
async function otherVersionThan(old) {
  for (let i = 0; i < 60; i++) {
    await wait(2000);
    const site = await api('site').catch(() => null);
    if (site && site.update.version !== old) {
      location.reload();
      return;
    }
  }
  toast(t('The update takes longer than usual. Have a look at the log of BeamServ-UI'), 'bad');
}
