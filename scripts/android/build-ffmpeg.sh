#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
source "$ROOT/scripts/android/env.sh"

FFMPEG_VERSION="${FFMPEG_VERSION:-7.1.1}"
# Gitee mirrors the upstream FFmpeg git tag n7.1.1; the archive is pinned by SHA256.
FFMPEG_SHA256="${FFMPEG_SHA256:-40dabeffecacc22bf6be401520a2a4df90962079c4f611e1f7400584938f70ba}"
FFMPEG_URL="${FFMPEG_URL:-https://gitee.com/mirrors/FFmpeg/repository/archive/n${FFMPEG_VERSION}.tar.gz}"
API="${ANDROID_API:-26}"

CACHE="$ROOT/android/.cache"
TARBALL="$CACHE/ffmpeg-n${FFMPEG_VERSION}-gitee.tar.gz"
SRC="$CACHE/ffmpeg-n${FFMPEG_VERSION}"
BUILD="$CACHE/build-arm64"
TOOLCHAIN="$ANDROID_TOOLCHAIN"

if [ ! -d "$ANDROID_NDK_HOME" ]; then
  echo "error: Android NDK not found at $ANDROID_NDK_HOME" >&2
  exit 1
fi

if [ ! -d "$TOOLCHAIN" ]; then
  echo "error: Android NDK toolchain not found at $TOOLCHAIN" >&2
  exit 1
fi

if [ -z "$FFMPEG_SHA256" ]; then
  echo "error: FFMPEG_SHA256 is empty; pin the release checksum in scripts/android/build-ffmpeg.sh" >&2
  exit 1
fi

if [ -f "$JNI_DIR/libffmpeg.so" ] && [ -f "$JNI_DIR/libffprobe.so" ] && [ "${1:-}" != "--force" ]; then
  echo "FFmpeg Android binaries already exist in $JNI_DIR (use --force to rebuild)"
  exit 0
fi

mkdir -p "$CACHE" "$JNI_DIR"

if [ ! -f "$TARBALL" ]; then
  echo "downloading $FFMPEG_URL"
  curl --http1.1 -L --fail --retry 3 --connect-timeout 20 -o "$TARBALL" "$FFMPEG_URL"
fi

echo "$FFMPEG_SHA256  $TARBALL" | sha256sum -c -

if [ ! -d "$SRC" ]; then
  tar -xzf "$TARBALL" -C "$CACHE"
fi

cd "$SRC"
make distclean >/dev/null 2>&1 || true
if ! grep -q '@$@.rsp' ffbuild/library.mak; then
  patch -p1 < "$ROOT/scripts/android/ffmpeg-library-rsp.patch"
fi

CC="$TOOLCHAIN/bin/clang$NDK_EXE"
CXX="$TOOLCHAIN/bin/clang++$NDK_EXE"
TARGET="aarch64-linux-android${API}"

bash ./configure \
  --prefix="$BUILD/install" \
  --target-os=android \
  --arch=aarch64 \
  --cpu=armv8-a \
  --enable-cross-compile \
  --disable-version-tracking \
  --extra-version="$FFMPEG_VERSION" \
  --cc="$CC" \
  --cxx="$CXX" \
  --host-cc="gcc" \
  --ar="$TOOLCHAIN/bin/llvm-ar$NDK_EXE" \
  --ranlib="$TOOLCHAIN/bin/llvm-ranlib$NDK_EXE" \
  --strip="$TOOLCHAIN/bin/llvm-strip$NDK_EXE" \
  --nm="$TOOLCHAIN/bin/llvm-nm$NDK_EXE" \
  --sysroot="$TOOLCHAIN/sysroot" \
  --disable-shared \
  --enable-static \
  --disable-doc \
  --disable-debug \
  --disable-ffplay \
  --disable-avdevice \
  --disable-postproc \
  --disable-network \
  --disable-autodetect \
  --disable-iconv \
  --disable-zlib \
  --disable-bzlib \
  --disable-lzma \
  --disable-sdl2 \
  --disable-xlib \
  --disable-libxcb \
  --disable-vaapi \
  --disable-vdpau \
  --disable-videotoolbox \
  --disable-audiotoolbox \
  --disable-mediacodec \
  --disable-jni \
  --disable-asm \
  --enable-small \
  --extra-cflags="--target=$TARGET -O2 -fPIE -fPIC" \
  --extra-ldflags="--target=$TARGET -pie -Wl,-z,max-page-size=16384 -Wl,-z,common-page-size=16384"

make -j"$(nproc)"

for program in ffmpeg ffprobe; do
  binary="$SRC/$program"
  if [ ! -f "$binary" ]; then
    binary="$SRC/$program.exe"
  fi
  if [ ! -f "$binary" ]; then
    echo "error: $program was not produced by the FFmpeg build" >&2
    exit 1
  fi
  target="$JNI_DIR/lib${program}.so"
  cp "$binary" "$target"
  chmod 755 "$target"
done

echo "wrote $JNI_DIR/libffmpeg.so and $JNI_DIR/libffprobe.so"
