# The few knobs the appliance modules share. Everything else is fixed on
# purpose: an appliance that can be configured into a different shape has to
# be tested in every shape.
{ config, lib, ... }:
{
  config.djalgorhythm.appliance.labels =
    if config.djalgorhythm.appliance.medium == "disk" then
      {
        esp = "djalgo-disk-esp";
        root = "djalgo-disk-root";
      }
    else
      {
        esp = "djalgo-esp";
        root = "djalgo-root";
      };

  options.djalgorhythm.appliance = {
    package = lib.mkOption {
      type = lib.types.package;
      description = "The DJAlgoRhythm build to run (nix/package.nix).";
    };

    envFile = lib.mkOption {
      type = lib.types.str;
      default = "/var/lib/djalgorhythm-secrets/djalgorhythm.env";
      description = ''
        The configuration file holding the Spotify and LLM credentials and the
        WiFi name and password. `build-appliance` writes it into the encrypted
        root when it seals a medium, so it is never in /nix/store and never on
        an unencrypted partition; later changes are a reflash or an edit over
        SSH.
      '';
    };

    medium = lib.mkOption {
      type = lib.types.enum [
        "live"
        "disk"
        "installer"
      ];
      default = "live";
      description = ''
        What this system boots from: the live USB stick, the NUC's internal
        disk (put there by the installer), or the installer stick itself. It
        decides the partition labels, so an installed NUC never mounts the
        stick's root while the stick is still plugged in.
      '';
    };

    desktop = lib.mkOption {
      type = lib.types.bool;
      default = true;
      description = ''
        The kiosk desktop: labwc, the big screen, the Spotify app. Only the VM
        tests that boot whole media turn it off, to keep their images small.
      '';
    };

    labels = lib.mkOption {
      type = lib.types.attrsOf lib.types.str;
      readOnly = true;
      description = "The GPT partition labels of this medium's ESP and encrypted root.";
    };

    address = lib.mkOption {
      type = lib.types.str;
      default = "10.42.0.1";
      readOnly = true;
      description = ''
        The box's address on its own WiFi. Guests are sent to it as a literal
        IP rather than a name: Android's Private DNS resolves names elsewhere,
        so a hostname in the portal redirect would not resolve to the box.
      '';
    };

    tailnetProxy = lib.mkOption {
      type = lib.types.str;
      default = "127.0.0.1:8081";
      readOnly = true;
      description = ''
        Where nginx takes the chat's requests from the tailnet (tailscale.nix):
        a listener of its own, so they can be told from the WiFi's.
      '';
    };

    wifiInterface = lib.mkOption {
      type = lib.types.str;
      default = "djwl0";
      readOnly = true;
      description = "The access point's interface name after udev renamed it.";
    };

    wifiBridge = lib.mkOption {
      type = lib.types.str;
      default = "djbr0";
      readOnly = true;
      description = ''
        The bridge the access point is a port of, and where the box's party
        address lives. A bridge so that devices granted internet in the
        Devices panel can reach each other while guests stay isolated.
      '';
    };

    wifiMatch = lib.mkOption {
      type = lib.types.attrsOf lib.types.str;
      default = {
        Type = "wlan";
      };
      description = ''
        systemd.link [Match] section picking the radio that becomes the access
        point. Any WiFi card by default; the VM tests pin one of two simulated
        radios by name.
      '';
    };

    wifiCountry = lib.mkOption {
      type = lib.types.nullOr lib.types.str;
      default = null;
      example = "CH";
      description = ''
        ISO 3166-1 country code. Null keeps the AP on 2.4 GHz channel 6, which
        is legal everywhere and the only band most Intel NUC cards will beacon
        on: without a country every 5 GHz channel is No-Initiating-Radiation.
      '';
    };

    kioskUser = lib.mkOption {
      type = lib.types.str;
      default = "dj";
      readOnly = true;
      description = "The desktop user that is logged in automatically.";
    };

    playbackStateFile = lib.mkOption {
      type = lib.types.str;
      default = "/run/djalgorhythm-player/state.json";
      readOnly = true;
      description = ''
        Where djalgorhythm-playback (desktop.nix) writes the Spotify app's
        playback position, for lyrics in time. Its directory belongs to the
        kiosk user and the djalgorhythm group.
      '';
    };
  };
}
