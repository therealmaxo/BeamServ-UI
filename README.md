# BeamServ-UI

Web interface for BeamMP servers. Manage mods, players, the map, weather and settings in the browser, in a desktop app or on your phone. Runs on its own or next to Pterodactyl.

**English** · [Deutsch](README.de.md)

![Cockpit](docs/cockpit.webp)

## Install

For a new server you need a free AuthKey from [keymaster.beammp.com](https://keymaster.beammp.com).

**Linux** (Debian 12+, Ubuntu 22.04+)

```sh
curl -fsSL https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.sh | sudo sh
```

The installer prints a link. Open it and follow the setup.

**Windows 10 and 11**

Download the [installer](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-windows-setup.exe), start it and choose **Run servers on this computer**. No admin rights needed. Windows warns at first because the app is not signed: **More info → Run anyway**. With PowerShell the warning usually does not appear:

```powershell
irm https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.ps1 | iex
```

**Docker**

```sh
curl -fsSLO https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/deploy/compose.yml
docker compose up -d
docker compose logs   # shows the setup link
```

**Pterodactyl:** see the [guide](docs/pterodactyl.md).

Friends outside your home network can only join if port 30814 (TCP and UDP) is open. If that does not work, see [Hosting at home](docs/hosting.md).

## Apps

| System | Download |
|---|---|
| Windows 10 and 11 | [Installer](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-windows-setup.exe) · [Portable](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-windows-amd64.exe) |
| Android 11+ | [APK](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-android.apk) |
| Debian, Ubuntu, Mint | [.deb](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-amd64.deb) · [ARM](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-arm64.deb) |
| Fedora | [.rpm](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-amd64.rpm) · [ARM](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-arm64.rpm) |
| Other Linux | [Single file](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-amd64) (needs WebKitGTK 4.1) |

At the first start, enter the address of your BeamServ-UI, the same one you use in the browser. On Windows and Linux the app can run the servers itself instead.

## Features

- **Cockpit:** start, stop and restart, see who is online, message everyone, race countdown
- **Mods:** upload `.zip`, `.rar` and `.7z`, also bundles of several mods. They go live without a restart. New mods can come by themselves from OneDrive, Google Drive, Dropbox, Nextcloud, WebDAV, a network drive or a folder
- **Players:** whitelist, kick, ban, mute, groups and levels
- **Map, time and weather**, gravity, cars per player, blocked cars and parts
- **Statistics:** players, playing time, cars, maps, processor and memory as graphs, up to 400 days back
- **Search** for players, mods, maps and settings, with `Ctrl+K`
- **Notifications** by e-mail, Discord, Telegram, ntfy or webhook
- **Accounts** with rights per server and a log of who did what
- **Several servers** in one place, Pterodactyl and your own mixed, also on [other machines](docs/configuration.md#game-servers-on-other-machines)
- **Updates** with one click, or by themselves while nobody plays
- **Languages:** English, German, Spanish, French, Italian, Polish, Portuguese, Russian

<p>
  <img src="docs/mods.webp" alt="Mods" width="49%">
  <img src="docs/map.webp" alt="Map" width="49%">
</p>
<p>
  <img src="docs/stats.webp" alt="Statistics" width="49%">
  <img src="docs/sky.webp" alt="Time and weather" width="49%">
</p>
<p>
  <img src="docs/phone.webp" alt="Cockpit on the phone" width="32%">
  <img src="docs/phone-mods.webp" alt="Mods on the phone" width="32%">
  <img src="docs/phone-stats.webp" alt="Statistics on the phone" width="32%">
</p>

## Updates

BeamServ-UI checks for new versions once a day. Under **Server → Website** you choose whether it installs them by itself, only tells you, or does not check. Settings, accounts and mods stay.

| Installed with | Update |
|---|---|
| Linux installer | on the website, or run the installer again |
| Docker | on the website. `docker compose pull && docker compose up -d` renews the whole image |
| Windows app | button next to the window buttons |
| .deb, .rpm | the same button, Linux asks for your password |
| Android app | the app offers it, Android asks before it installs |

## More

- [Pterodactyl](docs/pterodactyl.md)
- [Hosting at home](docs/hosting.md): localhost, home network, port forwarding, CGNAT, HTTPS
- [Settings](docs/configuration.md): installer options, environment variables, data folders
- [Development](docs/development.md)
- Bugs and ideas: [Issues](https://github.com/therealmaxo/BeamServ-UI/issues). Security problems: [SECURITY.md](SECURITY.md)

Only share mods you are allowed to share. Everyone who joins your server downloads them.

## License

[GPL-3.0](LICENSE). Icons: [Lucide](ui/static/vendor/LUCIDE-LICENSE.txt) (ISC). Fonts: [Saira](ui/static/vendor/SAIRA-LICENSE.txt) and [Exo 2](ui/static/vendor/EXO2-LICENSE.txt) (OFL). [Go libraries](ui/static/vendor/GO-LICENSES.txt).

The GPL does not cover pictures of maps and mods, see [Rights to pictures](LICENSE-PICTURES.md).

A community project, not affiliated with BeamNG GmbH, BeamMP, Pterodactyl or the authors of Cobalt Essentials.
