#!/usr/bin/env bash
# Boot the real appliance image in QEMU with UEFI firmware, as a NUC would.
#
#   appliance-vm --env .env               the live stick
#   appliance-vm --env .env --installer   the installer, onto a blank NVMe disk,
#                                         then the installed disk on its own
#
# It asks for the disk password like build-appliance; type it again at the
# boot prompt in the VM window.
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
installer=false

usage() {
	cat <<'EOF'
Usage: appliance-vm --env FILE [--installer] [--memory MIB]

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
	--installer)
		installer=true
		shift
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
cache="${XDG_CACHE_HOME:-${HOME}/.cache}/djalgorhythm-appliance"
mkdir -p "${cache}"
work=$(mktemp -d "${cache}/vm.XXXXXX")
trap 'rm -rf "${work}"' EXIT

medium_args=()
if [[ "${installer}" == true ]]; then
	medium_args=(--installer)
fi

"${script_dir}/build-appliance.sh" --nixpkgs "${nixpkgs}" --env "${env_file}" \
	--output "${work}/stick.img" --allow-incomplete "${medium_args[@]}"

# A 16G stick, grown the way build-appliance grows a real one.
qemu-img resize -f raw "${work}/stick.img" 16G >/dev/null
tools=$(nix-build "${script_dir}/../appliance" -A seal --no-out-link --arg nixpkgs "${nixpkgs}")
"${tools}/bin/grow-root" "${work}/stick.img"
cp "${ovmf}/FV/OVMF_VARS.fd" "${work}/vars.fd"
chmod u+w "${work}/vars.fd"

accel=()
if [[ -w /dev/kvm ]]; then
	accel=(-enable-kvm -cpu host)
fi

# run_vm DRIVE_ARGS...: one NUC boot, with the given disks.
run_vm() {
	qemu-system-x86_64 \
		"${accel[@]}" \
		-machine q35 \
		-m "${memory}" \
		-smp 2 \
		-drive "if=pflash,format=raw,readonly=on,file=${ovmf}/FV/OVMF_CODE.fd" \
		-drive "if=pflash,format=raw,file=${work}/vars.fd" \
		-device qemu-xhci \
		"$@" \
		-device virtio-vga \
		-display gtk \
		-device usb-tablet \
		-nic user,model=virtio-net-pci \
		-audiodev pipewire,id=audio -device intel-hda -device hda-duplex,audiodev=audio
}

stick=(-drive "file=${work}/stick.img,format=raw,if=none,id=stick" -device "usb-storage,drive=stick,removable=on")

if [[ "${installer}" != true ]]; then
	run_vm "${stick[@]}"
	exit 0
fi

# The installer wants exactly one internal disk; it powers the VM off when done.
qemu-img create -q -f qcow2 "${work}/nvme.qcow2" 64G
nvme=(-drive "file=${work}/nvme.qcow2,format=qcow2,if=none,id=nvme" -device "nvme,serial=djalgo,drive=nvme")
run_vm "${stick[@]}" "${nvme[@]}"
echo "The installer is done; booting the installed disk on its own."
run_vm "${nvme[@]}"
