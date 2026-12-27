# Pterodactyl

**English** · [Deutsch](pterodactyl.de.md)

BeamServ-UI can manage a BeamMP server that already runs in your Pterodactyl panel. The panel still starts and stops it. BeamServ-UI talks to it through the panel API and writes mods directly into the server folder. Tested with panel 1.12 and 2.0.

## What you need

- **Access to the server folder**, usually `/var/lib/pterodactyl/volumes/<server ID>`. Install BeamServ-UI on the machine with Wings, or only its [small service](configuration.md#game-servers-on-other-machines) if the website runs elsewhere. A mounted folder (NFS, SMB) works as well.
- **A client API key:** in the panel, click your account at the top right, open **API Credentials** and create a key. It starts with `ptlc_`. The key can do what your account can do. Safest is a panel user of its own, added to the server as a subuser with the rights *console*, *start*, *stop*, *restart* and *files* (read and edit).

## Install

**Linux**, on the Wings machine:

```sh
curl -fsSL https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.sh | sudo sh
```

The installer finds Wings by itself. It runs BeamServ-UI as the user that owns the server folders and lets that user open the folder above them, which only root may do at first.

**Docker:** take [compose.yml](../deploy/compose.yml) and change three things:

```yaml
    ports:
      - "3010:3010"   # remove the game ports, the panel handles them
    volumes:
      - data:/data
      - /var/lib/pterodactyl/volumes:/var/lib/pterodactyl/volumes
    user: "988:988"   # owner of the folder: stat -c %u:%g /var/lib/pterodactyl/volumes/<server ID>
```

With the same path inside the container, BeamServ-UI finds the folders by itself. To let it see only one server, mount just the folder of that server.

## Setup

1. Open the link that the installer or `docker compose logs` shows.
2. Choose **Pterodactyl**.
3. Enter the address of the panel and the API key, then pick the server. The list shows every server the key can see, for panel admins those of everybody.
4. BeamServ-UI looks for the folder by the server ID. If it finds nothing, it says why, for example because the server runs on another machine. You can also choose the folder yourself. The long server ID is shown in the panel under **Settings → Debug Information**.
5. Optional: let your panel accounts sign in. This needs a database user that may only read, see [Settings](configuration.md#panel-accounts).

Cobalt Essentials and its interface (CEI) are installed if they are missing.

## Problems

| Problem | Fix |
|---|---|
| A server is missing in the list | Its panel user has no access. Add it to the server as a subuser |
| Folder not found or no permission | Run the installer again, or with Docker set `user:` to the owner of the folder. If Wings locks the folder above, the setup shows the commands that open it |
| Key rejected | Take a client key (`ptlc_…`), not an application key (`ptla_…`) |
| Panel unreachable from Docker | Use an address the container can reach. If the panel answers to another name internally, set `PANEL_HOST` |
| Panel accounts cannot sign in | Accounts with two-factor authentication are not supported yet |
