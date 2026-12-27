#!/bin/sh
# Builds the app for Android: android/build.sh 1.1.0 dist/beamserv-ui-app-android.apk
#
# It only needs a JDK and the Android SDK (ANDROID_HOME) with platform 36 and build tools, no Gradle.
# KEYSTORE is the file with the key and KEYSTORE_PASSWORD its password. Android only installs an update
# that has the same key as before. Without KEYSTORE the app gets a key that is only good for testing.
set -eu

version=$1 out=$(realpath "$2")
cd "$(dirname "$0")"
platform=$ANDROID_HOME/platforms/android-36/android.jar
tools=$(find "$ANDROID_HOME/build-tools" -mindepth 1 -maxdepth 1 | sort -V | tail -1)
PATH=$tools:$PATH
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

# 1.2.3 becomes 10203; versions for testing such as 1.2.3-beta count like the final one
code=$(echo "${version%%-*}" | awk -F. '{ print $1 * 10000 + $2 * 100 + $3 }')

mkdir -p "$work/assets" "$work/classes"
cp -R ../ui/static "$work/assets/static"
rm -rf "$work/assets/static/maps" "$work/assets/static/vendor/GO-LICENSES.txt" # only for the website
aapt2 compile --dir res -o "$work/res.zip"
aapt2 link -o "$work/app.apk" -I "$platform" --manifest AndroidManifest.xml --java "$work/java" -A "$work/assets" \
	--min-sdk-version 30 --target-sdk-version 36 --version-code "$code" --version-name "$version" "$work/res.zip"
find src "$work/java" -name '*.java' >"$work/sources"
javac -Xlint:all,-options,-deprecation,-serial -source 8 -target 8 -encoding UTF-8 -bootclasspath "$platform:$tools/core-lambda-stubs.jar" -d "$work/classes" "@$work/sources"
jar cf "$work/classes.jar" -C "$work/classes" .
d8 --release --min-api 30 --lib "$platform" --output "$work" "$work/classes.jar"
(cd "$work" && zip -q app.apk classes.dex)
zipalign -f -p 4 "$work/app.apk" "$work/aligned.apk"

if [ -z "${KEYSTORE:-}" ]; then
	echo 'No KEYSTORE, so this app gets a key for testing' >&2
	KEYSTORE=$work/test.keystore KEYSTORE_PASSWORD=testing
	keytool -genkeypair -keystore "$KEYSTORE" -storepass "$KEYSTORE_PASSWORD" -alias beamserv-ui -keyalg RSA -keysize 2048 -validity 10000 -dname CN=Testing 2>/dev/null
fi
export KEYSTORE_PASSWORD
apksigner sign --ks "$KEYSTORE" --ks-pass env:KEYSTORE_PASSWORD --out "$out" "$work/aligned.apk"
apksigner verify "$out"
rm -f "$out.idsig"
