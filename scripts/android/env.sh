#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
: "${ANDROID_HOME:=${LOCALAPPDATA:-$HOME/AppData/Local}/Android/Sdk}"
export ANDROID_HOME
export ANDROID_SDK_ROOT="$ANDROID_HOME"

if [ -z "${ANDROID_NDK_HOME:-}" ]; then
  ANDROID_NDK_HOME="$(ls -d "$ANDROID_HOME"/ndk/* 2>/dev/null | sort -V | tail -n 1)"
fi
export ANDROID_NDK_HOME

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
