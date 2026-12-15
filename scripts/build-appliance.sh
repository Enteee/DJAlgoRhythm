#!/usr/bin/env bash
# Build the DJAlgoRhythm appliance image and flash it to a USB stick.
#
#   build-appliance --env .env --device /dev/sdX     build, configure, flash
#   build-appliance --env .env --output stick.img    build and configure only
#
# The env file is copied onto the image's EFI system partition as
# djalgorhythm.env after the build, with mtools: it never enters /nix/store,
# and no mount or root is needed until the final write to the device.
#
# Run it through devenv (`build-appliance ...`), which passes --nixpkgs.
set -euo pipefail

readonly required_keys=(
	DJALGORHYTHM_WIFI_SSID
	DJALGORHYTHM_WIFI_PSK
	DJALGORHYTHM_SPOTIFY_CLIENT_ID
	DJALGORHYTHM_SPOTIFY_CLIENT_SECRET
	DJALGORHYTHM_SPOTIFY_PLAYLIST_ID
	DJALGORHYTHM_LLM_PROVIDER
)

nixpkgs=""
env_file=""
device=""
output=""
assume_yes=false
allow_incomplete=false

usage() {
	cat <<'EOF'
Usage: build-appliance --env FILE (--device /dev/sdX | --output FILE) [options]

Builds the DJAlgoRhythm appliance image (NixOS for an Intel NUC, booted from
the USB stick) and writes FILE onto it as djalgorhythm.env.

  --env FILE           Your DJAlgoRhythm .env: Spotify, LLM and the WiFi
                       (DJALGORHYTHM_WIFI_SSID / DJALGORHYTHM_WIFI_PSK).
  --device DEV         Flash the image to this USB stick. Everything on it is lost.
  --output FILE        Write the image to FILE instead of flashing it.
  --yes                Do not ask before overwriting DEV.
  --allow-incomplete   Build even if the env file misses required keys; the
                       box then shows what is missing until the file is fixed.
  -h, --help           Show this help.
EOF
}

die() {
	echo "build-appliance: $*" >&2
	exit 1
}

while [[ $# -gt 0 ]]; do
	case "$1" in
	--nixpkgs)
		nixpkgs="$2"
		shift 2
		;;
	--env)
		env_file="$2"
		shift 2
		;;
	--device)
		device="$2"
		shift 2
		;;
	--output)
		output="$2"
		shift 2
		;;
	--yes)
		assume_yes=true
		shift
		;;
	--allow-incomplete)
		allow_incomplete=true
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

[[ -n "${nixpkgs}" ]] || die "--nixpkgs is missing; run this through devenv as 'build-appliance'"
[[ -n "${env_file}" ]] || die "--env is required (see --help)"
[[ -r "${env_file}" ]] || die "cannot read ${env_file}"
if [[ -n "${device}" && -n "${output}" ]] || [[ -z "${device}" && -z "${output}" ]]; then
	die "give exactly one of --device or --output"
fi

# env_value KEY: the value of KEY in the env file, unquoted, last one winning,
# read without sourcing the file. It follows systemd's EnvironmentFile= rules,
# which is how the box reads it: in particular `export KEY=...` is not KEY.
env_value() {
	awk -v key="$1" '
		/^[[:space:]]*#/ { next }
		{
			line = $0
			sub(/^[[:space:]]*/, "", line)
			if (index(line, key "=") != 1) next
			value = substr(line, length(key) + 2)
			sub(/[[:space:]]+$/, "", value)
			if (value ~ /^".*"$/ || value ~ /^\047.*\047$/) value = substr(value, 2, length(value) - 2)
			found = value
		}
		END { printf "%s", found }
	' "${env_file}"
}

