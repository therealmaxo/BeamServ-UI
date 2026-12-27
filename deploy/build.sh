#!/bin/sh
# Builds everything that belongs to a release into dist: deploy/build.sh 1.1.0
#
# Needs Go, and NSIS (makensis) for the installer for Windows.
# The app for Android is only built if its key is there, see android/build.sh.
set -eu

version=$1
cd "$(dirname "$0")/.."
rm -rf dist
mkdir dist
export CGO_ENABLED=0

build() { # OS ARCH NAME FLAGS
	file=dist/$3-$1-$2
	[ "$1" != windows ] || file=$file.exe
	GOOS=$1 GOARCH=$2 go build -trimpath -ldflags "-s -w -X main.version=$version ${4:-}" -o "$file" "./cmd/$3"
	echo "$file"
}

build linux amd64 beamserv-ui
build linux arm64 beamserv-ui
build windows amd64 beamserv-ui

# The path of the loader is written out, as Go otherwise takes the one of the system that builds
build linux amd64 beamserv-ui-app '-I /lib64/ld-linux-x86-64.so.2'
build linux arm64 beamserv-ui-app '-I /lib/ld-linux-aarch64.so.1'

# Icon and version of the .exe
(cd cmd/beamserv-ui-app && go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64 --product-version "${version%%-*}" --file-version "${version%%-*}")
build windows amd64 beamserv-ui-app '-H windowsgui'
rm cmd/beamserv-ui-app/*.syso

if command -v makensis >/dev/null; then
	makensis -V2 -DVERSION="${version%%-*}" -DPROGRAM="$PWD/dist/beamserv-ui-app-windows-amd64.exe" \
		-DOUT="$PWD/dist/beamserv-ui-app-windows-setup.exe" deploy/windows/installer.nsi
else
	echo 'No NSIS, so there is no installer for Windows this time' >&2
fi

for arch in amd64 arm64; do
	for kind in deb rpm; do
		ARCH=$arch VERSION=$version go run github.com/goreleaser/nfpm/v2/cmd/nfpm@v2.43.0 package \
			--config deploy/linux/package.yaml --packager $kind --target "dist/beamserv-ui-app-linux-$arch.$kind"
	done
done

if [ -n "${KEYSTORE:-}" ]; then
	android/build.sh "$version" dist/beamserv-ui-app-android.apk
else
	echo 'No KEYSTORE, so there is no app for Android this time' >&2
fi

cd dist
sha256sum beamserv-ui* >SHA256SUMS
cat SHA256SUMS
