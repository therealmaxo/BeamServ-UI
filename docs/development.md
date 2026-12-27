# Development

Go 1.26 or newer is all you need. The interface is plain JavaScript and CSS without a build step.

```sh
go run ./cmd/beamserv-ui --data data   # then open http://localhost:3010
go test ./...
node ui/check.mjs                      # finds missing translations and icons
deploy/build.sh 1.1.0                  # builds all programs, packages and apps into dist
```

| Folder | Contents |
|---|---|
| `cmd/beamserv-ui` | the program without a window and its commands |
| `cmd/beamserv-ui-app` | the app for Windows and Linux |
| `android` | the app for Android, built without Gradle |
| `internal/program` | what both programs share: start, stop, restart |
| `internal/web` | website and API. `web.go` lists all routes and the right each one needs |
| `internal/servers` | all managed servers and what BeamServ-UI does for each |
| `internal/game` | talks to one game server. Both kinds implement `game.Server` |
| `internal/mods` | unpacks, checks and activates mods |
| `internal/source` | places mods come from. Each one implements `source.Source` |
| `internal/notify` | ways to send notifications. Each one implements `sender` |
| `internal/auth`, `internal/store` | accounts, rights and databases |
| `internal/update` | looks for new versions and installs them |
| `bridge` | Cobalt extension that connects to the running game server |
| `ui/static` | the interface: `pages`, the `shell` around them, `setup`, `start` for the first page of the apps, shared parts in `lib` |
| `deploy` | packages, Docker and the release build |

A new source or kind of notification is one file that describes its fields and registers itself. The interface builds the form from that description.

English texts are written directly in the code and are the keys for translations. For another language, copy `ui/static/lang/de.json`, translate it and add it to `LANGUAGES` in `ui/static/lib/i18n.js`. Languages with more than two plural forms also have `plurals`, see `pl.json`.

Pictures of maps lie in `ui/static/maps`, named after the map: `italy.webp`, 1200 × 750. See [Rights to pictures](../LICENSE-PICTURES.md).

After a change of `go.mod`, run `deploy/licenses.sh`. It collects the licenses of all Go libraries.

A tag such as `v1.1.1` makes GitHub build and publish a release.
