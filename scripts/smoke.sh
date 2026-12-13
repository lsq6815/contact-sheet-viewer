#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
bin="$root/dist/csviewer"
if [[ -f "$bin.exe" ]]; then
  bin="$bin.exe"
fi

port="${SMOKE_PORT:-$((18000 + RANDOM % 2000))}"
base="http://127.0.0.1:${port}"
tmp="$(mktemp -d)"
pid=""

cleanup() {
  if [[ -n "$pid" ]]; then
    kill "$pid" 2>/dev/null || true
    wait "$pid" 2>/dev/null || true
  fi
  rm -rf "$tmp"
}
trap cleanup EXIT

if [[ ! -x "$bin" && ! -f "$bin" ]]; then
  echo "missing binary: $bin" >&2
  exit 1
fi

"$bin" serve --port "$port" --open=false --cache-dir "$tmp/cache" --log-level error \
  >"$tmp/stdout.log" 2>"$tmp/stderr.log" &
pid=$!

ready=0
for _ in $(seq 1 100); do
  if curl -fsS "$base/healthz" >/dev/null 2>&1; then
    ready=1
    break
  fi
  if ! kill -0 "$pid" 2>/dev/null; then
    break
  fi
  sleep 0.1
done

if [[ "$ready" != "1" ]]; then
  echo "server did not become ready" >&2
  cat "$tmp/stdout.log" >&2 || true
  cat "$tmp/stderr.log" >&2 || true
  exit 1
fi

health="$(curl -fsS "$base/healthz")"
[[ "$health" == *'"status":"ok"'* ]] || {
  echo "unexpected /healthz response: $health" >&2
  exit 1
}

curl -fsS -c "$tmp/cookies" "$base/v1/session" >/dev/null
capabilities="$(curl -fsS -b "$tmp/cookies" "$base/v1/capabilities")"
[[ "$capabilities" == *'"serverVersion"'* ]] || {
  echo "unexpected /v1/capabilities response: $capabilities" >&2
  exit 1
}
[[ "$capabilities" == *'"ffmpeg"'* ]] || {
  echo "capabilities did not include ffmpeg info: $capabilities" >&2
  exit 1
}

html="$(curl -fsS "$base/")"
[[ "$html" == *'id="root"'* ]] || {
  echo "embedded UI did not return index.html" >&2
  exit 1
}

echo "smoke ok: $base"
