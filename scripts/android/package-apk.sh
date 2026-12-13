#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
source "$ROOT/scripts/android/env.sh"

VERSION="$(cat "$ROOT/VERSION")"
APK="$ROOT/android/app/build/outputs/apk/release/app-release.apk"
UNSIGNED_APK="$ROOT/android/app/build/outputs/apk/release/app-release-unsigned.apk"
OUT_DIR="$ROOT/dist/android"
OUT="$OUT_DIR/csviewer_${VERSION}_android_arm64.apk"

if [ ! -f "$APK" ]; then
  if [ -f "$UNSIGNED_APK" ]; then
    echo "error: release APK is unsigned; set ANDROID_KEYSTORE_PATH," >&2
    echo "ANDROID_KEYSTORE_PASSWORD, ANDROID_KEY_ALIAS and ANDROID_KEY_PASSWORD before assembling" >&2
  else
    echo "error: $APK is missing; run 'bash scripts/android/gradle.sh :app:assembleRelease' first" >&2
  fi
  exit 1
fi

if [ -f "$UNSIGNED_APK" ] && [ "$UNSIGNED_APK" -nt "$APK" ]; then
  echo "error: the latest assembleRelease run produced an unsigned APK;" >&2
  echo "set ANDROID_KEYSTORE_PATH, ANDROID_KEYSTORE_PASSWORD, ANDROID_KEY_ALIAS and ANDROID_KEY_PASSWORD before assembling" >&2
  exit 1
fi

BUILD_TOOLS="$(ls -d "$ANDROID_HOME"/build-tools/* 2>/dev/null | sort -V | tail -n 1 || true)"
if [ -z "$BUILD_TOOLS" ]; then
  echo "error: no Android build-tools found under $ANDROID_HOME/build-tools" >&2
  exit 1
fi
APKSIGNER="$BUILD_TOOLS/apksigner"
if [ -f "$APKSIGNER.bat" ]; then
  APKSIGNER="$APKSIGNER.bat"
fi

"$APKSIGNER" verify --print-certs "$APK"

mkdir -p "$OUT_DIR"
cp "$APK" "$OUT"
echo "wrote $OUT"
