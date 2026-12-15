# The USB stick: a GPT image with an EFI system partition and an ext4 root.
#
#   p1  djalgo-esp   vfat   systemd-boot, the unified kernel image, and
#                            djalgorhythm.env (written by build-appliance)
#   p2  djalgo-root  ext4   the whole NixOS closure, writable
#
# The stick *is* the appliance -- it is booted directly, nothing is installed.
# The root is an ordinary writable filesystem rather than a read-only store so
# that the Spotify app's login, the kiosk browser's profile and the OAuth token
# survive a reboot. It is built as small as the closure allows and grown to the
# size of the stick on first boot.
{
  config,
  lib,
  pkgs,
  modulesPath,
  ...
}:
let
  efiArch = pkgs.stdenv.hostPlatform.efiArch;

  # Shipped on the ESP so the file is there to edit even on a stick flashed
  # without --env. The service refuses to start until it is filled in, and the
  # kiosk says which keys are missing.
  envPlaceholder = pkgs.writeText "djalgorhythm.env" ''
    # DJAlgoRhythm appliance configuration.
    #
    # Fill this in (see .env.example in the repository, "Appliance" section),
    # or rebuild the stick with `build-appliance --env <your .env>`.
    DJALGORHYTHM_WIFI_SSID=
    DJALGORHYTHM_WIFI_PSK=
    DJALGORHYTHM_SPOTIFY_CLIENT_ID=
    DJALGORHYTHM_SPOTIFY_CLIENT_SECRET=
    DJALGORHYTHM_SPOTIFY_PLAYLIST_ID=
    DJALGORHYTHM_LLM_PROVIDER=
    DJALGORHYTHM_LLM_API_KEY=
  '';
in
{
  imports = [ "${modulesPath}/image/repart.nix" ];

  # No bootloader to install: systemd-boot is copied onto the ESP as the
  # removable-media fallback path, which every UEFI firmware boots from a USB
  # stick without an NVRAM entry, and it finds the UKI next to it.
  boot.loader.grub.enable = false;

  # The image never runs nix: there is no configuration.nix on it and updates
  # are a reflash, which is also what keeps the store unregistered harmless.
  nix.enable = false;

  fileSystems."/" = {
    device = "/dev/disk/by-partlabel/djalgo-root";
    fsType = "ext4";
    autoResize = true;
    # A cheap stick dies of writes. noatime saves one per read and commit=60
    # batches the journal; a power cut loses at most a minute of chat state,
    # which lives in memory anyway.
    options = [
      "noatime"
      "commit=60"
    ];
  };

  fileSystems."/boot" = {
    device = "/dev/disk/by-partlabel/djalgo-esp";
    fsType = "vfat";
    # The env file holds credentials, and FAT has no permissions of its own.
    options = [
      "umask=0077"
      "nofail"
    ];
  };

  boot.growPartition = true;

  image.repart = {
    enable = true;
    name = "djalgorhythm";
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
          "/djalgorhythm.env".source = envPlaceholder;
        };
        repartConfig = {
          Type = "esp";
          Format = "vfat";
          Label = "djalgo-esp";
          SizeMinBytes = "512M";
        };
      };
      "20-root" = {
        storePaths = [ config.system.build.toplevel ];
        repartConfig = {
          Type = "root";
          Format = "ext4";
          Label = "djalgo-root";
          # "best" would be tighter, but repart only allows it for read-only
          # filesystems; "guess" leaves some slack that growPartition makes
          # moot on first boot anyway.
          Minimize = "guess";
          # Room to boot and write the first state before growPartition runs.
          PaddingMinBytes = "256M";
        };
      };
    };
  };
}
