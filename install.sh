#!/bin/sh
# BeamServ-UI installer for Linux. Run it again to update.
#
#   curl -fsSL https://raw.githubusercontent.com/therealmaxo/BeamServ-UI/main/install.sh | sudo sh
#   curl -fsSL .../install.sh | sudo sh -s -- --version 1.1.0 --port 3010 --user pterodactyl
#   curl -fsSL .../install.sh | sudo sh -s -- --uninstall
#
# On another machine with game servers, --node installs only the small service for the website that you already have.
# --website turns that into a website of its own again.
#
#   curl -fsSL .../install.sh | sudo sh -s -- --node
set -eu

REPO=${BEAMSERV_REPO:-https://github.com/therealmaxo/BeamServ-UI}
BIN=/usr/local/bin/beamserv-ui
DATA=/var/lib/beamserv-ui
UNITS=/etc/systemd/system
UNIT=$UNITS/beamserv-ui.service

# say GERMAN ENGLISH
say() { case "${LC_ALL:-${LANG:-}}" in de*) echo "$1" ;; *) echo "$2" ;; esac; }
fail() { say "Fehler: $1" "Error: $2" >&2; exit 1; }
have() { command -v "$1" >/dev/null 2>&1; }

fetch() { # URL FILE
	if have curl; then
		curl -fsSL --retry 3 -o "$2" "$1"
	elif have wget; then
		wget -q -O "$2" "$1"
	else
		fail "curl oder wget fehlt" "curl or wget is missing"
	fi
}

read_options() {
	version='' port='' user='' remove='' role=''
	while [ $# -gt 0 ]; do
		case $1 in
		--uninstall) remove=1; shift; continue ;;
		--node) role=node; shift; continue ;;
		--website) role=website; shift; continue ;;
		--version | --port | --user) [ $# -ge 2 ] || fail "$1 braucht einen Wert" "$1 needs a value" ;;
		*) fail "unbekannte Option $1" "unknown option $1" ;;
		esac
		case $1 in
		--version) version=${2#v} ;;
		--port) port=$2 ;;
		--user) user=$2 ;;
		esac
		shift 2
	done
	case $port in *[!0-9]*) fail "ungültiger Port" "invalid port" ;; esac

	# An existing installation keeps its values unless they are given again
	if [ -f "$UNIT" ]; then
		before=website
		! grep -q '^ExecStart=.* node$' "$UNIT" || before=node
		role=${role:-$before}
		[ -n "$user" ] || user=$(sed -n 's/^User=//p' "$UNIT")
		[ -n "$port" ] || [ "$role" != "$before" ] || port=$(sed -n 's/^Environment=LISTEN=://p' "$UNIT")
	fi
	role=${role:-website}
	if [ "$role" = node ]; then port=${port:-3011}; else port=${port:-3010}; fi
	find_wings
	# The folders of game servers belong to the user of Wings, so nobody else can put mods there
	user=${user:-${wings_user:-beamserv}}
}

# Looks for the game servers of Pterodactyl or Pelican on this machine.
find_wings() {
	wings_user='' volumes=''
	for config in /etc/pterodactyl/config.yml /etc/pelican/config.yml; do
		[ -f "$config" ] || continue
		volumes=$(sed -n "s/^  data: *['\"]\{0,1\}\(\/[^'\"]*\).*/\1/p" "$config" | head -n 1)
		wings_user=$(sed -n "s/^  username: *['\"]\{0,1\}\([^'\"]*\).*/\1/p" "$config" | head -n 1)
	done
	for dir in /var/lib/pterodactyl/volumes /var/lib/pelican/volumes; do
		[ -n "$volumes" ] || [ ! -d "$dir" ] || volumes=$dir
	done
	if [ -z "$volumes" ] || [ ! -d "$volumes" ]; then
		wings_user='' volumes=''
		return
	fi
	if [ -z "$wings_user" ]; then # whoever owns the first server
		first=$(find "$volumes" -mindepth 1 -maxdepth 1 -type d -name '*-*' | head -n 1)
		[ -z "$first" ] || wings_user=$(stat -c %U "$first")
	fi
	if ! id "$wings_user" >/dev/null 2>&1 || [ "$wings_user" = root ]; then wings_user=''; fi
}

