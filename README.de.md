# BeamServ-UI

Web-Oberfläche für BeamNG.drive-Multiplayer-Server (BeamMP). Ein kleines Programm, ohne Datenbankserver, ohne Python, ohne Node.

[English](README.md) · **Deutsch**

![Cockpit](docs/cockpit.webp)

- **Cockpit:** Server starten, stoppen und neu starten, sehen wer da ist, Nachricht an alle, Countdown für Rennen
- **Mehrere Server:** alle an einem Ort verwalten und oben umschalten. Server in einem Pterodactyl-Panel und Server, die BeamServ-UI selbst betreibt, lassen sich mischen
- **Mods:** `.zip`, `.rar` und `.7z` hochladen, auch Sammelarchive mit mehreren Mods. BeamServ-UI entpackt und prüft sie und schaltet sie ohne Neustart frei. Herunterladen, Löschen und Wiederherstellen gehen auch
- **Cloud und Netzlaufwerke:** holt neue Mods von selbst aus OneDrive, Google Drive, Dropbox, Nextcloud, WebDAV, einem Netzlaufwerk (SMB) oder einem lokalen Ordner
- **Spieler:** Whitelist, Kick, Bann, Stummschalten, Gruppen und Level
- **Himmel und Regeln:** Tageszeit, Wetter, Schwerkraft, Autos pro Spieler, gesperrte Autos und Teile
- **Benachrichtigungen:** per E-Mail (auch über deinen eigenen Mailserver), Discord, Telegram, ntfy oder Webhook, zum Beispiel wenn der Server offline geht
- **Konten:** ein Login pro Person mit einzelnen Rechten für jeden Server, dazu ein Protokoll, wer was gemacht hat
- **Updates:** BeamServ-UI kann sich selbst aktualisieren, während niemand spielt
- **Apps:** ein Programm für Windows und Linux und eine App für Android, zusätzlich zum Browser
- **Geräte:** sehen, wo du angemeldet bist, und einzelne Geräte abmelden

Neben jeder Option, die eine Erklärung braucht, sitzt ein Info-Knopf. Die Oberfläche gibt es auf Deutsch, Englisch, Spanisch, Französisch, Italienisch, Polnisch, brasilianischem Portugiesisch und Russisch. Die Sprache wählst du schon beim Anmelden. Nur Deutsch und Englisch haben Menschen geprüft, Korrekturen für die anderen sind also sehr willkommen.

![Mods](docs/mods.webp)

![Auf dem Handy](docs/phone.webp)

## Installieren

Es gibt zwei Teile. **BeamServ-UI** läuft beim Spielserver und stellt die Website bereit. Die **Apps** sind freiwillig: Sie öffnen diese Website in einem eigenen Fenster, und auf einem PC können sie die Server auch selbst betreiben.

