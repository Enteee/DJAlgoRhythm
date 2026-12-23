# The wiper stick: a minimal NixOS that boots, erases every disk of the
# machine except itself, and powers off. No DJAlgoRhythm, no password, no env
# file -- it is for handing a NUC back clean, or for clearing an old system
# off it before the installer runs.
#
# Its own partition labels (djalgo-wipe-*) are how it tells itself apart
# from the disks it erases; a live or installer stick plugged in next to it is
# just another disk and is erased too.
#
# Erasing a disk: release whatever the kernel built on it (LVM, RAID, dm),
# overwrite it with random data `passes` times (shred), then let the drive
# erase itself where its firmware can (NVMe sanitize or secure format, ATA
# Security Erase) -- on an SSD an overwrite cannot reach blocks the
# controller has remapped -- discard all blocks, and zero both ends so the
# disk reads as blank. A drive without a firmware erase, or one the BIOS has
# frozen, still gets the overwrite; its bar says so.
{
  config,
  lib,
  pkgs,
  modulesPath,
  ...
}:
let
  cfg = config.djalgorhythm.wiper;
  labels = {
    esp = "djalgo-wipe-esp";
    root = "djalgo-wipe-root";
  };
  efiArch = pkgs.stdenv.hostPlatform.efiArch;
  countdown = 30;
  # Enough to cover any partition table, its backup and the usual headers.
  edgeMiB = 16;

  wipe = pkgs.writeShellApplication {
    name = "djalgorhythm-wipe";
    runtimeInputs = with pkgs; [
      coreutils
      util-linux
      gawk
      jq
      nvme-cli
      hdparm
      systemd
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
      printf 'DJAlgoRhythm wiper\n'

      udevadm settle
      stick=$(lsblk -no PKNAME "$(readlink -f /dev/disk/by-partlabel/${labels.root})")
      [[ -n "$stick" ]] || fail "Cannot tell which disk is this stick; not wiping anything."

      mapfile -t disks < <(lsblk -dnpo NAME,TYPE |
        awk -v stick="/dev/$stick" '$2 == "disk" && $1 != stick && $1 !~ /^\/dev\/(loop|zram|sr|ram|fd)/ { print $1 }')
      if [[ ''${#disks[@]} -eq 0 ]]; then
        lsblk -do NAME,SIZE,TRAN,MODEL
        fail "No disk to wipe besides this stick."
      fi

      say "These disks will be erased completely"
      lsblk -do NAME,SIZE,TRAN,MODEL "''${disks[@]}"

      printf '\n'
      for second in $(seq ${toString countdown} -1 1); do
        printf '\rWiping in %2d s -- press any key to abort. ' "$second"
        if read -r -s -n 1 -t 1 _; then
          printf '\n'
          fail "Aborted; no disk was touched."
        fi
      done
      printf '\n'

      # Linux activates LVM volumes and RAID arrays it finds at boot, and they
      # hold the disks' partitions. Release everything on top, innermost first.
      say "Releasing what still uses the disks"
      mapfile -t layers < <(lsblk -lnpo NAME,TYPE "''${disks[@]}" | tac)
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

      # Each disk's progress, one file per disk, as "STATE PASS PERCENT":
      # STATE is wipe, finish, done or failed. The bars are drawn from these.
      progress=/run/djalgorhythm-wipe
      rm -rf "$progress"
      install -d -m 0700 "$progress"
      passes=${toString cfg.passes}

      # firmware_erase DISK STATE: the drive's own erase, which also reaches
      # blocks the controller has remapped and an overwrite cannot. Prints the
      # method used; returns 1 if the drive offers none (or the BIOS froze it).
      firmware_erase() {
        local disk=$1 state=$2 tran
        tran=$(lsblk -dno TRAN "$disk" | tr -d ' ')
        case "$tran" in
          nvme) nvme_erase "$disk" "$state" ;;
          sata) ata_erase "$disk" "$state" ;;
          *) return 1 ;;
        esac
      }

      # nvme_erase: sanitize (crypto erase, else block erase) on the
      # controller, else a secure format of the namespace.
      nvme_erase() {
        local disk=$1 state=$2 ctrl sanicap fna action method status sprog lbaf ses
        ctrl=$(sed -E 's/n[0-9]+$//' <<<"$disk")
        sanicap=$(nvme id-ctrl "$ctrl" -o json | jq '.sanicap // 0')
        fna=$(nvme id-ctrl "$ctrl" -o json | jq '.fna // 0')
        if (( sanicap & 1 )); then
          action=4 method="nvme sanitize, crypto erase"
        elif (( sanicap & 2 )); then
          action=2 method="nvme sanitize, block erase"
        fi
        if [[ -n "''${action:-}" ]]; then
          echo "firmware $passes 0 $method" >"$state"
          nvme sanitize "$ctrl" --sanact="$action" >/dev/null 2>&1 || return 2
          while :; do
            sleep 2
            status=$(nvme sanitize-log "$ctrl" -o json | jq '[.. | objects | select(has("sstat"))][0]')
            sprog=$(jq '.sprog // 0' <<<"$status")
            case $(( $(jq '.sstat // 0' <<<"$status") & 7 )) in
              1) break ;;
              3) return 2 ;;
              *) echo "firmware $passes $(( sprog * 100 / 65535 )) $method" >"$state" ;;
            esac
          done
          echo "$method"
          return 0
        fi
        # Format keeps the namespace's current block size (FLBAS) and erases
        # its data: cryptographically where the drive can (FNA bit 2).
        ses=1 method="nvme format, user data erase"
        if (( fna & 4 )); then
          ses=2 method="nvme format, crypto erase"
        fi
        lbaf=$(( $(nvme id-ns "$disk" -o json | jq '.flbas // 0') & 15 ))
        echo "firmware $passes 0 $method" >"$state"
        nvme format "$disk" --lbaf="$lbaf" --ses="$ses" --force >/dev/null 2>&1 || return 1
        echo "$method"
      }

      # ata_erase: ATA Security Erase, enhanced where supported. It needs a
      # temporary drive password; a failed erase removes it again, so the
      # drive is never left locked.
      ata_erase() {
        local disk=$1 state=$2 info erase=--security-erase method="ATA security erase"
        info=$(hdparm -I "$disk" 2>/dev/null) || return 1
        grep -qP '^\t+supported$' <<<"$info" || return 1
        grep -qP '^\t+not\tfrozen' <<<"$info" || return 1
        if grep -qP 'supported: enhanced erase' <<<"$info"; then
          erase=--security-erase-enhanced method="ATA enhanced security erase"
        fi
        echo "firmware $passes 0 $method" >"$state"
        hdparm --user-master u --security-set-pass wipe "$disk" >/dev/null 2>&1 || return 1
        if ! hdparm --user-master u "$erase" wipe "$disk" >/dev/null 2>&1; then
          hdparm --user-master u --security-disable wipe "$disk" >/dev/null 2>&1 || true
          return 2
        fi
        echo "$method"
      }

      # wipe_disk DISK: the passes, the firmware erase, then discard and
      # blank edges.
      wipe_disk() {
        local disk=$1 state size edge method rc
        state="$progress/$(basename "$disk")"
        echo "wipe 1 0" >"$state"
        for part in $(lsblk -lnpo NAME,TYPE "$disk" | awk '$2 == "part" { print $1 }'); do
          wipefs -a "$part" >/dev/null 2>&1 || true
        done
        if ! wipefs -a "$disk" >/dev/null 2>&1; then
          echo "failed 0 0 still in use" >"$state"
          return 1
        fi
        # shred -v reports "pass N/M (random)...X/Y P%" as it goes.
        if ! shred -v -n "$passes" "$disk" 2>&1 | awk -v state="$state" '
          match($0, /pass ([0-9]+)\/[0-9]+/, p) {
            pct = match($0, /([0-9]+)%$/, q) ? q[1] : 0
            print "wipe", p[1], pct > state
            close(state)
          }'; then
          echo "failed 0 0 overwriting failed" >"$state"
          return 1
        fi
        rc=0
        method=$(firmware_erase "$disk" "$state") || rc=$?
        case "$rc" in
          0) method="+ $method" ;;
          1) method="(no firmware erase on this drive)" ;;
          *) echo "failed $passes 100 firmware erase failed" >"$state"; return 1 ;;
        esac
        echo "finish $passes 100" >"$state"
        # On SSDs and NVMe, blocks the controller has remapped are out of an
        # overwrite's reach; a discard tells it to drop them too.
        blkdiscard -f "$disk" 2>/dev/null || true
        # Blank both ends, in bytes: the backup GPT sits in the last sectors.
        size=$(blockdev --getsize64 "$disk")
        edge=$(( ${toString edgeMiB} * 1048576 ))
        (( edge < size )) || edge=$size
        head -c "$edge" /dev/zero | dd of="$disk" bs=1M iflag=fullblock conv=fsync status=none
        head -c "$edge" /dev/zero | dd of="$disk" bs=1M iflag=fullblock oflag=seek_bytes seek=$(( size - edge )) conv=fsync status=none
        blockdev --rereadpt "$disk" 2>/dev/null || true
        echo "done $passes 100 $method" >"$state"
      }

      # draw: one bar per disk, overwriting the previous drawing in place.
      bar_width=40
      drawn=0
      draw() {
        local disk name st pass pct note total fill line
        (( drawn )) && printf '\033[%dA' "''${#disks[@]}"
        drawn=1
        for disk in "''${disks[@]}"; do
          name=$(basename "$disk")
          read -r st pass pct note <"$progress/$name" 2>/dev/null || { st=wipe; pass=1; pct=0; note=""; }
          # The overwrite is the long part; once it is through the bar is full.
          total=100
          [[ "$st" == wipe ]] && total=$(( ((pass - 1) * 100 + pct) / passes ))
          fill=$(( total * bar_width / 100 ))
          line=$(printf '%*s' "$fill" "" | tr ' ' '#')$(printf '%*s' "$(( bar_width - fill ))" "" | tr ' ' '.')
          case "$st" in
            wipe) note="pass $pass/$passes $pct%" ;;
            firmware) note="firmware: $note $pct%" ;;
            finish) note="discarding, blanking" ;;
            done) note="done $note" ;;
            failed) line=$(printf '%*s' "$bar_width" "" | tr ' ' '!'); note="FAILED: $note" ;;
          esac
          printf '\r\033[K  %-10s [%s] %3d%%  %s\n' "$name" "$line" "$total" "$note"
        done
      }

      say "Overwriting with random data, $passes passes, all disks at once (this takes hours)"
      pids=()
      for disk in "''${disks[@]}"; do
        echo "wipe 1 0" >"$progress/$(basename "$disk")"
        wipe_disk "$disk" &
        pids+=("$!")
      done
      while [[ -n "$(jobs -rp)" ]]; do
        draw
        sleep 1
      done
      draw
      failed=0
      for pid in "''${pids[@]}"; do
        wait "$pid" || failed=1
      done
      sync

      if [[ "$failed" -ne 0 ]]; then
        fail "Some disks could not be wiped (see above)."
      fi

      printf '\nAll disks wiped. Remove the stick; powering off in 10 s.\n'
      sleep 10
      systemctl poweroff
    '';
  };
