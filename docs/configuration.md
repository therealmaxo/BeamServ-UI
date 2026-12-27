# Settings

Everything can be set on the website. This page is for installs without the setup, and for the details.

## Installer options

```sh
curl -fsSL https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.sh | sudo sh -s -- --version 1.1.0 --port 3010 --user pterodactyl
```

| Option | Meaning |
|---|---|
| `--version` | a specific version from [Releases](https://github.com/therealmaxo/BeamServ-UI/releases) |
| `--port` | port of the website, default `3010` |
| `--user` | run as this user, default `beamserv`, or the owner of the server folders if Wings runs here |
| `--node` | only the small service for a website on another machine, port `3011` |
| `--website` | turn that service into a website of its own |
| `--uninstall` | remove BeamServ-UI, the data stays |

On Windows, the top of [install.ps1](../install.ps1) shows how to pass a version.

## Game servers on other machines

One website can control servers on several machines. On each other machine runs a small service without a website or accounts:

```sh
curl -fsSL https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.sh | sudo sh -s -- --node
```

It shows a code. Enter it under **Server → Website → Machines**, or while adding a server. The code contains the key for this machine, so treat it like a password. To see it again:

```sh
sudo beamserv-ui --data /var/lib/beamserv-ui node code
```

The code contains the addresses of the machine in its network. If the website has to use another one, for example a domain, add it at the end: `node code example.com:3011`

- The website connects to port `3011` of the machine (TCP), so the firewall there has to allow it. The connection is encrypted, and both sides check that they talk to the right one.
- An existing BeamServ-UI becomes such a service with `--node`. Its servers stay, its website and accounts are switched off.
- With Docker, use `command: beamserv-ui node` and the port `3011:3011`. Show the code with `docker compose exec beamserv-ui beamserv-ui node code 192.168.1.20`, with the address of the machine.
- On Windows, start it with `beamserv-ui.exe node`.

## Data

| Installed with | Folder |
|---|---|
| Linux installer, .deb, .rpm | `/var/lib/beamserv-ui` |
| Windows | `%LOCALAPPDATA%\BeamServ-UI\data` |
| Docker | the volume `data` |

The statistics are in `servers/<ID>/stats.db`: numbers, names of players, cars and maps, no IP addresses and no chat.

Logs on Linux: `journalctl -u beamserv-ui`. Forgot your password: `sudo -u beamserv beamserv-ui --data /var/lib/beamserv-ui passwd NAME`

An update from the website keeps the previous program as `beamserv-ui.old`. To go back, stop BeamServ-UI and rename it.

In Docker, an update from the website lies in the folder `program` of the volume `data` and starts from there as long as it is newer than the image. To go back to the version of the image, delete that folder and restart the container.

## Environment variables

They take precedence over `config.json`.

| Variable | Meaning | Default |
|---|---|---|
| `DATA_DIR` | folder for settings and databases | `data` |
| `LISTEN` | address and port | `:3010` |
| `ORIGIN` | public address, for example `https://beam.example.com` | any |
| `TITLE` | name on the sign-in page | |
| `SHARE_DIR` | server folder that contains `Resources` | |
| `PANEL_URL`, `PANEL_KEY`, `SERVER_UUID` | Pterodactyl. Together with `SHARE_DIR` they replace the setup | |
| `PANEL_HOST` | host header, if the panel has another name internally | |
| `DB_HOST`, `DB_USER`, `DB_PASS`, `DB_NAME` | panel database, for signing in with panel accounts | |
| `SOURCE_AGE`, `SOURCE_EVERY` | seconds a new file must stay unchanged, seconds between checks | `900`, `120` |
| `TRASH_DAYS` | days until deleted mods are removed for good | `30` |
| `STATS_DAYS` | days the statistics go back, `0` turns them off | `400` |
| `MAX_UPLOAD_GB`, `MAX_UNPACKED_GB`, `MIN_FREE_GB` | limits for imports | `25`, `80`, `5` |

## Panel accounts

To let Pterodactyl accounts sign in, BeamServ-UI reads the panel database. Give it a user that may only read the columns it needs:

```sql
CREATE USER 'beamserv'@'%' IDENTIFIED BY 'a-long-password';
GRANT SELECT (id, username, email, password, root_admin, use_totp) ON panel.users TO 'beamserv'@'%';
GRANT SELECT (id, uuid, owner_id) ON panel.servers TO 'beamserv'@'%';
GRANT SELECT (user_id, server_id, permissions) ON panel.subusers TO 'beamserv'@'%';
```

Rights come from the panel: the owner and panel admins may do everything, subusers what their permissions allow. Accounts with two-factor authentication cannot sign in yet.

## Mod sources

- **OneDrive** only needs the share link, no Microsoft account. Microsoft does not document this way, so it may stop working some day.
- A file is fetched once it has been unchanged for 15 minutes (`SOURCE_AGE`).
- A mod deleted in the cloud stays on the server until you delete it on the website.
- Google Drive, Dropbox and Nextcloud are new and little tested. Please report problems.
