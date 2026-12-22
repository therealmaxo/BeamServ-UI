# Pterodactyl

[English](pterodactyl.md) · **Deutsch**

BeamServ-UI kann einen BeamMP-Server verwalten, der schon in deinem Pterodactyl-Panel läuft. Gestartet und gestoppt wird er weiter vom Panel. BeamServ-UI spricht über die Panel-API mit ihm und schreibt Mods direkt in seinen Ordner.

## Was du brauchst

- **Dieselbe Maschine wie Wings**, also die Node, auf der der Spielserver läuft. BeamServ-UI braucht den Ordner des Servers, meistens `/var/lib/pterodactyl/volumes/<Server-ID>`. Ein eingebundener Ordner (NFS, SMB) geht auch.
- **Einen Client-API-Key:** Im Panel oben rechts auf dein Konto klicken, **API Credentials** öffnen und einen Key anlegen. Er beginnt mit `ptlc_`. Der Key darf alles, was dein Konto darf. Am sichersten ist ein eigener Panel-Benutzer, der nur als Subuser am Server hängt, mit den Rechten *Konsole*, *Start*, *Stop*, *Neustart* und *Dateien* (lesen und bearbeiten).

## Installieren

**Linux**, auf der Wings-Maschine:

```sh
curl -fsSL https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.sh | sudo sh -s -- --user pterodactyl
```

Mit `--user pterodactyl` läuft BeamServ-UI als der Benutzer, dem die Server-Ordner gehören, und darf dort Mods ablegen.

**Docker:** Nimm die [compose.yml](../deploy/compose.yml) und ändere drei Stellen:

```yaml
    ports:
      - "3010:3010"   # die Spiel-Ports raus, die regelt das Panel
    volumes:
      - data:/data
      - /var/lib/pterodactyl/volumes/<Server-ID>:/var/lib/pterodactyl/volumes/<Server-ID>
    user: "988:988"   # Besitzer des Ordners: stat -c %u:%g /var/lib/pterodactyl/volumes/<Server-ID>
```

Mit demselben Pfad im Container findet BeamServ-UI den Ordner von selbst.

## Einrichten

1. Öffne den Link, den der Installer oder `docker compose logs` zeigt.
2. Wähle **Pterodactyl**.
3. Adresse des Panels und API-Key eingeben, dann den Server auswählen.
4. BeamServ-UI sucht den Ordner anhand der Server-ID. Findet es nichts, wählst du ihn mit dem Ordner-Knopf aus. Die lange Server-ID steht im Panel unter **Settings → Debug Information**.
5. Optional: Panel-Konten anmelden lassen. Dafür braucht es einen Datenbank-Benutzer, der nur lesen darf, siehe [Einstellungen](configuration.md#panel-accounts) (Englisch).

Cobalt Essentials und seine Oberfläche (CEI) werden installiert, falls sie fehlen.

## Probleme

| Problem | Lösung |
|---|---|
| Ordner nicht gefunden oder keine Berechtigung | Mit `--user pterodactyl` installieren, oder bei Docker `user:` auf den Besitzer des Ordners setzen |
| Key abgelehnt | Einen Client-Key (`ptlc_…`) nehmen, keinen Application-Key (`ptla_…`) |
| Panel aus Docker nicht erreichbar | Eine Adresse nehmen, die der Container erreicht. Hört das Panel intern auf einen anderen Namen, `PANEL_HOST` setzen |
| Panel-Konten kommen nicht rein | Konten mit Zwei-Faktor-Anmeldung gehen noch nicht |
