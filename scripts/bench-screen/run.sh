#!/usr/bin/env bash
# Measures the big screen with a big party (make bench-screen).
#
# Stages a room with GUESTS made-up guests (scripts/screenshots -guests), starts
# headless Chromium with a DevTools port, and runs bench.mjs against it. Needs
# no Spotify, AI or internet. Results land in OUT (default bench-out/):
# results.json, a screenshot per variant, and a summary on stdout.
#
#   GUESTS=120 LOOKS=smoke,blobs,particles,waterfall GPU=1 scripts/bench-screen/run.sh
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "${here}/../.." && pwd)"
guests="${GUESTS:-120}"
out="${OUT:-${root}/bench-out}"
looks="${LOOKS:-}"
seconds="${SECONDS_PER_VARIANT:-10}"
room_port="${ROOM_PORT:-18765}"
devtools_port="${DEVTOOLS_PORT:-9333}"
chromium="${CHROMIUM:-chromium}"
# The GPU, as on the box: without it headless Chromium paints in software, and
# that, not the page, sets the frame rate. GPU=0 measures in software.
if [[ "${GPU:-1}" == 1 ]]; then
	gpu_flags=(--enable-gpu --ignore-gpu-blocklist --use-gl=angle --use-angle=gl-egl)
else
	gpu_flags=()
fi

work="$(mktemp -d)"
trap 'kill "${room:-}" "${browser:-}" 2>/dev/null || true; wait 2>/dev/null || true; rm -rf "${work}"' EXIT

echo "bench-screen: staging a room with ${guests} guests"
# Built first and run as itself: under go run, stopping it left the room running.
(cd "${root}" && go build -tags screenshots -o "${work}/room" ./scripts/screenshots)
"${work}/room" -photos=false -serve -guests "${guests}" -addr "127.0.0.1:${room_port}" \
	-invite-file "${work}/invites.json" >"${work}/room.log" 2>&1 &
room=$!

for _ in $(seq 1 240); do
	[[ -s "${work}/invites.json" ]] && break
	kill -0 "${room}" 2>/dev/null || { cat "${work}/room.log"; exit 1; }
	sleep 0.5
done
[[ -s "${work}/invites.json" ]] || { echo "bench-screen: the room never came up"; cat "${work}/room.log"; exit 1; }

# A library path meant for this shell's tools would load libraries built
# against another glibc into Chromium.
env -u LD_LIBRARY_PATH "${chromium}" --headless=new --user-data-dir="${work}/profile" "${gpu_flags[@]}" \
	--remote-debugging-port="${devtools_port}" --autoplay-policy=no-user-gesture-required \
	about:blank >"${work}/chromium.log" 2>&1 &
browser=$!

for _ in $(seq 1 60); do
	curl -sf "http://127.0.0.1:${devtools_port}/json/version" >/dev/null && break
	sleep 0.5
done

node "${here}/bench.mjs" --port "${devtools_port}" --invites "${work}/invites.json" \
	--out "${out}" --seconds "${seconds}" ${looks:+--looks "${looks}"}
