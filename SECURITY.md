# Security

Please report security problems privately: [open a security advisory](https://github.com/therealmaxo/BeamServ-UI/security/advisories/new). Do not create a public issue for them.

Say which version you use and how to reproduce the problem. Remove passwords, share links, AuthKeys and API keys first.

Only the newest version gets fixes.

## What BeamServ-UI does

- Passwords are stored as bcrypt hashes. Repeated wrong passwords block the account for a while.
- Everybody sees the devices that are signed in to their own account and can sign them out. A new password signs out all others.
- Every request is checked on the server for the rights of the account, for each game server separately.
- Share links, API keys and mail passwords are never sent back to the browser. They are stored in the data folder, which only the user running BeamServ-UI may read.
- Archives are checked before they are unpacked: size, number of files, and paths that lead out of the folder.
- Updates are compared with the checksum of the release on GitHub.
- The apps show only the address you entered. They ask for HTTPS first and use an unencrypted connection by themselves only within your own network.

## What you should do

- Use HTTPS and set `ORIGIN` before you open the website to the internet. The [README](README.md#reach-it-from-the-internet) shows how.
- Give accounts only the rights they need. Whoever may upload mods can run Lua code for every player who joins.
