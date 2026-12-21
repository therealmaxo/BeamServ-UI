import { t, translate } from './i18n.js';
import { current } from './state.js';
import { toast } from './toast.js';

export async function api(path, data, method = data === undefined ? 'GET' : 'POST') {
  let response;
  try {
    response = await fetch('/api/' + path, {
      method,
      headers: method === 'GET' ? {} : { 'Content-Type': 'application/json', 'X-App': '1' },
      body: data === undefined ? undefined : JSON.stringify(data),
    });
  } catch {
    throw new Error(t('No connection'));
  }
  const body = await response.json().catch(() => ({}));
  if (response.status === 401 && path !== 'login') dispatchEvent(new Event('signedout'));
  if (!response.ok) {
    const error = new Error(translate(body.error) || t('That did not work'));
    throw Object.assign(error, { status: response.status });
  }
  return body;
}

export const ofServer = path => `servers/${encodeURIComponent(current.id)}/${path}`;

// Waits for a request and tells how it went. Returns the answer, or null if it failed.
export async function attempt(request, done) {
  try {
    const answer = await request;
    if (done) toast(done);
    return answer;
  } catch (error) {
    toast(error.message, 'bad');
    return null;
  }
}

export const post = (path, data, done) => attempt(api(path, data), done);
export const remove = (path, done) => attempt(api(path, undefined, 'DELETE'), done);

// Runs a function of CEI or of the WebBridge in the game.
export const command = async (name, args = [], done) =>
  (await post(ofServer('command'), { name, args }, done)) !== null;

// For sliders: sends the newest value only, and never two at the same time.
export function newestOnly(send) {
  let busy = false;
  let waiting = [];
  return async value => {
    waiting = [value];
    if (busy) return;
    busy = true;
    while (waiting.length) await send(waiting.pop());
    busy = false;
  };
}
