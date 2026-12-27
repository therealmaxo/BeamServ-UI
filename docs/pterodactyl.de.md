# Pterodactyl

[English](pterodactyl.md) · **Deutsch**

BeamServ-UI kann einen BeamMP-Server verwalten, der schon in deinem Pterodactyl-Panel läuft. Gestartet und gestoppt wird er weiter vom Panel. BeamServ-UI spricht über die Panel-API mit ihm und schreibt Mods direkt in seinen Ordner. Getestet mit Panel 1.12 und 2.0.

## Was du brauchst

- **Zugriff auf den Ordner des Servers**, meistens `/var/lib/pterodactyl/volumes/<Server-ID>`. Installiere BeamServ-UI auf der Maschine mit Wings, oder dort nur den [kleinen Dienst](configuration.md#game-servers-on-other-machines) (Englisch), wenn die Website woanders läuft. Ein eingebundener Ordner (NFS, SMB) geht auch.
- **Einen Client-API-Key:** Im Panel oben rechts auf dein Konto klicken, **API Credentials** öffnen und einen Key anlegen. Er beginnt mit `ptlc_`. Der Key darf alles, was dein Konto darf. Am sichersten ist ein eigener Panel-Benutzer, der nur als Subuser am Server hängt, mit den Rechten *Konsole*, *Start*, *Stop*, *Neustart* und *Dateien* (lesen und bearbeiten).

## Installieren

**Linux**, auf der Wings-Maschine:

```sh
curl -fsSL https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.sh | sudo sh
```

Der Installer findet Wings von selbst. BeamServ-UI läuft dann als der Benutzer, dem die Server-Ordner gehören, und darf den Ordner darüber öffnen, was anfangs nur root kann.

**Docker:** Nimm die [compose.yml](../deploy/compose.yml) und ändere drei Stellen:

```yaml
    ports:
      - "3010:3010"   # die Spiel-Ports raus, die regelt das Panel
    volumes:
      - data:/data
      - /var/lib/pterodactyl/volumes:/var/lib/pterodactyl/volumes
    user: "988:988"   # Besitzer des Ordners: stat -c %u:%g /var/lib/pterodactyl/volumes/<Server-ID>
```

Mit demselben Pfad im Container findet BeamServ-UI die Ordner von selbst. Soll es nur einen Server sehen, binde nur dessen Ordner ein.

## Einrichten

1. Öffne den Link, den der Installer oder `docker compose logs` zeigt.
2. Wähle **Pterodactyl**.
3. Adresse des Panels und API-Key eingeben, dann den Server auswählen. Die Liste zeigt alle Server, die der Key sieht, bei Panel-Admins die von allen.
4. BeamServ-UI sucht den Ordner anhand der Server-ID. Findet es nichts, sagt es den Grund, zum Beispiel weil der Server auf einem anderen Rechner läuft. Du kannst den Ordner auch selbst auswählen. Die lange Server-ID steht im Panel unter **Settings → Debug Information**.
5. Optional: Panel-Konten anmelden lassen. Dafür braucht es einen Datenbank-Benutzer, der nur lesen darf, siehe [Einstellungen](configuration.md#panel-accounts) (Englisch).

Cobalt Essentials und seine Oberfläche (CEI) werden installiert, falls sie fehlen.

## Probleme

| Problem | Lösung |
|---|---|
| Ein Server fehlt in der Liste | Der Panel-Benutzer hat keinen Zugriff. Trag ihn am Server als Subuser ein |
| Ordner nicht gefunden oder keine Berechtigung | Den Installer nochmal ausführen, oder bei Docker `user:` auf den Besitzer des Ordners setzen. Sperrt Wings den Ordner darüber, zeigt die Einrichtung die Befehle, die ihn öffnen |
| Key abgelehnt | Einen Client-Key (`ptlc_…`) nehmen, keinen Application-Key (`ptla_…`) |
| Panel aus Docker nicht erreichbar | Eine Adresse nehmen, die der Container erreicht. Hört das Panel intern auf einen anderen Namen, `PANEL_HOST` setzen |
| Panel-Konten kommen nicht rein | Konten mit Zwei-Faktor-Anmeldung gehen noch nicht |
