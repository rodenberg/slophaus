#!/bin/sh
# Builds Slophaus for macOS and installs it as /Applications/Slophaus.app,
# replacing any copy already there.
set -eu

ROOT="$(cd "$(dirname "$0")" && pwd)"
APP_NAME="Slophaus"
BUNDLE="$ROOT/bin/$APP_NAME.app"
TARGET="/Applications/$APP_NAME.app"

cd "$ROOT"

echo "Building the frontend..."
cd frontend
if [ ! -d node_modules ]; then
  npm ci
fi
npx ng build
cd "$ROOT"

echo "Building the app..."
mkdir -p bin
CGO_ENABLED=1 \
  MACOSX_DEPLOYMENT_TARGET=13.0 \
  CGO_CFLAGS="-mmacosx-version-min=13.0" \
  CGO_LDFLAGS="-mmacosx-version-min=13.0" \
  go build -tags production -trimpath -buildvcs=false -ldflags="-w -s" -o bin/slophaus .

echo "Making the app bundle..."
rm -rf "$BUNDLE"
mkdir -p "$BUNDLE/Contents/MacOS" "$BUNDLE/Contents/Resources"
cp bin/slophaus "$BUNDLE/Contents/MacOS/slophaus"
cp build/darwin/Info.plist "$BUNDLE/Contents/Info.plist"
cp build/darwin/icons.icns "$BUNDLE/Contents/Resources/"
# Ad hoc signature: enough to run on this Mac, not to distribute.
# Go already signs the binary; codesign says it replaces that signature,
# which is expected, so its output is shown only when it fails.
if ! output=$(codesign --force --deep --sign - "$BUNDLE" 2>&1); then
  echo "$output"
  exit 1
fi

echo "Installing to $TARGET..."
if pgrep -f "$TARGET/Contents/MacOS/slophaus" >/dev/null 2>&1; then
  echo "Note: Slophaus is running. Quit and reopen it to use the new build."
fi
rm -rf "$TARGET"
mv "$BUNDLE" "$TARGET"

echo "Done: $TARGET"
