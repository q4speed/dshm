#!/bin/sh
set -eu
export LC_ALL=C
cd "$(dirname "$0")/.."
OUT="$PWD/../artifacts"
CACHE="$OUT/.cache"
mkdir -p "$CACHE"
STAGE="$(mktemp -d "$CACHE/build.XXXXXX")"
trap 'rm -rf "$STAGE"' EXIT
DSH="$(npm root -g)/@deepseek-ai/dsh"
NODE="$(command -v node)"
[ "$(node -p "require('$DSH/package.json').version")" = 0.3.0-rc.4 ]
[ "$(node -p 'process.platform + "-" + process.arch')" = darwin-arm64 ]
ZIP=electron-v44.11.5-darwin-arm64.zip
# Pinned from GitHub electron/electron v44.11.5 SHASUMS256.txt.
SHA=0bed9868a3074ec80af72d15c022a17e74aec52bd7057d207f33d48a6bf0f43b
if [ ! -f "$CACHE/$ZIP" ]; then
  curl -fLsS --retry 2 -o "$STAGE/$ZIP" "https://github.com/electron/electron/releases/download/v44.11.5/$ZIP"
  mv "$STAGE/$ZIP" "$CACHE/$ZIP"
fi
(cd "$CACHE" && echo "$SHA  $ZIP" | shasum -a 256 -c -)
APP="$STAGE/disk/DSHM Desktop.app"
RES="$APP/Contents/Resources"
mkdir -p "$STAGE/disk"
ditto -x -k "$CACHE/$ZIP" "$STAGE/electron"
mv "$STAGE/electron/Electron.app" "$APP"
mv "$RES/default_app.asar" "$STAGE/"
mv "$APP/Contents/MacOS/Electron" "$APP/Contents/MacOS/DSHM Desktop"
mv "$STAGE/electron/LICENSE" "$RES/Electron-LICENSE"
mv "$STAGE/electron/LICENSES.chromium.html" "$RES/"
PLIST="$APP/Contents/Info.plist"
plutil -remove ElectronAsarIntegrity "$PLIST"
plutil -replace CFBundleName -string "DSHM Desktop" "$PLIST"
plutil -replace CFBundleDisplayName -string "DSHM Desktop" "$PLIST"
plutil -replace CFBundleIdentifier -string local.dshm.desktop "$PLIST"
plutil -replace CFBundleExecutable -string "DSHM Desktop" "$PLIST"
plutil -replace CFBundleShortVersionString -string 0.2.0 "$PLIST"
plutil -replace CFBundleVersion -string 2 "$PLIST"
plutil -replace CFBundleIconFile -string DSHM.icns "$PLIST"
plutil -lint "$PLIST"
mkdir -p "$STAGE/DSHM.iconset"
clang -framework Cocoa -fobjc-arc packaging/icon.m -o "$STAGE/icon"
"$STAGE/icon" "$STAGE/DSHM.iconset"
iconutil -c icns "$STAGE/DSHM.iconset" -o "$RES/DSHM.icns"
for helper in "$APP/Contents/Frameworks/"*" Helper"*.app; do
  old="$(basename "$helper" .app)"
  new="DSHM Desktop${old#Electron}"
  hp="$helper/Contents/Info.plist"
  suffix="$(echo "$old" | tr -cd 'a-zA-Z' | tr A-Z a-z)"
  plutil -replace CFBundleIdentifier -string "local.dshm.desktop.$suffix" "$hp"
  plutil -replace CFBundleName -string "$new" "$hp"
  plutil -replace CFBundleExecutable -string "$new" "$hp"
  mv "$helper/Contents/MacOS/$old" "$helper/Contents/MacOS/$new"
  target="$APP/Contents/Frameworks/$new.app"
  mv "$helper" "$target"
  codesign --sign - --force --timestamp=none "$target"
done
for framework in "$APP"/Contents/Frameworks/*.framework; do
  codesign --sign - --force --timestamp=none "$framework"
done
mkdir -p "$RES/runtime"
cp -R "$DSH" "$RES/runtime/dsh"
cp "$NODE" "$RES/runtime/node"
cp "$(dirname "$NODE")/../LICENSE" "$RES/runtime/node-LICENSE"
cp -R plugin client.mjs local-only.mjs "$RES/"
cp -R desktop "$RES/app"
"$RES/runtime/node" "$RES/runtime/dsh/lib/bin.js" --version
codesign --sign - --force --timestamp=none "$APP"
codesign --verify --deep --strict --verbose=1 "$APP"
if [ "${1:-}" = --dir ]; then
  dest="$(mktemp -d "$CACHE/desktop.XXXXXX")"
  mv "$APP" "$dest/"
  echo "$dest/DSHM Desktop.app"
  exit 0
fi
ln -s /Applications "$STAGE/disk/Applications"
hdiutil create -volname "DSHM Desktop" -format UDZO -fs HFS+ -srcfolder "$STAGE/disk" "$STAGE/DSHM-Desktop.dmg"
mv "$STAGE/DSHM-Desktop.dmg" "$OUT/DSHM-Desktop-mac-arm64.dmg"
if [ ! -f "$OUT/DSHM-Manager-Lab-mac-arm64.tgz" ] || [ manager.mjs -nt "$OUT/DSHM-Manager-Lab-mac-arm64.tgz" ]; then
  ADMIN="$STAGE/DSHM-Manager-Lab"
  mkdir "$ADMIN"
  cp "$RES/runtime/node" "$RES/runtime/node-LICENSE" manager.mjs "$ADMIN/"
  printf '%s\n' '#!/bin/sh' 'cd "$(dirname "$0")"' 'exec ./node manager.mjs' > "$ADMIN/Start.command"
  chmod +x "$ADMIN/Start.command"
  tar -C "$STAGE" -czf "$OUT/DSHM-Manager-Lab-mac-arm64.tgz" DSHM-Manager-Lab
fi
ls -lh "$OUT"
