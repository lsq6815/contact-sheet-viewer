#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"

case "$(uname -s)" in
  Linux) NDK_HOST_TAG="linux-x86_64" ;;
  Darwin) NDK_HOST_TAG="darwin-x86_64" ;;
  MINGW*|MSYS*|CYGWIN*) NDK_HOST_TAG="windows-x86_64" ;;
  *)
    echo "error: unsupported Android NDK host: $(uname -s)" >&2
    exit 1
    ;;
esac
if [ "$NDK_HOST_TAG" = "windows-x86_64" ]; then
  NDK_EXE=".exe"
else
  NDK_EXE=""
fi
export NDK_HOST_TAG NDK_EXE

if [ -z "${ANDROID_HOME:-}" ]; then
  if [ -n "${ANDROID_SDK_ROOT:-}" ]; then
    ANDROID_HOME="$ANDROID_SDK_ROOT"
  elif [ -n "${LOCALAPPDATA:-}" ]; then
    ANDROID_HOME="$LOCALAPPDATA/Android/Sdk"
  else
    ANDROID_HOME="$HOME/Android/Sdk"
  fi
fi
export ANDROID_HOME
export ANDROID_SDK_ROOT="$ANDROID_HOME"

if [ -z "${ANDROID_NDK_HOME:-}" ]; then
  ANDROID_NDK_HOME="$(ls -d "$ANDROID_HOME"/ndk/* 2>/dev/null | sort -V | tail -n 1 || true)"
fi
export ANDROID_NDK_HOME
export ANDROID_TOOLCHAIN="$(printf '%s' "$ANDROID_NDK_HOME" | tr '\\' '/')/toolchains/llvm/prebuilt/$NDK_HOST_TAG"

ADB="${ADB:-$ANDROID_HOME/platform-tools/adb.exe}"
if [ ! -x "$ADB" ]; then
  ADB="$ANDROID_HOME/platform-tools/adb"
fi
export ADB

JNI_DIR="$ROOT/android/app/src/main/jniLibs/arm64-v8a"
export ROOT JNI_DIR

if ! command -v gcc >/dev/null 2>&1; then
  GCC_BIN="${GCC_BIN:-$HOME/scoop/apps/gcc/current/bin}"
  if [ -x "$GCC_BIN/gcc.exe" ]; then
    export PATH="$GCC_BIN:$PATH"
  fi
fi
