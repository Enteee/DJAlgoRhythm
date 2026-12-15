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
  br = cfg.wifiBridge;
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

        # The radio never passes frames between stations itself; it hands
        # them to the bridge, whose hairpin port and isolation table
        # (network.nix) let only granted devices reach each other. Guests
        # see the box and nothing else.
        apIsolate = true;
        settings.bridge = br;

        dynamicConfigScripts."30-ssid-from-env" = pkgs.writeShellScript "hostapd-ssid-from-env" ''
          echo "ssid2=$(cat ${configDir}/wifi-ssid.hex)" >> "$1"
        '';
      };
    };
  };

  systemd.services.hostapd = {
    requires = [ "djalgorhythm-config.service" ];
    # networkd creates the bridge hostapd joins.
    after = [
      "djalgorhythm-config.service"
      "systemd-networkd.service"
    ];
    # An empty SSID or a bad passphrase would only crash-loop; the kiosk is
    # already showing what is missing.
    serviceConfig.ExecCondition = "${pkgs.bash}/bin/sh -c '! test -s ${configDir}/missing'";
    # Frames between stations come back out of the port they arrived on only
    # with hairpin mode; hostapd adds the port to the bridge but leaves this.
    # hostapd joins the bridge a moment after it starts, hence the wait.
    serviceConfig.ExecStartPost = pkgs.writeShellScript "djalgorhythm-ap-hairpin" ''
      for _ in $(${pkgs.coreutils}/bin/seq 50); do
        ${pkgs.iproute2}/bin/bridge link set dev ${ap} hairpin on 2>/dev/null && exit 0
        ${pkgs.coreutils}/bin/sleep 0.2
      done
      echo "${ap} never joined ${br}" >&2
      exit 1
    '';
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
