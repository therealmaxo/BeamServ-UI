import { api, attempt } from './lib/api.js';
import './lib/app.js';
import { language } from './lib/i18n.js';
import { me, replace } from './lib/state.js';
import { showLogin } from './shell/login.js';
import { chooseServer, loadServers } from './shell/servers.js';
import { showShell } from './shell/shell.js';

const root = document.getElementById('app');
let title = '';
let leaveShell = null; // only while somebody is signed in

function signIn(account) {
  replace(me, { ...account, prefs: account.prefs || {} });
  window.theme.keep(me.prefs); // the look belongs to the account, not to the device
  const wanted = me.prefs.language;
  if (wanted && wanted !== 'auto' && wanted !== language) {
    location.reload();
    return;
  }
  openServer();
}

// Without an ID it is the one that was used last.
async function openServer(id) {
  if ((await attempt(loadServers().then(() => true))) === null) return;
  leaveShell?.();
  chooseServer(id);
  leaveShell = showShell(root, {
    onswitch: openServer,
    onadd: async () => (await import('./setup/adding.js')).showAdding(openServer),
    onsignout: signOut,
  });
}

async function signOut() {
  await api('logout', {}).catch(() => {});
  signedOut();
}

function signedOut() {
  leaveShell?.();
  leaveShell = null;
  showLogin(root, title, signIn);
}

addEventListener('signedout', () => leaveShell && signedOut());
addEventListener('serverschanged', () => openServer());

async function start() {
  let hello;
  try {
    hello = await api('hello');
  } catch {
    setTimeout(start, 3000); // the program is just starting
    return;
  }
  if (hello.setup) {
    const { showSetup } = await import('./setup/first.js');
    showSetup(root);
    return;
  }
  title = hello.title;
  try {
    signIn(await api('me'));
  } catch (error) {
    // Only somebody who is not signed in needs the form. Everything else passes.
    if (error.status === 401) showLogin(root, title, signIn);
    else setTimeout(start, 3000);
  }
}

start();