# Wings lets only root into the folder above the game servers. BeamServ-UI has to find them there.
open_volumes() {
	[ -n "$volumes" ] && [ "$user" = "$wings_user" ] || return 0
	locked=''
	dir=$volumes
	while [ "$dir" != / ]; do
		if ! runuser -u "$user" -- test -r "$dir" -a -x "$dir"; then locked="$dir $locked"; fi
		dir=$(dirname "$dir")
	done
	for dir in $locked; do
		chgrp "$(id -gn "$user")" "$dir"
		chmod g+rx "$dir"
	done
	[ -z "$locked" ] || say "Der Benutzer $user darf jetzt $volumes öffnen" "The user $user may open $volumes now"
}

uninstall() {
	systemctl disable --now beamserv-ui beamserv-ui-update.path 2>/dev/null || true
	rm -f "$UNIT" "$UNITS/beamserv-ui-update.path" "$UNITS/beamserv-ui-update.service" "$BIN" "$BIN.old"
	systemctl daemon-reload
	say "Entfernt. Deine Daten liegen noch in $DATA" "Removed. Your data is still in $DATA"
}

# Leaves the checked program in $tmp/beamserv-ui
download() {
	case $(uname -m) in
	x86_64 | amd64) file=beamserv-ui-linux-amd64 ;;
	aarch64 | arm64) file=beamserv-ui-linux-arm64 ;;
	*) fail "für $(uname -m) gibt es kein Programm" "there is no build for $(uname -m)" ;;
	esac
	from=$REPO/releases/latest/download
	[ -z "$version" ] || from=$REPO/releases/download/v$version
	say "Lade BeamServ-UI ..." "Downloading BeamServ-UI ..."
	fetch "$from/$file" "$tmp/beamserv-ui" || fail "Download fehlgeschlagen. Gibt es diese Version?" "download failed. Does this version exist?"
	fetch "$from/SHA256SUMS" "$tmp/SHA256SUMS" || fail "Prüfsummen fehlen" "checksums are missing"
	want=$(awk -v f="$file" '$2 == f { print $1 }' "$tmp/SHA256SUMS")
	got=$(sha256sum "$tmp/beamserv-ui" | cut -d' ' -f1)
	[ -n "$want" ] && [ "$want" = "$got" ] || fail "Prüfsumme stimmt nicht" "checksum mismatch"
}

# The BeamMP server needs Lua 5.3. Without apt, the setup on the website tells you if it is missing.
install_lua() {
	have apt-get || return 0
	! ldconfig -p 2>/dev/null | grep -q 'liblua5.3\.so' || return 0
	say "Installiere liblua5.3-0 ..." "Installing liblua5.3-0 ..."
	if ! { apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends liblua5.3-0 ca-certificates; } >/dev/null 2>&1; then
		say "Hinweis: liblua5.3-0 ließ sich nicht installieren" "Note: could not install liblua5.3-0"
	fi
}

install_program() {
	if ! id "$user" >/dev/null 2>&1; then
		[ "$user" = beamserv ] || fail "den Benutzer $user gibt es nicht" "user $user does not exist"
		useradd --system --home-dir "$DATA" --shell /usr/sbin/nologin beamserv
	fi
	install -d -m 700 -o "$user" -g "$(id -gn "$user")" "$DATA"
	# After a change of the user, everything in it belongs to the new one
	find "$DATA" ! -user "$user" -exec chown -h "$user:$(id -gn "$user")" {} +
	install -m 755 "$tmp/beamserv-ui" "$BIN.new"
	mv -f "$BIN.new" "$BIN"
}

