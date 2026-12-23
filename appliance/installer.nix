# The installer medium: boots like the live stick (asking for the password),
# then installs the appliance onto the NUC's internal disk without further
# questions and powers off.
#
# It carries the installed system (the "disk" medium, partition labels
# djalgo-disk-*) in its store, so installing is copying: partition, encrypt
# with the same password, copy the disk system's closure and the env file,
# put systemd-boot and the disk system's UKI on the new ESP.
#
# The password is not stored anywhere: systemd caches what was typed at boot
# in the kernel keyring for a few minutes, and the installer reads it from
# there right away. Only if that cache is gone does it ask again.
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.djalgorhythm.appliance;
  target = cfg.installTarget;
  closure = pkgs.closureInfo { rootPaths = [ target.system ]; };
  efiArch = pkgs.stdenv.hostPlatform.efiArch;

  install = pkgs.writeShellApplication {
    name = "djalgorhythm-install";
    runtimeInputs = with pkgs; [
      coreutils
      util-linux
      cryptsetup
      e2fsprogs
      dosfstools
      efibootmgr
      gnugrep
      gawk
      systemd
      kmod
      lvm2
      mdadm
    ];
    text = ''
      say() { printf '\n==> %s\n' "$*"; }
      fail() {
        printf '\n!!! %s\n' "$*"
        printf '!!! Nothing was powered off; the stick can be removed.\n'
        exit 1
      }

      printf '\033[H\033[2J\033[3J' # clear the console; no ncurses needed
      printf 'DJAlgoRhythm installer\n'

      # The password typed at boot, while systemd still has it cached.
      run=/run/djalgorhythm-install
      install -d -m 0700 "$run"
      password="$run/password"
      trap 'rm -f "$password"' EXIT
      if ! systemd-ask-password --no-tty --accept-cached --keyname=cryptsetup \
        "The stick's password" >"$password" 2>/dev/null || [[ ! -s "$password" ]]; then
        printf '\nThe password from boot is no longer cached.\n'
        systemd-ask-password --keyname=cryptsetup \
          "Password for the internal disk (the same as the stick's):" >"$password"
      fi
      truncate -s -1 "$password" 2>/dev/null || true # drop the trailing newline
      [[ -s "$password" ]] || fail "No password."

      say "Looking for the internal disk"
      stick=$(lsblk -no PKNAME "$(readlink -f /dev/disk/by-partlabel/${cfg.labels.root})")
      mapfile -t candidates < <(lsblk -dnbo NAME,TYPE,TRAN,RM,SIZE |
        awk -v stick="$stick" '$2 == "disk" && $3 != "usb" && $4 == "0" && $1 != stick && $5 >= 32e9 && $1 !~ /^(loop|zram|sr|ram)/ { print $1 }')
      if [[ ''${#candidates[@]} -ne 1 ]]; then
        lsblk -do NAME,SIZE,TRAN,RM,MODEL
        fail "Expected exactly one internal disk of at least 32 GB, found ''${#candidates[@]}. Not installing."
      fi
      disk=/dev/''${candidates[0]}
      lsblk -do NAME,SIZE,MODEL,TRAN "$disk"

      printf '\nEverything on %s will be erased.\n' "$disk"
      for second in $(seq 15 -1 1); do
        printf '\rInstalling in %2d s -- press any key to abort. ' "$second"
        if read -r -s -n 1 -t 1 _; then
          printf '\n'
          fail "Aborted; %s was not touched." "$disk"
        fi
      done
      printf '\n'

      # A disk that held another system is often still in use: Linux activates
      # LVM volumes and RAID arrays it finds at boot, and they hold the disk's
      # partitions. Release everything built on top of it, innermost first.
      say "Releasing what still uses $disk"
      mapfile -t layers < <(lsblk -lnpo NAME,TYPE "$disk" | tac)
      for layer in "''${layers[@]}"; do
        read -r name type <<<"$layer"
        swapoff "$name" 2>/dev/null || true
        umount -R "$name" 2>/dev/null || true
        case "$type" in
          lvm | crypt | dm) dmsetup remove --retry "$name" 2>/dev/null || true ;;
          raid*) mdadm --stop "$name" 2>/dev/null || true ;;
          *) ;;
        esac
      done
      udevadm settle
      if lsblk -lnpo NAME,TYPE "$disk" | awk '$2 != "disk" && $2 != "part" { found = 1 } END { exit !found }'; then
        lsblk -o NAME,TYPE,MOUNTPOINTS "$disk"
        fail "Something on $disk is still in use; not installing."
      fi

      say "Partitioning $disk"
      for part in $(lsblk -lnpo NAME,TYPE "$disk" | awk '$2 == "part" { print $1 }'); do
        wipefs -a "$part" >/dev/null
      done
      wipefs -a "$disk" >/dev/null
      sfdisk --quiet --wipe always "$disk" <<'PARTITIONS'
      label: gpt
      size=1GiB, type=uefi, name="${target.labels.esp}"
      type=linux, name="${target.labels.root}"
      PARTITIONS
      udevadm settle
      esp=/dev/disk/by-partlabel/${target.labels.esp}
      root=/dev/disk/by-partlabel/${target.labels.root}
      [[ -b "$esp" && -b "$root" ]] || fail "The new partitions did not appear."

      say "Encrypting the root with the stick's password"
      cryptsetup luksFormat --type luks2 --batch-mode --key-file "$password" "$root"
      cryptsetup open --key-file "$password" --allow-discards "$root" djalgo-install
      rm -f "$password"
      mapper=/dev/mapper/djalgo-install
      # Its own mount point: /mnt does not exist on this system.
      target=$run/target
      mkdir -p "$target"
      trap 'umount -R "$target" 2>/dev/null; cryptsetup close djalgo-install 2>/dev/null; rm -f "$password"' EXIT

      mkfs.ext4 -q -L djalgo-root "$mapper"
      mount -o noatime "$mapper" "$target"

      say "Copying the system (this takes a few minutes)"
      mkdir -p "$target"/nix/store "$target"/nix/var/nix/profiles
      total=$(wc -l < ${closure}/store-paths)
      count=0
      while read -r path; do
        cp -a "$path" "$target"/nix/store/
        count=$((count + 1))
        if (( count % 200 == 0 )); then
          printf '  %d of %d\n' "$count" "$total"
        fi
      done < ${closure}/store-paths
      ln -sfn ${target.system} "$target"/nix/var/nix/profiles/system

      say "Copying the configuration"
      install -d -m 0700 "$target"${dirOf cfg.envFile}
      install -m 0600 ${cfg.envFile} "$target"${cfg.envFile}

      say "Installing the boot loader"
      mkfs.vfat -n DJALGO-ESP "$esp" >/dev/null
      mkdir -p "$target"/boot
      mount "$esp" "$target"/boot
      install -D -m 0644 ${pkgs.systemd}/lib/systemd/boot/efi/systemd-boot${efiArch}.efi \
        "$target"/boot/EFI/BOOT/BOOT${lib.toUpper efiArch}.EFI
      install -D -m 0644 ${target.uki} "$target"/boot/EFI/Linux/${baseNameOf target.uki}
      install -D -m 0644 ${pkgs.writeText "loader.conf" "timeout 0\n"} "$target"/boot/loader/loader.conf
      # A firmware entry for the disk; the fallback path above boots it too
      # where the firmware ignores entries.
      modprobe efivarfs 2>/dev/null || true
      efibootmgr --quiet --create --disk "$disk" --part 1 --label DJAlgoRhythm \
        --loader '\EFI\BOOT\BOOT${lib.toUpper efiArch}.EFI' || printf '  (no firmware entry; the fallback path will do)\n'

      say "Finishing"
      sync
      umount -R "$target"
      cryptsetup close djalgo-install
      trap - EXIT

      printf '\nInstalled. Remove the stick; the NUC powers off in 10 s\n'
      printf 'and boots DJAlgoRhythm from its own disk next time.\n'
      sleep 10
      systemctl poweroff
    '';
  };
