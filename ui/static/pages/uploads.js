// Sends mods in pieces, so that an upload survives a lost connection, and shows what the server does with them.
import { api, ofServer, post } from '../lib/api.js';
import { iconButton } from '../lib/buttons.js';
import { h, icon, text } from '../lib/dom.js';
import { now, size } from '../lib/format.js';
import { t, translate } from '../lib/i18n.js';
import { renderList } from '../lib/list.js';
import { anim, setIcon, wait } from '../lib/motion.js';
import { ring } from '../lib/parts.js';
import { can, live } from '../lib/state.js';
import { route } from '../lib/tabs.js';
import { toast } from '../lib/toast.js';

const PIECE = 8 * 1024 * 1024;
const MAX_TRIES = 8;
const SHOW_ENDED_FOR = 25; // seconds
const MAX_ROWS = 30;

// ---------------------------------------------------------------- Uploading

const uploads = new Map();
let lastID = 0;
let trayOpen = false;
let refreshTray = () => {};

export async function uploadAll(files) {
  const archives = [...files].filter(file => /\.(zip|rar|7z)$/i.test(file.name));
  if (archives.length < files.length) toast(t('Only .zip, .rar and .7z'), 'bad');
  for (const file of archives) await uploadOne(file);
}

async function uploadOne(file) {
  const upload = {
    id: 'upload-' + ++lastID,
    name: file.name,
    size: file.size,
    state: 'uploading',
    progress: 0,
    rate: 0,
    startedAt: Date.now(),
    cancelled: false,
    request: null,
  };
  uploads.set(upload.id, upload);
  trayOpen = true;
  refreshTray();
  try {
    const { key } = await api(ofServer('uploads'), { name: file.name, size: file.size });
    upload.path = ofServer('uploads/' + key);
    await sendPieces(upload, file);
    if (upload.cancelled) await api(upload.path, undefined, 'DELETE');
    else await api(upload.path, {});
  } catch (error) {
    toast(`${file.name}: ${error.message}`, 'bad');
  }
  uploads.delete(upload.id);
  refreshTray();
}

async function sendPieces(upload, file) {
  let offset = 0;
  let tries = 0;
  while (offset < file.size && !upload.cancelled) {
    try {
      offset = await sendPiece(upload, file.slice(offset, offset + PIECE), offset);
      tries = 0;
    } catch (error) {
      if (upload.cancelled) return;
      if (error.have != null) {
        offset = error.have; // the server knows better where to go on
        continue;
      }
      const refused = error.status && error.status < 500;
      if (refused || ++tries > MAX_TRIES) throw error;
      await wait(1000 * tries);
    }
  }
}

// fetch cannot tell how much has been sent, so this still takes an XMLHttpRequest.
function sendPiece(upload, piece, offset) {
  return new Promise((resolve, reject) => {
    const request = (upload.request = new XMLHttpRequest());
    request.open('PUT', `/api/${upload.path}?offset=${offset}`);
    request.setRequestHeader('X-App', '1');
    request.upload.onprogress = ({ loaded }) => {
      const sent = offset + loaded;
      upload.progress = sent / upload.size;
      upload.rate = sent / ((Date.now() - upload.startedAt) / 1000);
      refreshTray();
    };
    request.onload = () => {
      const { have, error } = parse(request.responseText);
      if (request.status === 200) resolve(have);
      else
        reject(
          Object.assign(new Error(translate(error) || t('Upload interrupted')), {
            status: request.status,
            have,
          }),
        );
    };
    request.onerror = () => reject(new Error(t('No connection')));
    request.onabort = () => reject(new Error(t('Cancelled')));
    request.send(piece);
  });
}

function parse(answer) {
  try {
    return JSON.parse(answer);
  } catch {
    return {}; // a page of the proxy in between
  }
}

function cancel(upload) {
  upload.cancelled = true;
  upload.request?.abort();
}

addEventListener('beforeunload', event => {
  if (uploads.size) event.preventDefault();
});

// ---------------------------------------------------------------- The tray in the corner with all jobs

const STEPS = {
  uploading: ['upload', t('Uploading')],
  queued: ['hourglass', t('Waiting')],
  waiting: ['hourglass', t('Waiting')],
  downloading: ['cloud-download', t('Fetching')],
  checking: ['badge-check', t('Checking')],
  unpacking: ['package-open', t('Unpacking')],
  packing: ['package', t('Packing')],
  loading: ['loader', t('Activating')],
  done: ['check', t('Live')],
  same: ['copy', t('Is there already')],
  failed: ['circle-alert', t('Rejected')],
};
const hasEnded = job => ['done', 'same', 'failed'].includes(job.state);
const hasFailed = job => job.state === 'failed';

