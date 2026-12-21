// Keeps the state of the current server up to date through a WebSocket.
import { api, ofServer } from '../lib/api.js';

const SIGNED_OUT = 4401; // see internal/web/live.go
const LONGEST_PAUSE = 15000;

// onupdate gets the parts that changed, onstate whether the connection stands.
export function connect({ onupdate, onstate }) {
  const scheme = location.protocol === 'https:' ? 'wss:' : 'ws:';
  const address = `${scheme}//${location.host}/api/${ofServer('live')}`;
  let socket = null;
  let failures = 0;
  let closed = false;
  let timer = 0;

  function open() {
    clearTimeout(timer);
    const mine = (socket = new WebSocket(address));
    mine.onmessage = ({ data }) => {
      if (mine !== socket || closed) return;
      failures = 0;
      onstate(true);
      onupdate(JSON.parse(data));
    };
    mine.onclose = async ({ code }) => {
      if (mine !== socket || closed) return;
      if (code === SIGNED_OUT || failures === 1) await api('me').catch(() => {}); // signs out if the session is over
      if (mine !== socket || closed) return;
      if (failures > 0) onstate(false);
      timer = setTimeout(open, Math.min(LONGEST_PAUSE, 700 * 1.7 ** failures++));
    };
  }

  const onVisible = () => {
    if (!document.hidden && socket.readyState > WebSocket.OPEN) open();
  };
  document.addEventListener('visibilitychange', onVisible);
  open();
  return function close() {
    closed = true;
    clearTimeout(timer);
    document.removeEventListener('visibilitychange', onVisible);
    socket.close();
  };
}