in
{
  options.djalgorhythm.appliance.installTarget = {
    system = lib.mkOption {
      type = lib.types.package;
      description = "The installed system's toplevel (the disk medium).";
    };
    uki = lib.mkOption {
      type = lib.types.path;
      description = "The installed system's unified kernel image.";
    };
    labels = lib.mkOption {
      type = lib.types.attrsOf lib.types.str;
      description = "The installed system's partition labels.";
    };
  };

  config = {
    # The disk system rides along in this medium's store.
    system.extraDependencies = [
      target.system
      closure
    ];

    # Nothing of the party runs while installing.
    services.greetd.enable = lib.mkForce false;
    systemd.services.djalgorhythm.enable = false;
    systemd.services.hostapd.enable = false;
    systemd.services.djalgorhythm-netd.enable = false;

    # On the console, which on the NUC is the HDMI screen and keyboard.
    systemd.services.djalgorhythm-install = {
      description = "Install DJAlgoRhythm onto the internal disk";
      wantedBy = [ "multi-user.target" ];
      after = [
        "systemd-user-sessions.service"
        "local-fs.target"
      ];
      conflicts = [
        "getty@tty1.service"
        "autovt@tty1.service"
      ];
      serviceConfig = {
        Type = "oneshot";
        ExecStart = lib.getExe install;
        StandardInput = "tty";
        StandardOutput = "tty";
        StandardError = "tty";
        TTYPath = "/dev/console";
        TTYReset = true;
      };
    };
  };
}
