#!/bin/sh
set -eu
export LC_ALL=C
cd "$(dirname "$0")/.."
OUT="$PWD/../artifacts"
STAGE="$(mktemp -d "${TMPDIR:-/tmp}/dshm-check.XXXXXX")"
MOUNT="$STAGE/mounted"
DEST="$STAGE/Applications"
mkdir "$MOUNT" "$DEST"
DMG="$OUT/DSHM-Desktop-mac-arm64.dmg"
mounted=0
cleanup() {
  if [ "$mounted" = 1 ]; then hdiutil detach "$MOUNT" || return; fi
  rm -rf "$STAGE"
}
trap cleanup EXIT
hdiutil verify -quiet "$DMG"
echo 'PASS desktop DMG integrity'
hdiutil attach -quiet -readonly -nobrowse -mountpoint "$MOUNT" "$DMG"
mounted=1
APP="$DEST/DSHM Desktop.app"
ditto "$MOUNT/DSHM Desktop.app" "$APP"
hdiutil detach -quiet "$MOUNT"
mounted=0
codesign --verify --deep --strict "$APP"
echo 'PASS copied app signature after ejecting the image'
clang -framework Cocoa -framework CoreGraphics -fobjc-arc packaging/check-launch.m -o "$STAGE/check-launch"
"$STAGE/check-launch" "$APP" "$STAGE/launch-profile"
tar -xzf "$OUT/DSHM-Manager-Lab-mac-arm64.tgz" -C "$STAGE"
export DSHM_TEST_ROOT="$APP/Contents/Resources"
export DSHM_ADMIN_TEST="$STAGE/DSHM-Manager-Lab/Start.command"
export DSHM_EVIDENCE="$PWD/evidence"
export PATH=/usr/bin:/bin
"$DSHM_TEST_ROOT/runtime/node" packaging/check-desktop.mjs "$APP"
# Run the low-level DSH tests separately in a disposable non-desktop profile.
unset DSHM_PLAYWRIGHT
"$DSHM_TEST_ROOT/runtime/node" check.mjs
