# seal-image IMAGE ENV PASSWORD_FILE
# grow-root DEVICE_OR_IMAGE
#
# Turns a built (unencrypted) appliance image into one whose root is a LUKS2
# volume holding the env file, in place and without root privileges:
#
#   1. copy the root partition out of the image,
#   2. write the env file into its ext4 with debugfs (no mount),
#   3. shrink the filesystem by 32 MiB, the room the LUKS header takes,
#   4. encrypt it in place (cryptsetup's offline reencryption runs entirely in
#      userspace; its lock lives in root-only /run, hence --disable-locks on a
#      file nothing else can see),
#   5. write it back into the image.
#
# The password never touches /nix/store: build-appliance passes a temporary
# file, and only the VM tests seal with a fixed test password.
#
# grow-root then stretches the root partition over the whole stick (or image
# file) once it is written: the LUKS2 data area follows the partition, and
# the live system grows its filesystem into it on first boot. Done here, at
# write time, because in the booting system udev re-reads the partition table
# under systemd-cryptsetup's feet.
{
  symlinkJoin,
  writeShellApplication,
  coreutils,
  cryptsetup,
  e2fsprogs,
  util-linux,
  jq,
}:
let
  seal = writeShellApplication {
    name = "seal-image";
    runtimeInputs = [
      coreutils
      cryptsetup
      e2fsprogs
      util-linux
      jq
    ];
    text = ''
      if [[ $# -ne 3 ]]; then
        echo "usage: seal-image IMAGE ENV PASSWORD_FILE" >&2
        exit 2
      fi
      image=$1
      env_file=$2
      password_file=$3
      secrets=/var/lib/djalgorhythm-secrets
      header_bytes=$((32 * 1024 * 1024))

      # The root is the partition labelled djalgo-root (live and installer media).
      read -r start size sector < <(sfdisk --json "$image" | jq -r '
        .partitiontable as $t
        | $t.partitions[] | select(.name == "djalgo-root")
        | "\(.start) \(.size) \($t.sectorsize // 512)"')
      if [[ -z "''${start:-}" ]]; then
        echo "seal-image: no djalgo-root partition in $image" >&2
        exit 1
      fi

      work=$(mktemp -d --tmpdir="$(dirname "$image")" seal.XXXXXX)
      trap 'rm -rf "$work"' EXIT
      root="$work/root.img"

      echo "Copying the root partition out..."
      dd if="$image" of="$root" bs="$sector" skip="$start" count="$size" status=none

      if cryptsetup isLuks "$root"; then
        echo "seal-image: $image is already sealed" >&2
        exit 1
      fi

      echo "Writing the env file into it..."
      for dir in /var /var/lib "$secrets"; do
        debugfs -w -R "mkdir $dir" "$root" >/dev/null 2>&1 || true
      done
      debugfs -w -R "rm $secrets/djalgorhythm.env" "$root" >/dev/null 2>&1 || true
      debugfs -w -R "write $env_file $secrets/djalgorhythm.env" "$root" >/dev/null
      for field in "mode 0100600" "uid 0" "gid 0"; do
        debugfs -w -R "set_inode_field $secrets/djalgorhythm.env $field" "$root" >/dev/null
      done
      for field in "mode 040700" "uid 0" "gid 0"; do
        debugfs -w -R "set_inode_field $secrets $field" "$root" >/dev/null
      done

      echo "Making room for the LUKS header..."
      e2fsck -fy "$root" >/dev/null || [[ $? -le 1 ]]
      bytes=$((size * sector))
      resize2fs "$root" "$(((bytes - header_bytes) / 1024))K" >/dev/null

      echo "Encrypting (this takes a while)..."
      cryptsetup reencrypt --encrypt --type luks2 --reduce-device-size 32M \
        --key-file "$password_file" --batch-mode --disable-locks "$root"

      echo "Writing it back..."
      dd if="$root" of="$image" bs="$sector" seek="$start" conv=notrunc status=none
      sync
      echo "Sealed $image."
    '';
  };

  grow = writeShellApplication {
    name = "grow-root";
    runtimeInputs = [
      util-linux
      jq
    ];
    text = ''
      if [[ $# -ne 1 ]]; then
        echo "usage: grow-root DEVICE_OR_IMAGE" >&2
        exit 2
      fi
      target=$1

      number=$(sfdisk --json "$target" | jq -r '
        .partitiontable.partitions | to_entries[]
        | select(.value.name == "djalgo-root") | .key + 1')
      if [[ -z "$number" ]]; then
        echo "grow-root: no djalgo-root partition on $target" >&2
        exit 1
      fi

      # The backup GPT header first moves to the real end, then the root
      # partition takes everything after the ESP.
      sfdisk --quiet --relocate gpt-bak-std "$target"
      echo ', +' | sfdisk --quiet -N "$number" "$target"
    '';
  };
in
symlinkJoin {
  name = "djalgorhythm-media-tools";
  paths = [
    seal
    grow
  ];
}
