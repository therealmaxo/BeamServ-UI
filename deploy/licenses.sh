#!/bin/sh
# Collects the licenses of all Go libraries that end up in the programs: deploy/licenses.sh
set -eu
cd "$(dirname "$0")/.."
out=ui/static/vendor/GO-LICENSES.txt
export CGO_ENABLED=0 LC_ALL=C # so that every machine gets the same result

modules() {
	for system in linux windows; do
		GOOS=$system go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}' ./cmd/...
	done | sort -u
}

go mod download
{
	echo 'BeamServ-UI contains these libraries.'
	printf '\n======== Go\n\n'
	cat "$(go env GOROOT)/LICENSE"
	modules | while IFS='|' read -r path version dir; do
		printf '\n======== %s %s\n' "$path" "$version"
		find "$dir" -type f \( -iname 'LICENSE*' -o -iname 'LICENCE*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) ! -name '*.go' | sort | while read -r file; do
			echo
			cat "$file"
		done
	done
} | tr -d '\r' >"$out"