function visibleJobs() {
  const isCurrent = job => !hasEnded(job) || hasFailed(job) || now() - job.updated < SHOW_ENDED_FOR;
  const jobs = [...uploads.values(), ...(live.jobs || []).filter(isCurrent)];
  return jobs.toSorted((a, b) => hasEnded(a) - hasEnded(b));
}

export function createTray() {
  const rows = h('div.jobs');
  const progress = ring();
  const title = h('span.lbl');
  const toggleOpen = () => {
    trayOpen = !trayOpen;
    update();
  };
  const head = h(
    'button.trayhead',
    { type: 'button', onclick: toggleOpen },
    progress,
    title,
    icon('chevron-down', 'chev'),
  );
  const hideAll = iconButton('x', t('Hide all'), () => post(ofServer('jobs/hide'), { id: 0 }), 'small');
  const fold = h('div.fold', {}, h('div', {}, rows));
  const el = h(
    'section.tray',
    { 'aria-label': t('Jobs'), hidden: true },
    h('div.trayrow', {}, head, hideAll),
    fold,
  );
  let shown = false;

  function show(wanted) {
    if (wanted === shown) return;
    shown = wanted;
    if (shown) {
      el.hidden = false;
      anim(
        el,
        [
          { opacity: 0, transform: 'translateY(12px)' },
          { opacity: 1, transform: 'none' },
        ],
        320,
      );
      return;
    }
    trayOpen = false;
    anim(el, [{ opacity: 1 }, { opacity: 0 }], 180, 'ease').onfinish = () => {
      el.hidden = !shown;
    };
  }

  function update() {
    const jobs = visibleJobs();
    show(jobs.length > 0 && (route.page === 'mods' || uploads.size > 0));
    if (!shown) return;
    const busy = jobs.filter(job => !hasEnded(job));
    const failed = jobs.filter(hasFailed);
    el.classList.toggle('open', trayOpen);
    fold.classList.toggle('open', trayOpen);
    fold.inert = !trayOpen;
    head.setAttribute('aria-expanded', String(trayOpen));
    el.dataset.state = busy.length ? 'busy' : failed.length ? 'failed' : 'done';
    progress.set(busy.length ? busy.reduce((sum, job) => sum + (job.progress || 0), 0) / busy.length : 1);
    text(title, summary(busy, failed));
    hideAll.hidden = busy.length > 0 || !can('upload');
    renderList(rows, jobs.slice(0, MAX_ROWS), job => job.id, makeRow, showJob);
  }

  refreshTray = update;
  return {
    el,
    update,
    destroy() {
      refreshTray = () => {};
    },
  };
}

function summary(busy, failed) {
  if (busy.length > 1) return t('{n} mods in progress', { n: busy.length });
  if (busy.length) return busy[0].name;
  return failed.length ? t('{n} rejected', { n: failed.length }) : t('Done');
}

function makeRow(job) {
  const isUpload = job.state === 'uploading';
  const dismiss = () => (isUpload ? cancel(job) : post(ofServer('jobs/hide'), { id: job.id }));
  const progress = ring();
  const button = iconButton('x', isUpload ? t('Cancel') : t('Hide'), dismiss, 'small');
  const row = h(
    'div.job',
    {},
    h('div.jobicon', {}, progress, icon('hourglass')),
    h('div.lbl', {}, h('b', {}, job.name), h('small')),
    button,
  );
  return Object.assign(row, { progress, button });
}

function showJob(row, job) {
  const [symbol] = STEPS[job.state] || ['loader'];
  const ended = hasEnded(job);
  row.dataset.state = job.state;
  setIcon(row.querySelector('.jobicon'), job.kind === 'delete' && !ended ? 'trash-2' : symbol);
  row.progress.set(ended ? 1 : job.progress || 0);
  text(row.querySelector('small'), [describe(job), translate(job.message)].filter(Boolean).join(' · '));
  row.button.hidden = !(job.state === 'uploading' || (ended && can('upload')));
}

function describe(job) {
  if (job.state === 'uploading' && job.rate)
    return `${Math.round(job.progress * 100)} % · ${size(job.rate)}/s`;
  if (job.state === 'done' && job.kind === 'delete') return t('Deleted');
  if (job.state === 'done' && job.results?.length > 1) {
    return t('{n} mods live', { n: job.results.filter(result => result.how !== 'same').length });
  }
  return STEPS[job.state]?.[1] || job.state;
}
