#!/usr/bin/env bash
# The party box on this machine, one process per subcommand, for `devenv up`:
#
#   backend    DJAlgoRhythm on 127.0.0.1:8080, wired like the appliance
#   ui         the Vite dev server on 127.0.0.1:5173, proxying to the backend
#   screen     the big screen in a Chromium app window, opened as admin, with
#              the "DJAlgoRhythm visuals" source its background listens to
#   playback   the Spotify app's position over MPRIS, for the lyrics
#
# DJALGO_DEV=real (the default) runs the real backend with .env; DJALGO_DEV=fake
# runs the staged party from scripts/screenshots instead, which needs no
# Spotify, AI or internet. State lives in $DEVENV_STATE/dev-room.
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
state="${DEVENV_STATE:-${root}/.devenv/state}/dev-room"
mode="${DJALGO_DEV:-real}"

backend_url="http://127.0.0.1:8080"
ui_url="http://127.0.0.1:5173"
invites="${state}/invites.json"

die() {
	echo "dev-room: $*" >&2
	exit 1
}

case "${mode}" in
real | fake) ;;
*) die "DJALGO_DEV must be real or fake, not '${mode}'" ;;
esac

mkdir -p "${state}"
chmod 700 "${state}"
cd "${root}"

# The appliance mints one per box; this one per checkout. Fixed, so the screen's
# cookie survives a backend restart and the open window simply reconnects.
session_secret() {
	local file="${state}/session-secret"
	if [[ ! -s "${file}" ]]; then
		(umask 077 && head -c 32 /dev/urandom | base64 >"${file}")
	fi
	cat "${file}"
}

backend() {
	# A fresh run mints fresh invite tokens; the screen waits for those.
	rm -f "${invites}"

	if [[ "${mode}" == fake ]]; then
		exec go run -tags screenshots ./scripts/screenshots \
			-serve -photos=false -addr 127.0.0.1:8080 -invite-file "${invites}"
	fi

	[[ -f .env ]] || die "no .env: copy .env.example and fill in Spotify and the AI, or run DJALGO_DEV=fake devenv up"

	local secret
	secret="$(session_secret)"

	# Spotify only accepts plain http on loopback.
	export DJALGORHYTHM_SPOTIFY_REDIRECT_URL="${backend_url}/callback"

	exec go run ./cmd/djalgorhythm --config .env \
		--server-host 127.0.0.1 \
		--server-port 8080 \
		--public-url "${backend_url}" \
		--webchat-open-join \
		--webchat-invite-file "${invites}" \
		--webchat-session-secret "${secret}" \
		--playback-state-file "${state}/playback.json" \
		--queue-db "${state}/state.db" \
		--log-level debug
}

ui() {
	cd internal/chat/webchat/ui
	pnpm install --frozen-lockfile
	exec pnpm dev --host 127.0.0.1 --port 5173 --strictPort
}

# visuals_source offers what this machine's speakers play as a microphone
# named "DJAlgoRhythm visuals", for as long as the screen runs: the appliance
# gets it from its PipeWire config (appliance/desktop.nix), this desktop from
# a pw-loopback with the same properties. The big screen listens to that
# source by name and to nothing else, so without it the background only
# breathes. Prints the loopback's PID, or nothing when there is none to stop.
visuals_source() {
	if ! command -v pw-loopback >/dev/null || ! command -v pw-dump >/dev/null; then
		echo "dev-room: no PipeWire tools; the background will not hear the music" >&2
		return
	fi

	if pw-dump 2>/dev/null | jq -e 'any(.[]; .info.props["media.class"]? == "Audio/Source"
		and .info.props["node.description"]? == "DJAlgoRhythm visuals")' >/dev/null; then
		echo "dev-room: a DJAlgoRhythm visuals source already exists; using it" >&2
		return
	fi

	pw-loopback -n djalgorhythm-visuals-dev \
		--capture-props='{ node.name=djalgorhythm-visuals-capture audio.position=[FL FR]
			stream.capture.sink=true node.passive=true }' \
		--playback-props='{ node.name=djalgorhythm-visuals node.description="DJAlgoRhythm visuals"
			media.class=Audio/Source audio.position=[FL FR] }' >/dev/null 2>&1 &
	echo "dev-room: the background listens to the default output" >&2
	echo $!
}

screen() {
	echo "dev-room: waiting for the backend's invite links and the UI dev server"
	until [[ -s "${invites}" ]] && curl -sf -o /dev/null "${ui_url}/chat/"; do
		sleep 1
	done

	# The links name the backend's address; the screen goes through Vite.
	local path
	path="$(jq -r .admin "${invites}" | sed -E 's#^https?://[^/]+##')"

	# A library path meant for this shell's tools would load libraries built
	# against another glibc into Chromium.
	unset LD_LIBRARY_PATH

	# Globals, not locals: the EXIT trap runs after screen() has returned.
	loopback="$(visuals_source)"
	# Not exec, so the loopback goes when the screen does.
	trap '[[ -n "${loopback}" ]] && kill "${loopback}" 2>/dev/null; kill "${browser:-}" 2>/dev/null' EXIT
	trap 'exit 0' INT TERM

	# The same flags as the kiosk (appliance/desktop.nix), but whatever display
	# server this desktop has. The microphone prompt (the visuals and the lyrics
	# check listen to the music) is answered once and kept in the profile.
	"${CHROMIUM:-chromium}" \
		--user-data-dir="${state}/kiosk" \
		--ozone-platform-hint=auto \
		--no-first-run \
		--no-default-browser-check \
		--noerrdialogs \
		--disable-session-crashed-bubble \
		--hide-crash-restore-bubble \
		--password-store=basic \
		--autoplay-policy=no-user-gesture-required \
		--ignore-gpu-blocklist \
		--enable-gpu-rasterization \
		--enable-zero-copy \
		--app="${ui_url}${path}&next=/chat/screen" &
	browser=$!
	wait "${browser}"
}

playback() {
	if [[ "${mode}" == fake ]]; then
		echo "dev-room: the fake party plays its own song; no playback bridge"
		exit 0
	fi
	exec bash appliance/playback-bridge.sh "${state}/playback.json"
}

case "${1:-}" in
backend | ui | screen | playback) "$1" ;;
*) die "usage: dev-room.sh backend|ui|screen|playback" ;;
esac
