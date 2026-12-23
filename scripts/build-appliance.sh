#!/usr/bin/env bash
# Build a DJAlgoRhythm appliance stick and flash it.
#
#   build-appliance --env .env --device /dev/sdX                live stick
#   build-appliance --env .env --device /dev/sdX --installer    installer stick
#   build-appliance --device /dev/sdX --wiper                   wiper stick
#   build-appliance --env .env --output stick.img [...]         image file only
#
# The live stick is the appliance itself; the installer stick installs it onto
# the NUC's internal disk without questions and powers off. Both have an
# encrypted root holding the env file (the API keys): this script asks for a
# password, and seals a copy of the built image with it and the env file
# (appliance/seal.nix). Neither the password nor the env ever enters
# /nix/store, and no root is needed until the final write to the device.
#
# Everything that asks something comes first (the device, the disk password,
# sudo), so the long build afterwards runs unattended: the sudo credential is
# refreshed in the background until the write is done.
#
# The wiper stick is not the appliance: it erases every disk of the machine it
# boots on except itself (random overwrite, then the drive's own secure erase)
# and powers off. It needs no env file and no password (appliance/wiper.nix).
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
installer=false
wiper=false
password_file=""

usage() {
	cat <<'EOF'
Usage: build-appliance --env FILE (--device /dev/sdX | --output FILE) [options]
       build-appliance --wiper (--device /dev/sdX | --output FILE) [--yes]

Builds a DJAlgoRhythm appliance stick (NixOS for an Intel NUC): the live stick,
or with --installer one that installs the appliance onto the NUC's internal
disk. Its root is encrypted with a password you choose, and holds FILE.

  --env FILE           Your DJAlgoRhythm .env: Spotify, LLM and the WiFi
                       (DJALGORHYTHM_WIFI_SSID / DJALGORHYTHM_WIFI_PSK).
  --device DEV         Flash the image to this USB stick. Everything on it is lost.
  --output FILE        Write the image to FILE instead of flashing it.
  --installer          Build the installer stick instead of the live stick.
  --wiper              Build a stick that ERASES EVERY DISK of the machine it
                       boots on (7 random passes, then the drive's own secure
                       erase where it has one) and powers off. No DJAlgoRhythm,
                       no --env, no password.
  --password-file F    Read the disk password from F instead of asking.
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
	--installer)
		installer=true
		shift
		;;
	--wiper)
		wiper=true
		shift
		;;
	--password-file)
		password_file="$2"
		shift 2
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
if [[ "${wiper}" == true ]]; then
	[[ "${installer}" == false ]] || die "--wiper and --installer exclude each other"
	[[ -z "${env_file}" && -z "${password_file}" ]] || die "the wiper stick takes no --env and no --password-file"
else
	[[ -n "${env_file}" ]] || die "--env is required (see --help)"
	[[ -r "${env_file}" ]] || die "cannot read ${env_file}"
fi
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
	echo "Everything on ${device} will be erased and replaced by the ${medium} stick."

	if [[ "${assume_yes}" == true ]]; then
		return
	fi

	local answer
	read -r -p "Type the device name (${device}) to continue: " answer
	[[ "${answer}" == "${device}" ]] || die "aborted"
}

# device_identity: what tells this stick from another one put in its place.
device_identity() {
	lsblk -dno SERIAL,MODEL,SIZE "${device}" | tr -s ' '
}

# hold_sudo: ask for sudo now and keep the credential fresh until the script
# exits, so the write at the end does not stop and wait for a password the
# user, who walked away from the build, is not there to type.
keeper=""
hold_sudo() {
	sudo -v -p "Password for sudo (to write ${device} at the end): " || die "sudo is needed to write ${device}"
	(
		while sleep 60; do
			sudo -n -v 2>/dev/null || exit 0
		done
	) &
	keeper=$!
}

cleanup() {
	if [[ -n "${keeper}" ]]; then
		kill "${keeper}" 2>/dev/null || true
	fi
	rm -rf "${work}"
}

if [[ "${wiper}" == false ]]; then
	check_env
fi
if [[ -n "${device}" ]]; then
	check_device
fi

repo_root=$(git rev-parse --show-toplevel)
version=$(git -C "${repo_root}" describe --always --dirty 2>/dev/null || echo dev)

