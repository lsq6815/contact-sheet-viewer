#!/usr/bin/env bash
set -euo pipefail

if ! command -v cargo >/dev/null 2>&1; then
  for dir in \
    "${CARGO_HOME:-}/bin" \
    "${HOME:-}/scoop/persist/rustup/.cargo/bin" \
    "${HOME:-}/.cargo/bin"; do
    [ -n "$dir" ] || continue
    if [ -x "$dir/cargo" ] || [ -x "$dir/cargo.exe" ]; then
      export CARGO_HOME="$(cd "$dir/.." && pwd)"
      export PATH="$dir:$PATH"
      if [ -z "${RUSTUP_HOME:-}" ] && [ -d "${HOME:-}/scoop/persist/rustup/.rustup" ]; then
        export RUSTUP_HOME="${HOME}/scoop/persist/rustup/.rustup"
      fi
      break
    fi
  done
fi

if ! command -v cargo >/dev/null 2>&1; then
  echo "error: cargo not found; install Rust with 'scoop install rustup' and restart the shell" >&2
  exit 1
fi

exec "$@"
