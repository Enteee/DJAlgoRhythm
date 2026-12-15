# The party WiFi: a WPA2 access point on the box's own radio.
#
# The SSID and passphrase come from the env file on the ESP, by way of
# djalgorhythm-config (djalgorhythm.nix), so they are never in /nix/store and
# one image fits everyone. The module's static `ssid` is a placeholder that the
# runtime `ssid2` line overrides: hostapd keeps the last one it reads.
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.djalgorhythm.appliance;
  ap = cfg.wifiInterface;
  configDir = "/run/djalgorhythm-config";
in
{
  services.hostapd = {
    enable = true;
    radios.${ap} = {
      band = if cfg.wifiCountry == null then "2g" else "5g";
      channel = if cfg.wifiCountry == null then 6 else 36;
      countryCode = cfg.wifiCountry;
      wifi4.enable = true;

      networks.${ap} = {
        ssid = "DJAlgoRhythm";

        authentication = {
          # Plain WPA2-PSK: the widest support among the phones that turn up
          # at a party. SHA256 and SAE leave older Androids out, and Intel
          # cards are unreliable at SAE in AP mode anyway.
          mode = "wpa2-sha1";
          wpaPasswordFile = "${configDir}/wifi-psk";
        };

        # Guests cannot see each other's phones, only the box.
        apIsolate = true;

        dynamicConfigScripts."30-ssid-from-env" = pkgs.writeShellScript "hostapd-ssid-from-env" ''
          echo "ssid2=$(cat ${configDir}/wifi-ssid.hex)" >> "$1"
        '';
      };
    };
  };

  systemd.services.hostapd = {
    requires = [ "djalgorhythm-config.service" ];
    after = [ "djalgorhythm-config.service" ];
    # An empty SSID or a bad passphrase would only crash-loop; the kiosk is
    # already showing what is missing.
    serviceConfig.ExecCondition = "${pkgs.bash}/bin/sh -c '! test -s ${configDir}/missing'";
  };

  # Some NUC firmwares leave the radio soft-blocked.
  systemd.services.djalgorhythm-rfkill-unblock = {
    description = "Release a soft block on the WiFi radio";
    wantedBy = [ "hostapd.service" ];
    before = [ "hostapd.service" ];
    serviceConfig = {
      Type = "oneshot";
      ExecStart = "${lib.getExe' pkgs.util-linux "rfkill"} unblock wifi";
    };
  };
}
