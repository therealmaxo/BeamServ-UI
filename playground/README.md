# Playground

Here you can try out all of BeamServ-UI without a real server, mailbox or account. Panel, mail server, Discord, Telegram, ntfy, all clouds and the players are imitated. BeamServ-UI itself is the real one.

## Start

You need Docker. In the main folder of the project:

```sh
docker compose -f playground/compose.yml up -d --build
```

Then open `http://ADDRESS:3020`, on the same computer `http://localhost:3020`. The first start takes a few minutes, as everything gets built.

| Port | What you find there |
|---|---|
| 3020 | the start page: values to copy, buttons that make something happen, the inbox and a checklist |
| 3021 | an empty BeamServ-UI, as it is right after the installation |
| 3022 | a demo with two servers, mods, players and accounts. Sign in as `owner` |

**Every password is `playground`.** So never open these ports to the internet.

## What you can do

- **Setup:** play through it with a new server or with the Pterodactyl panel. All the values are on the start page. A click takes you back to the beginning
- **Notifications:** send a test in every way. Whatever BeamServ-UI sends arrives in the inbox on the start page
- **Clouds:** connect each kind and put example files into it, also broken ones
- **Trouble:** let the server crash, the cloud disappear, or somebody guess passwords
- **Updates:** a version 99.0.0 that can be installed
- **Apps:** download them on the start page and connect them to the demo. This needs builds in `dist`: run `deploy/build.sh 1.0.0` before the start

## Differences to the real thing

- The game servers are real BeamMP servers, but BeamMP cannot be reached from here. They are not in the server list, and you cannot join them with the game.
- The players are made up by a script. They join, leave and can be kicked, but they do not drive.
- Some downloads are real: the first setup fetches the BeamMP server, Cobalt Essentials and CEI from GitHub and keeps them for later.

## Stop

```sh
docker compose -f playground/compose.yml down        # keeps everything
docker compose -f playground/compose.yml down -v     # also deletes the data of the playground
```