medium=live
if [[ "${installer}" == true ]]; then
	medium=installer
elif [[ "${wiper}" == true ]]; then
	medium=wiper
fi

# Big files (the image twice over while sealing) go to the user's cache rather
# than /tmp, which is often a small tmpfs.
cache="${XDG_CACHE_HOME:-${HOME}/.cache}/djalgorhythm-appliance"
mkdir -p "${cache}"
work=$(mktemp -d "${cache}/build.XXXXXX")
trap cleanup EXIT
chmod 0700 "${work}"

# ask_password: the disk password into ${work}/password, asked twice unless
# --password-file gives it. The boot prompt uses a US keyboard layout.
ask_password() {
	local first second
	if [[ -n "${password_file}" ]]; then
		[[ -s "${password_file}" ]] || die "${password_file} is empty"
		# Without a trailing newline, as typed at the boot prompt.
		tr -d '\n' <"${password_file}" >"${work}/password"
		return
	fi

	echo "Choose the password for the encrypted ${medium} stick."
	echo "It is asked on every boot, with a US keyboard layout: on a Swiss or German"
	echo "keyboard, avoid y, z and symbols, or type them where they are on a US one."
	read -r -s -p "Password: " first
	echo
	read -r -s -p "Again: " second
	echo
	[[ -n "${first}" ]] || die "the password is empty"
	[[ "${first}" == "${second}" ]] || die "the passwords differ"
	printf '%s' "${first}" >"${work}/password"
}

if [[ -n "${device}" ]]; then
	confirm_device
	identity=$(device_identity)
fi
if [[ "${wiper}" == false ]]; then
	ask_password
	chmod 0600 "${work}/password"
fi
if [[ -n "${device}" ]]; then
	hold_sudo
	echo "Nothing more to answer: the stick is written when the build is done."
fi

echo "Building the ${medium} image (${version})..."
built=$(nix-build "${repo_root}/appliance" -A "images.${medium}" --no-out-link \
	--arg nixpkgs "${nixpkgs}" --argstr version "${version}")
source_image=$(find "${built}" -maxdepth 1 -name '*.raw' -print -quit)
[[ -n "${source_image}" ]] || die "no .raw image in ${built}"
seal=$(nix-build "${repo_root}/appliance" -A seal --no-out-link --arg nixpkgs "${nixpkgs}")

image="${work}/djalgorhythm-${medium}.img"
cp --reflink=auto "${source_image}" "${image}"
chmod u+w "${image}"

# The env file and the password go into the image here, never into the store.
# The wiper holds nothing secret and is written as built.
if [[ "${wiper}" == false ]]; then
	"${seal}/bin/seal-image" "${image}" "${env_file}" "${work}/password"
	rm -f "${work}/password"
fi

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

# The stick was confirmed before the build; make sure it is still the same
# one, and still unused, before overwriting it.
check_device
current=$(device_identity)
[[ "${current}" == "${identity}" ]] || die "${device} is no longer the stick you confirmed; nothing was written"

# No partprobe afterwards: the kernel rereads the table when the device is
# closed, and a stick that is about to be unplugged gains nothing from it.
sudo dd if="${image}" of="${device}" bs=4M conv=fsync oflag=direct status=progress
sync

# The root partition takes the rest of the stick; the encrypted volume follows
# it and the system grows its filesystem into the space on first boot. The
# wiper needs no room and is left as built.
if [[ "${wiper}" == false ]]; then
	sudo "${seal}/bin/grow-root" "${device}"
	sync
fi

echo
if [[ "${wiper}" == true ]]; then
	echo "Done. Booting a machine from ${device} ERASES ALL ITS DISKS after a 30 second"
	echo "countdown (any key aborts): 7 random passes, then the drives' own secure erase,"
	echo "then it powers off. No password is asked. Label the stick."
elif [[ "${installer}" == true ]]; then
	echo "Done. Boot the NUC from ${device} and type the password: after a 15 second"
	echo "countdown it installs DJAlgoRhythm onto its internal disk and powers off."
	echo "Remove the stick; from then on the NUC asks for the same password at boot."
else
	echo "Done. Boot the NUC from ${device} and type the password. On first start, log"
	echo "into the Spotify app and press Connect Spotify on the big screen."
fi
