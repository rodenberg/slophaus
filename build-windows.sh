#!/bin/sh
# Builds the Windows version of Slophaus from macOS or Linux.
#
#   ./build-windows.sh               bin/windows/slophaus.exe for x64
#   ./build-windows.sh arm64         the same for Windows on ARM
#   ./build-windows.sh --installer   also bin/slophaus-amd64-installer.exe (needs makensis)
#
# The Windows build needs no C compiler: Wails talks to WebView2 in pure Go,
# so Go cross-compiles it directly.
set -eu

ROOT="$(cd "$(dirname "$0")" && pwd)"
ARCH="amd64"
INSTALLER="no"
for argument in "$@"; do
  case "$argument" in
    amd64 | arm64) ARCH="$argument" ;;
    --installer) INSTALLER="yes" ;;
    *)
      echo "Unknown argument: $argument (expected amd64, arm64 or --installer)" >&2
      exit 1
      ;;
  esac
done

for tool in go npm wails3; do
  if ! command -v "$tool" >/dev/null 2>&1; then
    echo "$tool is not installed. See the README, Building for Windows." >&2
    exit 1
  fi
done
if [ "$INSTALLER" = "yes" ] && ! command -v makensis >/dev/null 2>&1; then
  echo "makensis is not installed: brew install makensis (macOS) or apt install nsis (Linux)." >&2
  exit 1
fi

cd "$ROOT"

echo "Building the frontend..."
cd frontend
if [ ! -d node_modules ]; then
  npm ci
fi
npx ng build
cd "$ROOT"

echo "Adding the icon, manifest and version information..."
SYSO="$ROOT/wails_windows_$ARCH.syso"
trap 'rm -f "$SYSO"' EXIT
(cd build && wails3 generate syso -arch "$ARCH" -icon windows/icon.ico -manifest windows/wails.exe.manifest \
  -info windows/info.json -out "$SYSO")

echo "Building slophaus.exe for $ARCH..."
mkdir -p bin/windows
GOOS=windows GOARCH="$ARCH" CGO_ENABLED=0 \
  go build -tags production -trimpath -buildvcs=false -ldflags="-w -s -H windowsgui" -o bin/windows/slophaus.exe .
echo "Built: $ROOT/bin/windows/slophaus.exe"

if [ "$INSTALLER" = "yes" ]; then
  echo "Making the installer..."
  wails3 generate webview2bootstrapper -dir "$ROOT/build/windows/nsis"
  ARCH_FLAG="AMD64"
  if [ "$ARCH" = "arm64" ]; then
    ARCH_FLAG="ARM64"
  fi
  (cd build/windows/nsis && makensis -DARG_WAILS_${ARCH_FLAG}_BINARY="$ROOT/bin/windows/slophaus.exe" project.nsi)
  echo "Built: $ROOT/bin/slophaus-$ARCH-installer.exe"
fi
