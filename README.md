# BeamServ-UI

Web interface for BeamNG.drive multiplayer servers (BeamMP). One small program, no database server, no Python, no Node.

**English** · [Deutsch](README.de.md)

![Cockpit](docs/cockpit.webp)

- **Cockpit:** start, stop and restart the server, see who is online, message everyone, start a race countdown
- **Several servers:** manage all of them in one place and switch at the top. Servers in a Pterodactyl panel and servers that BeamServ-UI runs itself can be mixed
- **Mods:** upload `.zip`, `.rar` and `.7z`, even bundles with several mods. BeamServ-UI unpacks and checks them and puts them live without a restart. Download, delete and restore work too
- **Cloud and network drives:** fetches new mods by itself from OneDrive, Google Drive, Dropbox, Nextcloud, WebDAV, a network drive (SMB) or a local folder
- **Players:** whitelist, kick, ban, mute, groups and levels
- **Sky and rules:** time of day, weather, gravity, cars per player, blocked cars and parts
- **Notifications:** by e-mail (your own mail server works), Discord, Telegram, ntfy or webhook, for example when the server goes offline
- **Accounts:** one login per person with individual rights for each server, plus a log of who did what
- **Updates:** BeamServ-UI can install its own updates while nobody is playing
- **Apps:** a program for Windows and Linux and an app for Android, in addition to the browser
- **Devices:** see where you are signed in and sign out single devices

Every option that needs explaining has an info button next to it. The interface speaks English, German, Spanish, French, Italian, Polish, Brazilian Portuguese and Russian. You choose the language on the sign-in page already. Only English and German have been checked by people, so corrections of the others are very welcome.

![Mods](docs/mods.webp)

![On the phone](docs/phone.webp)

## Install

There are two parts. **BeamServ-UI** runs next to the game server and offers the website. The **apps** are optional: they open that website in a window of their own, and on a PC they can also run the servers themselves.

