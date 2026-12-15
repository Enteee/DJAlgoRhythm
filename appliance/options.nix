# The few knobs the appliance modules share. Everything else is fixed on
# purpose: an appliance that can be configured into a different shape has to
# be tested in every shape.
{ lib, ... }:
{
  options.djalgorhythm.appliance = {
    package = lib.mkOption {
      type = lib.types.package;
      description = "The DJAlgoRhythm build to run (nix/package.nix).";
    };

    envFile = lib.mkOption {
      type = lib.types.str;
      default = "/boot/djalgorhythm.env";
      description = ''
        The configuration file `build-appliance` copies onto the stick's EFI
        system partition. It holds the Spotify and LLM credentials and the WiFi
        name and password, so it lives outside /nix/store and the same image
        works for anyone.
      '';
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
  };
}
