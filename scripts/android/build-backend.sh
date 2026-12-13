#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
source "$ROOT/scripts/android/env.sh"

VERSION="$(cat "$ROOT/VERSION")"
API="${ANDROID_API:-26}"
TOOLCHAIN="$ANDROID_TOOLCHAIN"
mkdir -p "$JNI_DIR"

if [ ! -d "$TOOLCHAIN" ]; then
  echo "error: Android NDK toolchain not found at $TOOLCHAIN" >&2
  exit 1
fi

if [ ! -f "$ROOT/internal/webui/dist/index.html" ]; then
  echo "error: internal/webui/dist/index.html is missing; run 'task sync:ui' first" >&2
  exit 1
fi

# Android 16+ checks native ELF LOAD alignment. Go's internal linker emits 4 KB
# segments, so link this one binary with the NDK clang and 16 KB page flags.
export CC="$TOOLCHAIN/bin/clang$NDK_EXE"
export CXX="$TOOLCHAIN/bin/clang++$NDK_EXE"
export CGO_CFLAGS="--target=aarch64-linux-android${API} --sysroot=$TOOLCHAIN/sysroot"
export CGO_LDFLAGS="--target=aarch64-linux-android${API} --sysroot=$TOOLCHAIN/sysroot -Wl,-z,max-page-size=16384 -Wl,-z,common-page-size=16384"

echo "building Go backend for android/arm64 (version $VERSION)"
GOOS=android GOARCH=arm64 CGO_ENABLED=1 \
  go build -buildmode=pie -trimpath \
  -ldflags "-s -w -X main.version=$VERSION -linkmode=external -extldflags=-Wl,-z,max-page-size=16384" \
  -o "$JNI_DIR/libcsviewer.so" ./cmd/csviewer

echo "wrote $JNI_DIR/libcsviewer.so"