write_units() {
	command=$BIN
	[ "$role" = website ] || command="$BIN node"
	capabilities=''
	[ "$port" -ge 1024 ] || capabilities=CAP_NET_BIND_SERVICE
	cat >"$UNIT" <<EOF
[Unit]
Description=BeamServ-UI
Documentation=$REPO
After=network-online.target
Wants=network-online.target

[Service]
User=$user
Environment=DATA_DIR=$DATA
Environment=LISTEN=:$port
Environment=BEAMSERV_SERVICE=1
ExecStart=$command
Restart=on-failure
RestartSec=3
KillMode=mixed
TimeoutStopSec=30
NoNewPrivileges=yes
AmbientCapabilities=$capabilities
CapabilityBoundingSet=$capabilities
PrivateTmp=yes
ProtectSystem=full
ProtectClock=yes
ProtectHostname=yes
ProtectKernelLogs=yes
ProtectKernelModules=yes
ProtectKernelTunables=yes
ProtectControlGroups=yes
RestrictNamespaces=yes
RestrictRealtime=yes
RestrictSUIDSGID=yes
LockPersonality=yes

[Install]
WantedBy=multi-user.target
EOF

	# The website may not change its own program. It leaves a file, and this unit installs the update as root.
	cat >"$UNITS/beamserv-ui-update.path" <<EOF
[Unit]
Description=Waits until BeamServ-UI asks for an update

[Path]
PathExists=$DATA/update-requested

[Install]
WantedBy=multi-user.target
EOF
	cat >"$UNITS/beamserv-ui-update.service" <<EOF
[Unit]
Description=Updates BeamServ-UI
Documentation=$REPO

[Service]
Type=oneshot
ExecStartPre=/bin/rm -f $DATA/update-requested
ExecStart=/bin/sh -c 'old=\$\$($BIN version); $BIN update || exit 1; [ "\$\$old" = "\$\$($BIN version)" ] || systemctl try-restart beamserv-ui'
EOF
}

start() {
	systemctl daemon-reload
	systemctl enable -q beamserv-ui beamserv-ui-update.path
	systemctl restart beamserv-ui beamserv-ui-update.path
	for _ in 1 2 3 4 5 6 7 8 9 10; do
		sleep 1
		if "$BIN" --data "$DATA" --listen ":$port" healthy 2>/dev/null; then return; fi
	done
	journalctl -u beamserv-ui -n 5 --no-pager -o cat >&2 || true
	fail "der Dienst startet nicht. Mehr dazu: journalctl -u beamserv-ui" "the service does not start. See: journalctl -u beamserv-ui"
}

# The code lets the website control the game servers of this machine.
show_code() {
	say "  Gib diesen Code in BeamServ-UI ein. Behandle ihn wie ein Passwort:" "  Enter this code in BeamServ-UI. Treat it like a password:"
	echo
	runuser -u "$user" -- "$BIN" --data "$DATA" --listen ":$port" node code
	echo
	if have ufw && ufw status 2>/dev/null | grep -q '^Status: active'; then
		say "  Die Firewall ist an. Öffne den Port mit:  sudo ufw allow $port/tcp" "  The firewall is on. Open the port with:  sudo ufw allow $port/tcp"
		echo
	fi
}

show_address() {
	ip=$(hostname -I 2>/dev/null | awk '{ print $1 }')
	address=http://${ip:-localhost}:$port
	say "BeamServ-UI $("$BIN" version) läuft." "BeamServ-UI $("$BIN" version) is running."
	echo
	if [ "$role" = node ]; then
		show_code
		return
	fi
	if [ -f "$DATA/setup-code" ]; then
		say "  Jetzt im Browser einrichten:  $address/#$(cat "$DATA/setup-code")" "  Set it up in your browser:  $address/#$(cat "$DATA/setup-code")"
	else
		echo "  $address"
	fi
	echo
}

# Everything is in functions, so that a download that breaks off does not run half a script.
main() {
	read_options "$@"
	[ "$(id -u)" = 0 ] || fail "bitte mit sudo starten" "please run with sudo"
	have systemctl || fail "systemd fehlt. Nimm das Docker-Image oder starte das Programm direkt" "systemd is missing. Use the Docker image or run the program directly"
	if [ -n "$remove" ]; then
		uninstall
		return
	fi
	if [ -n "$wings_user" ] && [ "$user" = "$wings_user" ]; then
		say "Pterodactyl gefunden, BeamServ-UI läuft als Benutzer $user" "Found Pterodactyl, BeamServ-UI runs as the user $user"
	fi
	tmp=$(mktemp -d)
	trap 'rm -rf "$tmp"' EXIT
	download
	install_lua
	[ ! -f "$UNIT" ] || systemctl stop beamserv-ui 2>/dev/null || true
	install_program
	open_volumes
	write_units
	start
	show_address
}

main "$@"