check_env() {
	local problems=() key value

	for key in "${required_keys[@]}"; do
		value=$(env_value "${key}")
		[[ -n "${value}" ]] || problems+=("${key} is missing or empty")
	done

	value=$(env_value DJALGORHYTHM_WIFI_PSK)
	if [[ -n "${value}" ]] && { [[ ${#value} -lt 8 ]] || [[ ${#value} -gt 63 ]]; }; then
		problems+=("DJALGORHYTHM_WIFI_PSK must be 8 to 63 characters")
	fi

	value=$(env_value DJALGORHYTHM_WIFI_SSID)
	# Bytes, not characters: an emoji SSID counts four per glyph.
	if [[ $(LC_ALL=C; echo "${#value}") -gt 32 ]]; then
		problems+=("DJALGORHYTHM_WIFI_SSID must be at most 32 bytes")
	fi

	if [[ ${#problems[@]} -eq 0 ]]; then
		return
	fi

	printf '  - %s\n' "${problems[@]}" >&2
	if [[ "${allow_incomplete}" == true ]]; then
		echo "build-appliance: continuing anyway (--allow-incomplete)" >&2
	else
		die "${env_file} is incomplete (see above, and the Appliance section of .env.example)"
	fi
}

# check_device: refuse anything that does not look like a USB stick nobody is
# using. A wrong /dev/sdX here destroys a disk, so every check errs on the
# side of refusing.
check_device() {
	[[ -b "${device}" ]] || die "${device} is not a block device"

	local type removable transport root_disk mounted
	type=$(lsblk -dno TYPE "${device}")
	[[ "${type}" == "disk" ]] || die "${device} is a ${type}, not a whole disk (use /dev/sdX, not /dev/sdX1)"

	removable=$(lsblk -dno RM "${device}" | tr -d ' ')
	transport=$(lsblk -dno TRAN "${device}" | tr -d ' ')
	if [[ "${removable}" != "1" && "${transport}" != "usb" ]]; then
		die "${device} is neither removable nor on USB; refusing to overwrite it"
	fi

	root_disk=$(lsblk -no PKNAME "$(findmnt -no SOURCE /)" 2>/dev/null || true)
	if [[ -n "${root_disk}" && "/dev/${root_disk}" == "${device}" ]]; then
		die "${device} holds this computer's root filesystem"
	fi

	mounted=$(lsblk -no MOUNTPOINTS "${device}" | sed '/^$/d' || true)
	if [[ -n "${mounted}" ]]; then
		die "${device} has mounted partitions (${mounted//$'\n'/, }); unmount them first"
	fi
}

confirm_device() {
	lsblk -o NAME,SIZE,MODEL,TRAN,LABEL "${device}"
	echo
	echo "Everything on ${device} will be erased."

	if [[ "${assume_yes}" == true ]]; then
		return
	fi

	local answer
	read -r -p "Type the device name (${device}) to continue: " answer
	[[ "${answer}" == "${device}" ]] || die "aborted"
}

check_env
if [[ -n "${device}" ]]; then
	check_device
fi

repo_root=$(git rev-parse --show-toplevel)
version=$(git -C "${repo_root}" describe --always --dirty 2>/dev/null || echo dev)

echo "Building the appliance image (${version})..."
built=$(nix-build "${repo_root}/appliance" -A image --no-out-link \
	--arg nixpkgs "${nixpkgs}" --argstr version "${version}")
source_image=$(find "${built}" -maxdepth 1 -name '*.raw' -print -quit)
[[ -n "${source_image}" ]] || die "no .raw image in ${built}"

work=$(mktemp -d)
trap 'rm -rf "${work}"' EXIT
image="${work}/djalgorhythm.img"
cp --reflink=auto "${source_image}" "${image}"
chmod u+w "${image}"

# The ESP is the partition labelled djalgo-esp; mtools addresses it by byte
# offset, so nothing has to be mounted.
esp_offset=$(sfdisk --json "${image}" | jq -r '
	.partitiontable as $t
	| $t.partitions[] | select(.name == "djalgo-esp")
	| .start * ($t.sectorsize // 512)')
[[ -n "${esp_offset}" ]] || die "could not find the djalgo-esp partition in the image"

MTOOLS_SKIP_CHECK=1 mcopy -o -i "${image}@@${esp_offset}" "${env_file}" ::djalgorhythm.env
echo "Wrote ${env_file} to the image's ESP as djalgorhythm.env."

if [[ -n "${output}" ]]; then
	mv "${image}" "${output}"
	echo "Image: ${output}"
	exit 0
fi

image_bytes=$(stat -c %s "${image}")
device_bytes=$(lsblk -bdno SIZE "${device}")
if [[ "${image_bytes}" -gt "${device_bytes}" ]]; then
	die "the image ($((image_bytes / 1024 / 1024)) MiB) does not fit on ${device} ($((device_bytes / 1024 / 1024)) MiB)"
fi

confirm_device

# No partprobe afterwards: the kernel rereads the table when the device is
# closed, and a stick that is about to be unplugged gains nothing from it.
sudo dd if="${image}" of="${device}" bs=4M conv=fsync oflag=direct status=progress
sync

echo
echo "Done. Boot the NUC from ${device}: on first start, log into the Spotify app"
echo "and press Connect Spotify on the big screen."