| You want to | Take |
|---|---|
| run servers on your Windows PC | the [Windows app](#windows-10-and-11) |
| run servers on a Linux machine or a rented server | the [Linux installer](#linux-debian-12-ubuntu-2204) or [Docker](#docker) |
| only connect to a server that already has BeamServ-UI | any browser, or one of the [apps](#apps) |

You need a BeamMP AuthKey for a new server. You get one for free at [keymaster.beammp.com](https://keymaster.beammp.com).

### Linux (Debian 12+, Ubuntu 22.04+)

```sh
curl -fsSL https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.sh | sudo sh
```

The installer prints a link. Open it in your browser and follow the steps.

### Windows 10 and 11

Download the **[installer](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-windows-setup.exe)** and open it. It needs no admin rights.

Windows warns about it at first, because the program has no paid signature: **More info → Run anyway**. This warning usually does not appear if you install it with PowerShell instead:

```powershell
irm https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.ps1 | iex
```

Then choose **Run servers on this computer**. The app downloads the official BeamMP server for Windows and runs it in the background, without a virtual machine and without Docker. A few things to know:

- The servers run as long as the window is open.
- Windows may ask whether the program is allowed through the firewall. Allow it.
- Friends outside your home can only join if port 30814 (TCP and UDP) is forwarded to this computer in your router.

There is also a [portable .exe](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-windows-amd64.exe) that starts without being installed. To run BeamServ-UI without a window, for example as a service, take [beamserv-ui-windows-amd64.exe](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-windows-amd64.exe).

### Docker

```sh
curl -fsSLO https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/deploy/compose.yml
docker compose up -d
docker compose logs
```

The log shows the setup link. Replace the address in it with the address of your machine.

### Apps

| System | Download |
|---|---|
| Windows 10 and 11 | [installer](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-windows-setup.exe) · [portable .exe](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-windows-amd64.exe) |
| Debian 12+, Ubuntu 22.04+, Mint | [.deb](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-amd64.deb) · [.deb for ARM](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-arm64.deb) |
| Fedora | [.rpm](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-amd64.rpm) · [.rpm for ARM](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-arm64.rpm) |
| Other Linux systems | [single file](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-amd64), needs WebKitGTK 4.1 |
| Android 11+ | [.apk](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-android.apk) |

At the first start, enter the address that you also use in the browser. On Windows and Linux, the app can run servers on that computer instead.

**Android** asks once whether your browser may install apps.

The apps ask GitHub once a day whether there is a newer version. On Windows, and with the single file for Linux, a button next to the window buttons installs it. On Android, the app offers the download, and you install the new .apk over the old one.

### A specific version

All versions are listed under [Releases](https://github.com/therealmaxo/BeamServ-UI/releases).

```sh
curl -fsSL https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.sh | sudo sh -s -- --version 1.0.0
```

Other options: `--port 8080`, `--user NAME`, `--uninstall`. On Windows, the top of [install.ps1](install.ps1) shows how to pass a version.

## Setup

The setup asks how your server runs:

| | New server | Pterodactyl |
|---|---|---|
| For whom | You have no server yet | Your server already runs in a Pterodactyl panel |
| BeamMP server | BeamServ-UI downloads and runs it | Stays in the panel |
| You need | an AuthKey | a client API key (`ptlc_…`) and access to the server folder |
| Sign-in | accounts in BeamServ-UI | the same, and optionally your panel accounts |

Both ways install [Cobalt Essentials](https://github.com/prestonelam2003/CobaltEssentials) and the Cobalt Essentials Interface (CEI) if they are missing. They are downloaded from their official releases and checked against a fixed checksum.

**Pterodactyl:** BeamServ-UI writes mods directly into the server folder, so it must run on the same machine or have that folder mounted. The folder is usually `/var/lib/pterodactyl/volumes/<server id>`. Install with the user that owns it: `--user pterodactyl`.

### Ports

| Port | For |
|---|---|
| 3010 TCP | the website |
| 30814 TCP and UDP | the game, must be reachable from the internet. Each further server has its own port |

### Further servers

Click the server name at the top, then **Add a server**. With Docker, also add the port of each further game server to `compose.yml`.

## Reach it from the internet

Do not open port 3010 to the internet as it is, because the connection is not encrypted. Use a domain and a reverse proxy with HTTPS:

1. Let the domain point to your reverse proxy.
2. Forward it to port 3010. The proxy must allow WebSockets and requests of at least 10 MB, as mods are uploaded in pieces of 8 MB.
   - **Caddy** does everything by itself:
     ```
     beam.example.com {
         reverse_proxy 127.0.0.1:3010
     }
     ```
   - **Nginx Proxy Manager:** add a proxy host with scheme `http` and port `3010`, switch on **Websockets Support**, then request a certificate under **SSL** and switch on **Force SSL**.
3. Set `ORIGIN` to the address, for example `https://beam.example.com`. BeamServ-UI then accepts requests from this address only and sends its cookies over HTTPS only.
   - **Docker:** in `compose.yml`
   - **Linux:** `sudo systemctl edit beamserv-ui`, then add the two lines `[Service]` and `Environment=ORIGIN=https://beam.example.com`, and restart with `sudo systemctl restart beamserv-ui`
4. Keep port 3010 closed in the router and firewall.

## Sign-in and devices

**Stay signed in** on the sign-in page decides how long a device stays signed in: 30 days after your last visit, or only until you close the browser. You can change this later under **Profile → Devices**. There you also see all devices that are signed in to your account, and you can sign out any of them.

## Updates

BeamServ-UI looks for new versions once a day. Under **Server → Website** you choose whether it installs them by itself while nobody is playing, only tells you, or does not look at all.

| Installed with | Update |
|---|---|
| Linux installer | on the website, or run the installer again |
| App for Windows | in the app, or run the installer again |
| .deb, .rpm | download the new package and install it |
| Docker | `docker compose pull && docker compose up -d` |

Every download is compared with its checksum. Settings, accounts and mods stay. Servers in a Pterodactyl panel keep running during an update. Servers that BeamServ-UI runs itself restart.

An update from the website keeps the previous program as `beamserv-ui.old` next to the new one. To go back, stop BeamServ-UI and rename that file.

## Good to know

- **Large downloads crash your router?** Set a limit under Server → Website → Download speed. It applies to all downloads together and takes effect immediately. Interrupted downloads can be resumed.
- **Forgot your password:** `sudo -u beamserv beamserv-ui --data /var/lib/beamserv-ui passwd NAME`
- **Logs on Linux:** `journalctl -u beamserv-ui`
- **Your data** is in `/var/lib/beamserv-ui`, on Windows in `%LOCALAPPDATA%\BeamServ-UI\data`.
- **OneDrive** uses the share link only and needs no Microsoft account. Microsoft does not document this way officially, so it may stop working some day.
- **Deleted in the cloud?** The mod stays on the server until you delete it on the website.
- **New and little tested:** the apps, Google Drive, Dropbox and Nextcloud. Please [report](https://github.com/therealmaxo/BeamServ-UI/issues) what does not work.
- **Only share mods you are allowed to share.** Anyone who joins your server downloads them.

## Configuration

Everything can be set on the website. For automated installs there are environment variables, which take precedence over `config.json`:

| Variable | Meaning | Default |
|---|---|---|
| `DATA_DIR` | folder for settings and databases | `data` |
| `LISTEN` | address and port | `:3010` |
| `ORIGIN` | fixed public address, e.g. `https://beam.example.com` | any |
| `TITLE` | name shown on the sign-in page | |
| `SHARE_DIR` | server folder that contains `Resources` | |
| `PANEL_URL`, `PANEL_KEY`, `SERVER_UUID` | Pterodactyl. Together with `SHARE_DIR` they replace the setup | |
| `PANEL_HOST` | host header, if the panel has another name internally | |
| `DB_HOST`, `DB_USER`, `DB_PASS`, `DB_NAME` | panel database for signing in with panel accounts | |
| `SOURCE_AGE`, `SOURCE_EVERY` | seconds a file must be unchanged, seconds between checks | `900`, `120` |
| `TRASH_DAYS` | days until deleted mods are removed for good | `30` |
| `MAX_UPLOAD_GB`, `MAX_UNPACKED_GB`, `MIN_FREE_GB` | limits for imports | `25`, `80`, `5` |

The panel database needs a user that may only read:

```sql
CREATE USER 'beamserv'@'%' IDENTIFIED BY 'a-long-password';
GRANT SELECT (id, username, email, password, root_admin, use_totp) ON panel.users TO 'beamserv'@'%';
GRANT SELECT (id, uuid, owner_id) ON panel.servers TO 'beamserv'@'%';
GRANT SELECT (user_id, server_id, permissions) ON panel.subusers TO 'beamserv'@'%';
```

Panel accounts with two-factor authentication cannot sign in yet.

## Development

Go 1.26 or newer is all you need. The interface is plain JavaScript and CSS without a build step.

```sh
go run ./cmd/beamserv-ui --data data
go test ./...
node ui/check.mjs    # finds missing translations and icons
deploy/build.sh 1.0.0    # builds all programs, packages and apps into dist
```

**[The playground](playground/README.md)** is BeamServ-UI with everything around it imitated: panel, mailbox, Discord, clouds and players. There you can try out every part of it without a real server or account.

| Folder | Contents |
|---|---|
| `cmd/beamserv-ui` | the program without a window and its commands |
| `cmd/beamserv-ui-app` | the app for Windows and Linux |
| `android` | the app for Android, built without Gradle |
| `internal/program` | what both programs have in common: start, stop, restart |
| `internal/web` | website and API. `web.go` lists all routes and the right each one needs |
| `internal/servers` | all managed servers and what BeamServ-UI does for each of them |
| `internal/game` | talks to one game server. Both kinds implement `game.Server` |
| `internal/mods` | unpacks, checks and activates mods |
| `internal/source` | places that mods come from. Each one implements `source.Source` |
| `internal/notify` | ways to send notifications. Each one implements `sender` |
| `internal/auth`, `internal/store` | accounts, rights and databases |
| `internal/update` | looks for new versions and installs them |
| `bridge` | Cobalt extension that connects the running game server |
| `ui/static` | the interface: `pages`, the `shell` around them, `setup`, `start` for the first page of the apps, and shared parts in `lib` |
| `playground` | the playground |
| `deploy` | packages, Docker and the build of a release |

To add a source or a kind of notification, write one file that describes its fields and register it. The interface builds the form from that description.

English texts are written directly in the code and serve as the key for translations. For another language, copy `ui/static/lang/de.json`, translate it, and add it to `LANGUAGES` in `ui/static/lib/i18n.js`. Languages with more than two forms for numbers also have `plurals`, see `pl.json`. The font covers Latin and Cyrillic letters.

A tag such as `v1.0.0` makes GitHub build and publish a release. Found a security problem? See [SECURITY.md](SECURITY.md).

## License

BeamServ-UI is licensed under the [GPL-3.0](LICENSE). Icons: [Lucide](ui/static/vendor/LUCIDE-LICENSE.txt) (ISC). Font: [Saira](ui/static/vendor/SAIRA-LICENSE.txt) and [Exo 2](ui/static/vendor/EXO2-LICENSE.txt) (OFL).

This is a community project. It is not affiliated with BeamNG GmbH, BeamMP, Pterodactyl, or the authors of Cobalt Essentials and CEI.
