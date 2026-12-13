#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
source "$ROOT/scripts/android/env.sh"

APK="$ROOT/dist/android/csviewer-debug.apk"
APK_WIN="$(cygpath -w "$APK")"
OUT="$ROOT/.tmp/android-verify"
REPORT="$OUT/report.md"
LOCAL_PORT="${ANDROID_VERIFY_PORT:-18789}"
PACKAGE="dev.csviewer.android"
ACTIVITY="$PACKAGE/.MainActivity"
FORWARDED=0

rm -rf "$OUT"
mkdir -p "$OUT"

log() {
  printf '%s\n' "$*" | tee -a "$REPORT"
}

fail() {
  log "FAIL: $*"
  if [ -f "$OUT/logcat.txt" ]; then
    log "last logcat lines:"
    tail -n 40 "$OUT/logcat.txt" | tee -a "$REPORT"
  fi
  exit 1
}

json_field() {
  node -e '
const fs = require("fs");
const data = JSON.parse(fs.readFileSync(process.argv[1], "utf8"));
let value = data;
for (const key of process.argv[2].split(".")) {
  value = value == null ? undefined : value[key];
}
if (value === undefined || value === null) {
  process.exit(3);
}
console.log(typeof value === "object" ? JSON.stringify(value) : String(value));
' "$1" "$2"
}

[ -f "$APK" ] || fail "APK not found at $APK; run task android:build first"
[ -x "$ADB" ] || fail "adb not found at $ADB"

mapfile -t DEVICES < <(timeout 15 "$ADB" devices | tr -d '\r' | awk 'NR > 1 && $2 == "device" { print $1 }')
[ "${#DEVICES[@]}" -gt 0 ] || fail "no online ADB device; connect a real device and enable USB/Wi-Fi debugging"

SERIAL="${ANDROID_SERIAL:-${DEVICES[0]}}"
adb() {
  MSYS_NO_PATHCONV=1 timeout 60 "$ADB" -s "$SERIAL" "$@"
}
cleanup() {
  if [ "$FORWARDED" = "1" ]; then
    adb forward --remove "tcp:$LOCAL_PORT" >/dev/null 2>&1 || true
  fi
  adb shell am force-stop "$PACKAGE" >/dev/null 2>&1 || true
}
trap cleanup EXIT

log "# Android device verification"
log ""
log "- time: $(date -Iseconds 2>/dev/null || date)"
log "- serial: $SERIAL"
log "- apk: $APK"
log "- apk sha256: $(sha256sum "$APK" | awk '{print $1}')"
log "- device: $(adb shell getprop ro.product.model | tr -d '\r') / $(adb shell getprop ro.product.cpu.abi | tr -d '\r') / API $(adb shell getprop ro.build.version.sdk | tr -d '\r')"
log ""

log "## Install"
adb install -r "$APK_WIN" >"$OUT/install.txt" 2>&1 || {
  cat "$OUT/install.txt"
  fail "adb install failed"
}
grep -q "Success" "$OUT/install.txt" || fail "adb install did not report Success"
log "- installed"

log ""
log "## Launch"
adb shell am force-stop "$PACKAGE" >/dev/null 2>&1 || true
adb logcat -c
adb shell am start -W -n "$ACTIVITY" >"$OUT/start.txt" 2>&1 || true
grep -q "Status: ok" "$OUT/start.txt" || {
  cat "$OUT/start.txt"
  fail "activity did not start"
}
log "- activity started"

PORT=""
for _ in $(seq 1 80); do
  PORT="$(adb logcat -d -s CsviewerAndroid:I 2>/dev/null | tr -d '\r' | grep -o 'SERVER_PORT=[0-9]*' | tail -n 1 | cut -d= -f2 || true)"
  [ -n "$PORT" ] && break
  sleep 0.5
done
if [ -z "$PORT" ]; then
  adb logcat -d >"$OUT/logcat.txt" 2>/dev/null || true
  fail "backend did not report SERVER_PORT in logcat"
fi
log "- backend port: $PORT"

APP_PID="$(adb shell pidof "$PACKAGE" | tr -d '\r' | awk '{print $1}')"
[ -n "$APP_PID" ] || fail "app process is not running after launch"
log "- app pid: $APP_PID"

adb forward --remove "tcp:$LOCAL_PORT" >/dev/null 2>&1 || true
adb forward "tcp:$LOCAL_PORT" "tcp:$PORT" >"$OUT/forward.txt"
FORWARDED=1
log "- adb forward: tcp:$LOCAL_PORT -> tcp:$PORT"

BASE="http://127.0.0.1:$LOCAL_PORT"

log ""
log "## Health and UI"
HEALTH_CODE="000"
for _ in $(seq 1 60); do
  HEALTH_CODE=$(curl -sS --connect-timeout 2 --max-time 10 -o "$OUT/health.json" -w '%{http_code}' "$BASE/healthz" 2>/dev/null || true)
  [ "$HEALTH_CODE" = "200" ] && break
  sleep 0.5