in
{
  imports = [
    "${modulesPath}/image/repart.nix"
    {
      options.djalgorhythm.wiper.passes = lib.mkOption {
        type = lib.types.ints.positive;
        default = 7;
        description = "How many times every disk is overwritten with random data.";
      };
    }
  ];

  nixpkgs.hostPlatform = "x86_64-linux";

  boot.initrd.availableKernelModules = [
    "xhci_pci"
    "ehci_pci"
    "usb_storage"
    "uas"
    "sd_mod"
    "nvme"
    "ahci"
  ];
  boot.kernelParams = [ "consoleblank=0" ];
  boot.loader.grub.enable = false;
  nix.enable = false;
  documentation.enable = false;

  fileSystems."/" = {
    device = "/dev/disk/by-partlabel/${labels.root}";
    fsType = "ext4";
    options = [ "noatime" ];
  };

  # Nobody logs in: the console belongs to the wiper.
  users.mutableUsers = false;
  users.users.root.hashedPassword = "!";
  users.allowNoPasswordLogin = true;

  systemd.services.djalgorhythm-wipe = {
    description = "Erase every disk except this stick";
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
      ExecStart = lib.getExe wipe;
      StandardInput = "tty";
      StandardOutput = "tty";
      StandardError = "tty";
      TTYPath = "/dev/console";
      TTYReset = true;
    };
  };

  image.repart = {
    enable = true;
    name = "djalgorhythm-wiper";
    partitions = {
      "10-esp" = {
        contents = {
          "/EFI/BOOT/BOOT${lib.toUpper efiArch}.EFI".source =
            "${pkgs.systemd}/lib/systemd/boot/efi/systemd-boot${efiArch}.efi";
          "/EFI/Linux/${config.system.boot.loader.ukiFile}".source =
            "${config.system.build.uki}/${config.system.boot.loader.ukiFile}";
          "/loader/loader.conf".source = pkgs.writeText "loader.conf" ''
            timeout 0
          '';
        };
        repartConfig = {
          Type = "esp";
          Format = "vfat";
          Label = labels.esp;
          SizeMinBytes = "256M";
        };
      };
      "20-root" = {
        storePaths = [ config.system.build.toplevel ];
        repartConfig = {
          Type = "root";
          Format = "ext4";
          Label = labels.root;
          Minimize = "guess";
          PaddingMinBytes = "128M";
        };
      };
    };
  };

  system.stateVersion = lib.trivial.release;
}