| Du willst | Nimm |
|---|---|
| Server auf deinem Windows-PC betreiben | die [Windows-App](#windows-10-und-11) |
| Server auf einem Linux-Rechner oder gemieteten Server betreiben | den [Linux-Installer](#linux-debian-ab-12-ubuntu-ab-2204) oder [Docker](#docker) |
| dich nur mit einem Server verbinden, der schon BeamServ-UI hat | einen Browser oder eine der [Apps](#apps) |

Für einen neuen Server brauchst du einen AuthKey von BeamMP. Den gibt es kostenlos auf [keymaster.beammp.com](https://keymaster.beammp.com).

### Linux (Debian ab 12, Ubuntu ab 22.04)

```sh
curl -fsSL https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.sh | sudo sh
```

Am Ende steht ein Link. Den öffnest du im Browser und folgst den Schritten.

### Windows 10 und 11

Lade den **[Installer](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-windows-setup.exe)** herunter und öffne ihn. Er braucht keine Admin-Rechte.

Windows warnt beim ersten Mal, weil das Programm keine bezahlte Signatur hat: **Weitere Informationen → Trotzdem ausführen**. Meist kommt diese Warnung nicht, wenn du stattdessen die PowerShell nimmst:

```powershell
irm https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.ps1 | iex
```

Wähle dann **Server auf diesem PC betreiben**. Die App lädt den offiziellen BeamMP-Server für Windows und lässt ihn im Hintergrund laufen, ohne virtuelle Maschine und ohne Docker. Gut zu wissen:

- Die Server laufen, solange das Fenster offen ist.
- Windows fragt eventuell, ob das Programm durch die Firewall darf. Erlaube es.
- Freunde außerhalb deines Heimnetzes kommen nur rein, wenn dein Router Port 30814 (TCP und UDP) an diesen PC weiterleitet.

Es gibt auch eine [portable .exe](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-windows-amd64.exe), die ohne Installation startet. Ohne Fenster, zum Beispiel als Dienst, nimmst du [beamserv-ui-windows-amd64.exe](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-windows-amd64.exe).

### Docker

```sh
curl -fsSLO https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/deploy/compose.yml
docker compose up -d
docker compose logs
```

Im Log steht der Link zur Einrichtung. Ersetze darin die Adresse durch die deines Rechners.

### Apps

| System | Download |
|---|---|
| Windows 10 und 11 | [Installer](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-windows-setup.exe) · [portable .exe](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-windows-amd64.exe) |
| Debian ab 12, Ubuntu ab 22.04, Mint | [.deb](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-amd64.deb) · [.deb für ARM](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-arm64.deb) |
| Fedora | [.rpm](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-amd64.rpm) · [.rpm für ARM](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-arm64.rpm) |
| Andere Linux-Systeme | [einzelne Datei](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-linux-amd64), braucht WebKitGTK 4.1 |
| Android ab 11 | [.apk](https://github.com/therealmaxo/BeamServ-UI/releases/latest/download/beamserv-ui-app-android.apk) |

Beim ersten Start gibst du die Adresse ein, die du auch im Browser benutzt. Unter Windows und Linux kann die App stattdessen Server auf diesem PC betreiben.

**Android** fragt einmal, ob dein Browser Apps installieren darf.

Die Apps fragen einmal am Tag bei GitHub nach, ob es eine neuere Version gibt. Unter Windows und bei der einzelnen Datei für Linux installiert sie ein Knopf neben den Fensterknöpfen. Unter Android bietet die App den Download an, und du installierst die neue .apk über die alte.

### Eine bestimmte Version

Alle Versionen stehen unter [Releases](https://github.com/therealmaxo/BeamServ-UI/releases).

```sh
curl -fsSL https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.sh | sudo sh -s -- --version 1.0.0
```

Weitere Optionen: `--port 8080`, `--user NAME`, `--uninstall`. Wie du unter Windows eine Version angibst, steht oben in [install.ps1](install.ps1).

## Einrichten

Die Einrichtung fragt, wie dein Server läuft:

| | Neuer Server | Pterodactyl |
|---|---|---|
| Für wen | Du hast noch keinen Server | Dein Server läuft schon in einem Pterodactyl-Panel |
| BeamMP-Server | lädt und startet BeamServ-UI | bleibt im Panel |
| Du brauchst | einen AuthKey | einen Client-API-Schlüssel (`ptlc_…`) und Zugriff auf den Serverordner |
| Anmelden | mit Konten in BeamServ-UI | genauso, auf Wunsch auch mit Panel-Konten |

Beide Wege installieren [Cobalt Essentials](https://github.com/prestonelam2003/CobaltEssentials) und das Cobalt Essentials Interface (CEI), falls sie fehlen. Sie kommen aus den offiziellen Releases und werden gegen eine feste Prüfsumme geprüft.

**Pterodactyl:** BeamServ-UI schreibt Mods direkt in den Serverordner. Es muss also auf demselben Rechner laufen oder den Ordner eingehängt haben. Meist ist das `/var/lib/pterodactyl/volumes/<Server-ID>`. Installiere mit dem Benutzer, dem er gehört: `--user pterodactyl`.

### Ports

| Port | Wofür |
|---|---|
| 3010 TCP | die Website |
| 30814 TCP und UDP | das Spiel, muss aus dem Internet erreichbar sein. Jeder weitere Server hat einen eigenen Port |

### Weitere Server

Klicke oben auf den Servernamen und dann auf **Server hinzufügen**. Mit Docker trägst du den Port jedes weiteren Spielservers auch in der `compose.yml` ein.

## Aus dem Internet erreichbar machen

Gib Port 3010 nicht direkt ins Internet frei, denn die Verbindung ist nicht verschlüsselt. Nimm eine Domain und einen Reverse Proxy mit HTTPS:

1. Die Domain muss auf deinen Reverse Proxy zeigen.
2. Leite sie auf Port 3010 weiter. Der Proxy muss WebSockets und Anfragen ab 10 MB erlauben, denn Mods werden in Stücken von 8 MB hochgeladen.
   - **Caddy** macht alles von selbst:
     ```
     beam.example.com {
         reverse_proxy 127.0.0.1:3010
     }
     ```
   - **Nginx Proxy Manager:** Lege einen Proxy Host mit Schema `http` und Port `3010` an und schalte **Websockets Support** ein. Fordere dann unter **SSL** ein Zertifikat an und schalte **Force SSL** ein.
3. Setze `ORIGIN` auf die Adresse, zum Beispiel `https://beam.example.com`. BeamServ-UI nimmt dann nur noch Anfragen von dieser Adresse an und schickt seine Cookies nur über HTTPS.
   - **Docker:** in der `compose.yml`
   - **Linux:** `sudo systemctl edit beamserv-ui`, dort die zwei Zeilen `[Service]` und `Environment=ORIGIN=https://beam.example.com` eintragen und mit `sudo systemctl restart beamserv-ui` neu starten
4. Lass Port 3010 im Router und in der Firewall geschlossen.

## Anmeldung und Geräte

**Angemeldet bleiben** auf der Anmeldeseite legt fest, wie lange ein Gerät angemeldet bleibt: 30 Tage nach deinem letzten Besuch oder nur, bis du den Browser schließt. Später änderst du das unter **Profil → Geräte**. Dort siehst du auch alle Geräte, die mit deinem Konto angemeldet sind, und kannst jedes einzeln abmelden.

## Updates

BeamServ-UI schaut einmal am Tag nach neuen Versionen. Unter **Server → Website** stellst du ein, ob es sie selbst installiert, während niemand spielt, dir nur Bescheid gibt oder gar nicht nachschaut.

| Installiert mit | Update |
|---|---|
| Linux-Installer | auf der Website, oder den Installer noch einmal starten |
| App für Windows | in der App, oder den Installer noch einmal starten |
| .deb, .rpm | das neue Paket herunterladen und installieren |
| Docker | `docker compose pull && docker compose up -d` |

Jeder Download wird mit seiner Prüfsumme verglichen. Einstellungen, Konten und Mods bleiben. Server in einem Pterodactyl-Panel laufen beim Update weiter. Server, die BeamServ-UI selbst betreibt, starten neu.

Ein Update über die Website hebt das bisherige Programm als `beamserv-ui.old` neben dem neuen auf. Um zurückzugehen, stoppst du BeamServ-UI und benennst diese Datei um.

## Gut zu wissen

- **Große Downloads legen deinen Router lahm?** Stelle unter Server → Website → Download-Tempo eine Grenze ein. Sie gilt für alle Downloads zusammen und wirkt sofort. Abgebrochene Downloads lassen sich fortsetzen.
- **Passwort vergessen:** `sudo -u beamserv beamserv-ui --data /var/lib/beamserv-ui passwd NAME`
- **Logs unter Linux:** `journalctl -u beamserv-ui`
- **Deine Daten** liegen in `/var/lib/beamserv-ui`, unter Windows in `%LOCALAPPDATA%\BeamServ-UI\data`.
- **OneDrive** braucht nur den Freigabe-Link und kein Microsoft-Konto. Microsoft dokumentiert diesen Weg nicht offiziell, er kann also irgendwann ausfallen.
- **In der Cloud gelöscht?** Der Mod bleibt auf dem Server, bis du ihn auf der Website löschst.
- **Neu und wenig getestet:** die Apps, Google Drive, Dropbox und Nextcloud. Bitte [melde](https://github.com/therealmaxo/BeamServ-UI/issues), was nicht klappt.
- **Teile nur Mods, die du weitergeben darfst.** Jeder, der auf deinen Server geht, lädt sie herunter.

## Einstellungen

Alles geht über die Website. Für automatische Installationen gibt es Umgebungsvariablen. Sie haben Vorrang vor `config.json`. Die Liste und die Rechte für die Panel-Datenbank stehen in der [englischen Fassung](README.md#configuration).

Panel-Konten mit Zwei-Faktor-Anmeldung können sich noch nicht anmelden.

## Mitentwickeln

In der **[Spielwiese](playground/README.md)** ist alles um BeamServ-UI herum nachgemacht: Panel, Postfach, Discord, Clouds und Spieler. Dort probierst du alles aus, ohne echten Server und ohne echte Konten.

Aufbau des Codes, Tests und weitere Sprachen: siehe [Development](README.md#development). Sicherheitslücke gefunden? Siehe [SECURITY.md](SECURITY.md).

## Lizenz

BeamServ-UI steht unter der [GPL-3.0](LICENSE). Symbole: [Lucide](ui/static/vendor/LUCIDE-LICENSE.txt) (ISC). Schrift: [Saira](ui/static/vendor/SAIRA-LICENSE.txt) und [Exo 2](ui/static/vendor/EXO2-LICENSE.txt) (OFL).

Das ist ein Community-Projekt. Es gehört nicht zu BeamNG GmbH, BeamMP, Pterodactyl oder den Autoren von Cobalt Essentials und CEI.