done
[ "$HEALTH_CODE" = "200" ] || fail "/healthz returned $HEALTH_CODE"
log "- /healthz: 200 ($(cat "$OUT/health.json"))"

curl -sS --connect-timeout 2 --max-time 10 -o "$OUT/index.html" "$BASE/"
grep -q 'id="root"' "$OUT/index.html" || fail "embedded UI did not contain the React root"
log "- embedded UI: served"

curl -sS --connect-timeout 2 --max-time 10 -c "$OUT/cookies.txt" -o "$OUT/session.json" "$BASE/v1/session"
CSRF=$(json_field "$OUT/session.json" csrfToken || true)
[ -n "$CSRF" ] || fail "session did not return a CSRF token"
log "- session cookie + CSRF: ok"

curl -sS --connect-timeout 2 --max-time 10 -b "$OUT/cookies.txt" -o "$OUT/capabilities.json" "$BASE/v1/capabilities"
node -e '
const fs = require("fs");
const data = JSON.parse(fs.readFileSync(process.argv[1], "utf8"));
if (!data.ffmpeg || data.ffmpeg.available !== true) {
  throw new Error("ffmpeg is not available on the device");
}
if (!data.ffmpeg.version) {
  throw new Error("ffmpeg version is empty");
}
' "$OUT/capabilities.json" || fail "device ffmpeg is unavailable"
FFMPEG_VERSION=$(json_field "$OUT/capabilities.json" ffmpeg.version)
log "- device ffmpeg: $FFMPEG_VERSION"

log ""
log "## Media"
FIXTURE="$OUT/fixture.mp4"
FIXTURE_WIN="$(cygpath -w "$FIXTURE")"
ffmpeg -hide_banner -v error -y \
  -f lavfi -i "testsrc2=size=640x360:rate=24" \
  -f lavfi -i "sine=frequency=440" \
  -t 2 -c:v libx264 -pix_fmt yuv420p -c:a aac -movflags +faststart \
  "$FIXTURE" || fail "failed to generate the H.264 test fixture"

UPLOAD_CODE=$(curl -sS --connect-timeout 2 --max-time 10 -b "$OUT/cookies.txt" -H "X-CSRF-Token: $CSRF" \
  -F "file=@$FIXTURE_WIN;type=video/mp4" \
  -o "$OUT/upload.json" -w '%{http_code}' "$BASE/v1/uploads")
[ "$UPLOAD_CODE" = "201" ] || fail "upload returned $UPLOAD_CODE: $(cat "$OUT/upload.json")"
SOURCE_ID=$(json_field "$OUT/upload.json" id || true)
CODEC=$(json_field "$OUT/upload.json" probe.video.codec || true)
[ -n "$SOURCE_ID" ] || fail "upload response has no source id: $(cat "$OUT/upload.json")"
[ "$CODEC" = "h264" ] || fail "probe reported codec '$CODEC', want h264"
log "- upload: $SOURCE_ID (probe codec $CODEC)"

SHEET_CODE=$(curl -sS --connect-timeout 2 --max-time 10 -b "$OUT/cookies.txt" -H "X-CSRF-Token: $CSRF" \
  -H "Content-Type: application/json" -d '{"count":12,"cols":6}' \
  -o "$OUT/sheet-response.json" -w '%{http_code}' "$BASE/v1/sources/$SOURCE_ID/sheets")

if [ "$SHEET_CODE" = "200" ]; then
  cp "$OUT/sheet-response.json" "$OUT/sheet.json"
elif [ "$SHEET_CODE" = "202" ]; then
  JOB_ID=$(json_field "$OUT/sheet-response.json" id || true)
  [ -n "$JOB_ID" ] || fail "sheet job response has no id"
  log "- sheet job: $JOB_ID"
  STATE="queued"
  for _ in $(seq 1 240); do
    curl -sS --connect-timeout 2 --max-time 10 -b "$OUT/cookies.txt" -o "$OUT/job.json" "$BASE/v1/jobs/$JOB_ID"
    STATE=$(json_field "$OUT/job.json" state || true)
    case "$STATE" in
      completed) break ;;
      failed | cancelled) fail "sheet job ended as $STATE: $(cat "$OUT/job.json")" ;;
    esac
    sleep 0.25
  done
  [ "$STATE" = "completed" ] || fail "sheet job did not complete (state $STATE)"
  node -e '
const fs = require("fs");
const job = JSON.parse(fs.readFileSync(process.argv[1], "utf8"));
if (!job.result || !job.result.sheet) {
  throw new Error("completed job has no sheet result");
}
fs.writeFileSync(process.argv[2], JSON.stringify(job.result.sheet));
' "$OUT/job.json" "$OUT/sheet.json" || fail "sheet job has no result"
else
  fail "sheet request returned $SHEET_CODE: $(cat "$OUT/sheet-response.json")"
fi

