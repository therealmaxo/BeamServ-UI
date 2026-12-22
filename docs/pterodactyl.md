# Pterodactyl

**English** · [Deutsch](pterodactyl.de.md)

BeamServ-UI can manage a BeamMP server that already runs in your Pterodactyl panel. The panel still starts and stops it. BeamServ-UI talks to it through the panel API and writes mods directly into the server folder.

## What you need

- **The same machine as Wings**, the node the game server runs on. BeamServ-UI needs the server folder, usually `/var/lib/pterodactyl/volumes/<server ID>`. A mounted folder (NFS, SMB) works as well.
- **A client API key:** in the panel, click your account at the top right, open **API Credentials** and create a key. It starts with `ptlc_`. The key can do what your account can do. Safest is a panel user of its own, added to the server as a subuser with the rights *console*, *start*, *stop*, *restart* and *files* (read and edit).

## Install

**Linux**, on the Wings machine:

```sh
curl -fsSL https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.sh | sudo sh -s -- --user pterodactyl
```

`--user pterodactyl` runs BeamServ-UI as the user that owns the server folders, so it may write mods there.

**Docker:** take [compose.yml](../deploy/compose.yml) and change three things:

```yaml
    ports:
      - "3010:3010"   # remove the game ports, the panel handles them
    volumes:
      - data:/data
      - /var/lib/pterodactyl/volumes/<server ID>:/var/lib/pterodactyl/volumes/<server ID>
    user: "988:988"   # owner of the folder: stat -c %u:%g /var/lib/pterodactyl/volumes/<server ID>
```

With the same path inside the container, BeamServ-UI finds the folder by itself.

## Setup

1. Open the link that the installer or `docker compose logs` shows.
2. Choose **Pterodactyl**.
3. Enter the address of the panel and the API key, then pick the server.
4. BeamServ-UI looks for the folder by the server ID. If it finds nothing, choose it with the folder button. The long server ID is shown in the panel under **Settings → Debug Information**.
5. Optional: let your panel accounts sign in. This needs a database user that may only read, see [Settings](configuration.md#panel-accounts).

Cobalt Essentials and its interface (CEI) are installed if they are missing.

## Problems

| Problem | Fix |
|---|---|
| Folder not found or no permission | Install with `--user pterodactyl`, or with Docker set `user:` to the owner of the folder |
| Key rejected | Take a client key (`ptlc_…`), not an application key (`ptla_…`) |
| Panel unreachable from Docker | Use an address the container can reach. If the panel answers to another name internally, set `PANEL_HOST` |
| Panel accounts cannot sign in | Accounts with two-factor authentication are not supported yet |
