# The Devices panel's back end: djalgorhythm-netd, the one part of the
# appliance that may change the firewall on an admin's say-so.
#
# It runs as root with only CAP_NET_ADMIN (nft) and CAP_DAC_READ_SEARCH
# (dnsmasq's lease file), listens on a socket only the djalgorhythm group can
# open, and keeps the granted MACs on the stick so the speakers have internet
# again after every reboot. A firewall reload flushes its sets; systemd hands
# the reload on as a SIGHUP, and the helper re-applies every grant.
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.djalgorhythm.appliance;
  socket = "/run/djalgorhythm-netd/sock";
in
{
  options.djalgorhythm.appliance.devicesSocket = lib.mkOption {
    type = lib.types.str;
    default = socket;
    readOnly = true;
    description = "Where djalgorhythm-netd listens; DJAlgoRhythm is pointed at it.";
  };

  config.systemd.services.djalgorhythm-netd = {
    description = "DJAlgoRhythm network helper (Devices panel)";
    wantedBy = [ "multi-user.target" ];
    after = [ "nftables.service" ];
    wants = [ "nftables.service" ];
    # A restart of the firewall restarts this; a reload becomes ExecReload.
    partOf = [ "nftables.service" ];
    unitConfig.ReloadPropagatedFrom = [ "nftables.service" ];

    serviceConfig = {
      ExecStart = lib.escapeShellArgs [
        "${cfg.package}/bin/djalgorhythm-netd"
        "--socket"
        socket
        "--state"
        "/var/lib/djalgorhythm-netd/granted"
        "--leases"
        "/var/lib/dnsmasq/dnsmasq.leases"
        "--oui"
        "${pkgs.hwdata}/share/hwdata/oui.txt"
        "--nft"
        (lib.getExe pkgs.nftables)
        "--sets"
        "inet djalgorhythm-portal granted,bridge djalgorhythm-isolation granted"
        "--stations"
        "${lib.getExe pkgs.iw} dev ${cfg.wifiInterface} station dump"
        "--conntrack"
        "${pkgs.conntrack-tools}/bin/conntrack"
      ];
      ExecReload = "${pkgs.coreutils}/bin/kill -HUP $MAINPID";
      Restart = "always";
      RestartSec = 2;

      # The socket and its directory belong to the djalgorhythm group, which
      # DJAlgoRhythm runs as; nobody else can reach the helper.
      Group = "djalgorhythm";
      RuntimeDirectory = "djalgorhythm-netd";
      RuntimeDirectoryMode = "0750";
      StateDirectory = "djalgorhythm-netd";
      StateDirectoryMode = "0700";

      CapabilityBoundingSet = [
        "CAP_NET_ADMIN"
        "CAP_DAC_READ_SEARCH"
      ];
      AmbientCapabilities = [ ];
      NoNewPrivileges = true;
      PrivateTmp = true;
      ProtectSystem = "strict";
      ProtectHome = true;
      ProtectKernelModules = true;
      ProtectControlGroups = true;
      RestrictAddressFamilies = [
        "AF_UNIX"
        "AF_NETLINK"
      ];
      LockPersonality = true;
      MemoryDenyWriteExecute = true;
    };
  };
}