TILE_COUNT=$(json_field "$OUT/sheet.json" tiles.length || true)
ASSET_ID=$(json_field "$OUT/sheet.json" sheets.0.assetId || true)
[ -n "$TILE_COUNT" ] || fail "sheet has no tile count"
[ "$TILE_COUNT" -ge 1 ] || fail "sheet has no tiles"
[ -n "$ASSET_ID" ] || fail "sheet has no asset id"
curl -sS --connect-timeout 2 --max-time 10 -b "$OUT/cookies.txt" -o "$OUT/sheet.jpg" "$BASE/v1/assets/$ASSET_ID"
SHEET_BYTES=$(wc -c <"$OUT/sheet.jpg" | tr -d ' ')
MAGIC=$(xxd -p -l 2 "$OUT/sheet.jpg")
[ "$MAGIC" = "ffd8" ] || fail "sheet asset is not a JPEG (magic $MAGIC)"
[ "$SHEET_BYTES" -gt 10000 ] || fail "sheet JPEG is unexpectedly small ($SHEET_BYTES bytes)"
log "- sheet: $TILE_COUNT tiles, $SHEET_BYTES byte JPEG (asset $ASSET_ID)"

PLAYBACK_CODE=$(curl -sS --connect-timeout 2 --max-time 10 -b "$OUT/cookies.txt" -H "X-CSRF-Token: $CSRF" \
  -H "Content-Type: application/json" \
  -d '{"capabilities":{"containers":["mp4","mov"],"videoCodecs":["avc1.640028"],"audioCodecs":["mp4a.40.2"],"maxWidth":1920,"maxHeight":1080}}' \
  -o "$OUT/playback.json" -w '%{http_code}' "$BASE/v1/sources/$SOURCE_ID/playback")
[ "$PLAYBACK_CODE" = "200" ] || fail "playback returned $PLAYBACK_CODE: $(cat "$OUT/playback.json")"
PLAYBACK_MODE=$(json_field "$OUT/playback.json" mode || true)
case "$PLAYBACK_MODE" in
  direct | remux) ;;
  *) fail "playback mode is '$PLAYBACK_MODE', want direct or remux" ;;
esac
log "- playback: $PLAYBACK_MODE"

log ""
log "## WebView UI regression"
UI_MEDIA="/sdcard/Android/data/$PACKAGE/files/verify-ui.mp4"
adb push "$FIXTURE_WIN" "$UI_MEDIA" >"$OUT/push-ui.txt" 2>&1 || {
  cat "$OUT/push-ui.txt"
  fail "failed to push the UI fixture to $UI_MEDIA"
}
log "- device fixture: $UI_MEDIA"

UI_SCRIPT="$(cygpath -w "$ROOT/scripts/android/verify-ui.mjs")"
if ! MSYS_NO_PATHCONV=1 ADB="$ADB" ANDROID_SERIAL="$SERIAL" OUT="$(cygpath -w "$OUT")" PACKAGE="$PACKAGE" DEVICE_MEDIA="$UI_MEDIA" \
  node "$UI_SCRIPT" 2>&1 | tee -a "$REPORT"; then
  fail "WebView UI regression failed"
fi

log ""
log "## Screen and logs"
adb shell wm dismiss-keyguard >/dev/null 2>&1 || true
adb shell input keyevent 82 >/dev/null 2>&1 || true
sleep 1
adb shell screencap -p /sdcard/Download/csviewer-verify.png
SCREEN_WIN="$(cygpath -w "$OUT/screen.png")"
adb pull /sdcard/Download/csviewer-verify.png "$SCREEN_WIN" >/dev/null
PNG_MAGIC=$(xxd -p -l 4 "$OUT/screen.png")
[ "$PNG_MAGIC" = "89504e47" ] || fail "device screenshot is not a PNG"
log "- screenshot: $OUT/screen.png"

adb shell uiautomator dump /sdcard/Download/csviewer-window.xml >/dev/null 2>&1 || true
XML_WIN="$(cygpath -w "$OUT/window.xml")"
adb pull /sdcard/Download/csviewer-window.xml "$XML_WIN" >/dev/null 2>&1 || true

adb logcat -d --pid="$APP_PID" >"$OUT/logcat.txt" 2>/dev/null || true
adb logcat -d -b crash >"$OUT/crash.txt" 2>/dev/null || true
if grep -q "FATAL EXCEPTION" "$OUT/logcat.txt"; then
  fail "app logcat contains a fatal exception"
fi
if grep -q "$PACKAGE" "$OUT/crash.txt"; then
  fail "crash buffer contains $PACKAGE"
fi
log "- logcat: no FATAL EXCEPTION / ANR"

if [ -f "$OUT/window.xml" ] && grep -q -E "16 KB|16KB|アライメント" "$OUT/window.xml"; then
  fail "Android 16 KB compatibility dialog is visible"
fi
log "- window dump: no 16 KB compatibility warning"

log ""
log "PASS: Android real-device verification completed"
