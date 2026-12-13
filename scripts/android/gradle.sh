#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
source "$ROOT/scripts/android/env.sh"

cd "$ROOT/android"
exec ./gradlew "$@"
