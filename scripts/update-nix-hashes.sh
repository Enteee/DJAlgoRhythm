#!/usr/bin/env bash
# Refresh the fixed-output hashes in nix/package.nix after go.sum or
# pnpm-lock.yaml changed.
#
# Each hash is reset to a placeholder, the derivation that depends on it is
# built, and the hash Nix reports is written back. The pnpm hash goes first
# because the Go build cannot start without the frontend.
#
# Usage: update-nix-hashes --nixpkgs <path-to-nixpkgs>
set -euo pipefail

readonly package_file="nix/package.nix"
readonly placeholder="sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

nixpkgs=""

while [[ $# -gt 0 ]]; do
	case "$1" in
	--nixpkgs)
		nixpkgs="$2"
		shift 2
		;;
	*)
		echo "Unknown argument: $1" >&2
		exit 2
		;;
	esac
done

if [[ -z "${nixpkgs}" ]]; then
	echo "Usage: $0 --nixpkgs <path-to-nixpkgs>" >&2
	exit 2
fi

repo_root=$(git rev-parse --show-toplevel)
cd "${repo_root}"

# refresh <attribute holding the hash> <nix-build attribute path>
refresh() {
	local key="$1" attr="$2" output got

	# Only the line carrying this key; the other hash stays as it is.
	sed -i -E "s|(${key} = )\"sha256-[^\"]*\";|\1\"${placeholder}\";|" "${package_file}"

	if output=$(nix-build --no-out-link -E "(import ${nixpkgs} { }).callPackage ./${package_file} { }" \
		${attr:+-A "${attr}"} 2>&1); then
		# A placeholder can never match, so a success means the hash is unused.
		echo "Building with a placeholder ${key} succeeded; is it still referenced?" >&2
		exit 1
	fi

	got=$(grep -oE 'got: +sha256-[A-Za-z0-9+/=]+' <<<"${output}" | awk 'NR == 1 {print $2}' || true)
	if [[ -z "${got}" ]]; then
		echo "${output}" >&2
		echo "Could not read the ${key} hash from the build output above." >&2
		exit 1
	fi

	sed -i -E "s|(${key} = )\"${placeholder}\";|\1\"${got}\";|" "${package_file}"
	echo "${key}: ${got}"
}

refresh hash frontend
refresh vendorHash ""

echo "Building the package with the new hashes..."
nix-build --no-out-link -E "(import ${nixpkgs} { }).callPackage ./${package_file} { }"
