#!/usr/bin/env bash
# Boot the real appliance image in QEMU with UEFI firmware, as a NUC would.
#
#   appliance-vm --env .env
#
# The VM gets an upstream through QEMU's user networking but no WiFi card, so
# hostapd waits and the captive portal is idle; everything else -- the desktop,
# the big screen, the Spotify app and the Spotify login -- works as on the box.
# The disk is a throwaway copy, so every run starts from a fresh stick.
#
# Run it through devenv (`appliance-vm ...`), which passes --nixpkgs and --ovmf.
set -euo pipefail

nixpkgs=""
ovmf=""
env_file=""
memory=4096

usage() {
	cat <<'EOF'
Usage: appliance-vm --env FILE [--memory MIB]

Builds the appliance image with FILE as its djalgorhythm.env and boots it in
QEMU with UEFI firmware. Spotify's redirect works inside the VM's browser.
EOF
}

die() {
	echo "appliance-vm: $*" >&2
	exit 1
}

while [[ $# -gt 0 ]]; do
	case "$1" in
	--nixpkgs)
		nixpkgs="$2"
		shift 2
		;;
	--ovmf)
		ovmf="$2"
		shift 2
		;;
	--env)
		env_file="$2"
		shift 2
		;;
	--memory)
		memory="$2"
		shift 2
		;;
	-h | --help)
		usage
		exit 0
		;;
	*)
		usage >&2
		die "unknown argument: $1"
		;;
	esac
done

[[ -n "${nixpkgs}" && -n "${ovmf}" ]] || die "run this through devenv as 'appliance-vm'"
[[ -n "${env_file}" ]] || die "--env is required"

script_dir=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
work=$(mktemp -d)
trap 'rm -rf "${work}"' EXIT

"${script_dir}/build-appliance.sh" --nixpkgs "${nixpkgs}" --env "${env_file}" \
	--output "${work}/stick.img" --allow-incomplete

# Room to grow into, as a real stick has: the first boot resizes the root.
qemu-img resize -f raw "${work}/stick.img" 16G >/dev/null
cp "${ovmf}/FV/OVMF_VARS.fd" "${work}/vars.fd"
chmod u+w "${work}/vars.fd"

accel=()
if [[ -w /dev/kvm ]]; then
	accel=(-enable-kvm -cpu host)
fi

qemu-system-x86_64 \
	"${accel[@]}" \
	-machine q35 \
	-m "${memory}" \
	-smp 2 \
	-drive "if=pflash,format=raw,readonly=on,file=${ovmf}/FV/OVMF_CODE.fd" \
	-drive "if=pflash,format=raw,file=${work}/vars.fd" \
	-drive "file=${work}/stick.img,format=raw,if=none,id=stick" \
	-device qemu-xhci -device usb-storage,drive=stick,removable=on \
	-device virtio-vga \
	-display gtk \
	-device usb-tablet \
	-nic user,model=virtio-net-pci \
	-audiodev pipewire,id=audio -device intel-hda -device hda-duplex,audiodev=audio
