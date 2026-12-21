// The connection to the apps for Windows, Linux and Android. They are in cmd/beamserv-ui-app and android.
import { t, translate } from './i18n.js';
import { toast } from './toast.js';

// What the app does for the website. Undefined in a browser.
//   start()          opens the first page of the app
//   framed           the page fills the whole window and leaves room for its buttons, see cmd/beamserv-ui-app/frame.js
//   tick(strong)     lets the phone vibrate for a moment
//   paint(colour)    colours what surrounds the page on a phone
export const app = window.beamservApp;

const root = document.documentElement;
root.classList.toggle('app', !!app);
root.classList.toggle('framed', !!app?.framed);

if (app?.paint) {
  const paint = () => app.paint(getComputedStyle(root).getPropertyValue('--bg').trim());
  addEventListener('theme', paint);
  paint();
}

export const tick = (strong = false) => (app?.tick ? app.tick(strong) : strong && navigator.vibrate?.(18));

if (app?.tick) addEventListener('click', event => event.target.closest?.('[role=switch]') && tick());

// What the website does for the app
window.beamservPage = {
  // The back button of Android closes what lies on top. Returns false if there is nothing.
  back() {
    if (!document.querySelector('.popover:not([inert]), .sheet:not([inert]), .raised')) return false;
    document.body.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }),
    );
    return true;
  },
  // The window for Linux does not show downloads itself.
  downloaded(name, complete) {
    if (complete) toast(t('Saved in your downloads · {x}', { x: name }));
    else toast(t('The download broke off'), 'bad');
  },
  // Something in the app went wrong.
  say: text => toast(translate(text), 'bad'),
};
