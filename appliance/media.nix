# The disk layout and how it boots, for all three media:
#
#   p1  ESP   vfat        systemd-boot and the unified kernel image; no secrets
#   p2  root  LUKS2/ext4  the whole NixOS closure, writable, and the env file
#
# The partition labels depend on the medium (options.nix): the live and
# installer sticks use djalgo-esp / djalgo-root, the installed disk
# djalgo-disk-esp / djalgo-disk-root.
#
# The root is encrypted, because the env file inside it holds the API keys.
# The Nix build never sees a key: the image built here is unencrypted, and
# build-appliance seals a copy afterwards (scripts/seal-image.sh) with the
# password it asks for. Booting asks for that password on the console.
#
# The live and installer media are images built here; the disk medium has no
# image of its own -- the installer writes it (installer.nix).
{
  config,
  lib,
  pkgs,
  modulesPath,
  ...
}:
let
  cfg = config.djalgorhythm.appliance;
  efiArch = pkgs.stdenv.hostPlatform.efiArch;
  rootPart = "/dev/disk/by-partlabel/${cfg.labels.root}";
in
{
  imports = [ "${modulesPath}/image/repart.nix" ];

  config = lib.mkMerge [
    {
      # No bootloader to install: systemd-boot sits on the ESP as the
      # removable-media fallback path, which every UEFI firmware boots without
      # an NVRAM entry, and it finds the UKI next to it.
      boot.loader.grub.enable = false;

      # The appliance never runs nix: updates are a reflash or a reinstall.
      nix.enable = false;

      # The initrd is systemd's (the only kind left in nixpkgs), so the
      # password is asked by systemd-cryptsetup on the console.
      boot.initrd.luks.devices.root = {
        device = rootPart;
        allowDiscards = true;
      };

      fileSystems."/" = {
        device = "/dev/mapper/root";
        fsType = "ext4";
        # A cheap stick dies of writes. noatime saves one per read and
        # commit=60 batches the journal.
        options = [
          "noatime"
          "commit=60"
        ];
      };

      fileSystems."/boot" = {
        device = "/dev/disk/by-partlabel/${cfg.labels.esp}";
        fsType = "vfat";
        options = [
          "umask=0077"
          "nofail"
        ];
      };

      # Where build-appliance and the installer put the env file.
      systemd.tmpfiles.rules = [ "d ${dirOf cfg.envFile} 0700 root root -" ];
    }

    (lib.mkIf (cfg.medium == "live") {
      # build-appliance grows the root partition to the stick's size when it
      # writes it (grow-root in seal.nix); the LUKS2 data area follows the
      # partition, and this grows the filesystem into it on first boot.
      #
      # Not in the initrd: udev re-reads a disk's partition table whenever a
      # writer closes it, the root partition vanishes for a moment, and
      # systemd-cryptsetup, bound to it, is stopped mid-unlock.
      fileSystems."/".autoResize = true;
    })

    (lib.mkIf (cfg.medium != "disk") {
      image.repart = {
        enable = true;
        name = "djalgorhythm-${cfg.medium}";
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
              Label = cfg.labels.esp;
              SizeMinBytes = "512M";
            };
          };
          "20-root" = {
            storePaths = [ config.system.build.toplevel ];
            repartConfig = {
              Type = "root";
              Format = "ext4";
              Label = cfg.labels.root;
              # "best" is only allowed for read-only filesystems.
              Minimize = "guess";
              # Room to boot and write first state; the live stick grows on
              # first boot, and sealing takes 32 MiB of this for the LUKS
              # header.
              PaddingMinBytes = "320M";
            };
          };
        };
      };
    })
  ];
}
