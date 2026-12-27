# BeamServ-UI

Weboberfläche für BeamMP-Server. Mods, Spieler, Map, Wetter und Einstellungen verwaltest du im Browser, in der Desktop-App oder am Handy. Läuft allein oder neben Pterodactyl.

[English](README.md) · **Deutsch**

![Cockpit](docs/cockpit.webp)

## Installieren

Für einen neuen Server brauchst du einen kostenlosen AuthKey von [keymaster.beammp.com](https://keymaster.beammp.com).

**Linux** (Debian ab 12, Ubuntu ab 22.04)

```sh
curl -fsSL https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.sh | sudo sh
```

Der Installer zeigt einen Link. Öffne ihn und folge der Einrichtung.

**Windows 10 und 11**

Lade den [Installer](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-windows-setup.exe) herunter, starte ihn und wähle **Server auf diesem PC betreiben**. Adminrechte brauchst du nicht. Windows warnt beim ersten Mal, weil die App nicht signiert ist: **Weitere Informationen → Trotzdem ausführen**. Mit PowerShell kommt die Warnung meistens nicht:

```powershell
irm https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.ps1 | iex
```

**Docker**

```sh
curl -fsSLO https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/deploy/compose.yml
docker compose up -d
docker compose logs   # zeigt den Link zur Einrichtung
```

**Pterodactyl:** siehe [Anleitung](docs/pterodactyl.de.md).

Freunde außerhalb deines Heimnetzes kommen nur rein, wenn Port 30814 (TCP und UDP) offen ist. Klappt das nicht, hilft [Zu Hause hosten](docs/hosting.de.md).

## Apps

| System | Download |
|---|---|
| Windows 10 und 11 | [Installer](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-windows-setup.exe) · [Portabel](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-windows-amd64.exe) |
| Android ab 11 | [APK](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-android.apk) |
| Debian, Ubuntu, Mint | [.deb](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-amd64.deb) · [ARM](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-arm64.deb) |
| Fedora | [.rpm](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-amd64.rpm) · [ARM](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-arm64.rpm) |
| Anderes Linux | [Einzelne Datei](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-amd64) (braucht WebKitGTK 4.1) |

Beim ersten Start gibst du die Adresse deines BeamServ-UI ein, also dieselbe wie im Browser. Unter Windows und Linux kann die App die Server stattdessen auch selbst betreiben.

## Funktionen

- **Cockpit:** starten, stoppen, neu starten, sehen wer online ist, Nachricht an alle, Renn-Countdown
- **Mods:** `.zip`, `.rar` und `.7z` hochladen, auch Pakete mit mehreren Mods. Sie sind ohne Neustart live. Neue Mods kommen auf Wunsch von selbst aus OneDrive, Google Drive, Dropbox, Nextcloud, WebDAV, einem Netzlaufwerk oder einem Ordner
- **Spieler:** Whitelist, Kick, Bann, Stummschalten, Gruppen und Level
- **Map, Uhrzeit und Wetter**, Schwerkraft, Autos pro Spieler, gesperrte Autos und Teile
- **Statistik:** Spieler, Spielzeit, Autos, Maps, Prozessor und Speicher als Graphen, bis zu 400 Tage zurück
- **Suche** nach Spielern, Mods, Maps und Einstellungen, auch mit `Strg+K`
- **Benachrichtigungen** per E-Mail, Discord, Telegram, ntfy oder Webhook
- **Konten** mit Rechten pro Server und einem Protokoll, wer was gemacht hat
- **Mehrere Server** an einem Ort, Pterodactyl und eigene gemischt, auch auf [anderen Rechnern](docs/configuration.md#game-servers-on-other-machines) (Englisch)
- **Updates** mit einem Klick, oder von selbst, während niemand spielt
- **Sprachen:** Deutsch, Englisch, Spanisch, Französisch, Italienisch, Polnisch, Portugiesisch, Russisch

<p>
  <img src="docs/mods.webp" alt="Mods" width="49%">
  <img src="docs/map.webp" alt="Map" width="49%">
</p>
<p>
  <img src="docs/stats.webp" alt="Statistik" width="49%">
  <img src="docs/sky.webp" alt="Uhrzeit und Wetter" width="49%">
</p>
<p>
  <img src="docs/phone.webp" alt="Cockpit am Handy" width="32%">
  <img src="docs/phone-mods.webp" alt="Mods am Handy" width="32%">
  <img src="docs/phone-stats.webp" alt="Statistik am Handy" width="32%">
</p>

## Updates

BeamServ-UI sucht einmal am Tag nach neuen Versionen. Unter **Server → Website** stellst du ein, ob es sie selbst installiert, nur Bescheid sagt oder gar nicht sucht. Einstellungen, Konten und Mods bleiben erhalten.

| Installiert mit | Update |
|---|---|
| Linux-Installer | auf der Website, oder den Installer nochmal ausführen |
| Docker | auf der Website. `docker compose pull && docker compose up -d` erneuert das ganze Image |
| Windows-App | Knopf neben den Fensterknöpfen |
| .deb, .rpm | derselbe Knopf, Linux fragt nach deinem Passwort |
| Android-App | die App bietet es an, Android fragt vor dem Installieren |

## Mehr

- [Pterodactyl](docs/pterodactyl.de.md)
- [Zu Hause hosten](docs/hosting.de.md): localhost, Heimnetz, Portfreigabe, CGNAT, HTTPS
- [Einstellungen](docs/configuration.md) (Englisch): Installer-Optionen, Umgebungsvariablen, Datenordner
- [Mitentwickeln](docs/development.md) (Englisch)
- Fehler und Ideen: [Issues](https://github.com/therealmaxo/BeamServ-UI/issues). Sicherheitslücken: [SECURITY.md](SECURITY.md)

Teile nur Mods, die du teilen darfst. Jeder, der deinem Server beitritt, lädt sie herunter.

## Lizenz

[GPL-3.0](LICENSE). Icons: [Lucide](ui/static/vendor/LUCIDE-LICENSE.txt) (ISC). Schriften: [Saira](ui/static/vendor/SAIRA-LICENSE.txt) und [Exo 2](ui/static/vendor/EXO2-LICENSE.txt) (OFL). [Go-Bibliotheken](ui/static/vendor/GO-LICENSES.txt).

Bilder von Maps und Mods fallen nicht unter die GPL, siehe [Bildrechte](LICENSE-PICTURES.md) (Englisch).

Ein Community-Projekt, nicht verbunden mit BeamNG GmbH, BeamMP, Pterodactyl oder den Autoren von Cobalt Essentials.
