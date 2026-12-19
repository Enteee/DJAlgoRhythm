#!/usr/bin/env bash
# The Spotify app's position for the big screen's lyrics, read over MPRIS from
# the caller's session bus and written to OUT four times a second as
# {positionMs, playing, trackId, sampledAtMs}. A file that stops changing means
# this helper or the app is gone, and DJAlgoRhythm falls back to the Web API.
#
#   playback-bridge.sh OUT
#
# The appliance runs it in the kiosk session (desktop.nix), the dev room in
# yours (scripts/dev-room.sh). Needs busctl, jq and coreutils on PATH.
set -euo pipefail

if [[ $# -ne 1 ]]; then
	echo "usage: playback-bridge.sh OUT" >&2
	exit 2
fi

out="$1"
tmp="${out}.tmp"

while true; do
	if properties=$(busctl --user --json=short get-property org.mpris.MediaPlayer2.spotify \
		/org/mpris/MediaPlayer2 org.mpris.MediaPlayer2.Player Position PlaybackStatus Metadata 2>/dev/null); then
		at="$(date +%s%3N)"
		# mpris:trackid is /com/spotify/track/<id> or spotify:track:<id>.
		if jq -cs --argjson at "${at}" '{
				positionMs: ((.[0].data / 1000) | floor),
				playing: (.[1].data == "Playing"),
				trackId: (.[2].data["mpris:trackid"].data // "" | split("/") | last | split(":") | last),
				sampledAtMs: $at
			}' <<<"${properties}" >"${tmp}"; then
			mv -f "${tmp}" "${out}"
		fi
	fi
	sleep 0.25
done
