// What all parts of the website share.

export const me = { name: '', kind: '', owner: false, rights: {}, prefs: {}, title: '', panel: false };

// The server that is shown right now, one entry of the list from the API.
export const current = { id: '', name: '', kind: '', console: false };
export const servers = [];

// Parts of its state, kept up to date through the WebSocket.
export const live = {};

export const can = right => me.owner || !!me.rights[current.id]?.includes(right);

export function replace(target, values) {
  for (const key of Object.keys(target)) delete target[key];
  Object.assign(target, values);
}

// Lua cannot tell an empty list from an empty object.
export const list = value => (Array.isArray(value) ? value : []);

// Older versions of the WebBridge cannot do everything. A new one runs after the next start of the server.
export const bridgeCan = version => (live.game?.version || 0) >= version;

export const onlinePlayer = name => list(live.game?.players).find(player => player.name === name);
export const knownPlayer = name => list(live.game?.known).find(player => player.name === name);
export const groupNamed = name => list(live.game?.groups).find(group => group.name === name);
