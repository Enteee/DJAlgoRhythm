# Remote access over Tailscale: SSH and the chat, for the owner and for a
# phone that cannot be on the party WiFi (the one tethering the box, say).
#
# Every box runs tailscaled. Until it has joined a tailnet, the panel's
# Tailscale button shows a QR code of Tailscale's login URL (desktop.nix), and
# whoever scans it and approves adds the box to their tailnet -- with root on
# it, through Tailscale SSH. That is on purpose (an owner gets in without
# keys); the panel always names the tailnet and the account the box is on, so
# a wrong owner shows. DJALGORHYTHM_TAILSCALE_AUTHKEY in the env file joins
# without scanning.
#
# What the tailnet reaches, all inside tailscaled's own network stack, so no
# port opens in the box's firewall:
#
#   :22  Tailscale SSH, as root, for whoever the tailnet's policy allows.
#   :80  the chat (tailscale serve), through nginx on tailnetProxy, which
#        empties X-Real-IP: a tailnet client could otherwise send its own and,
#        arriving over loopback, be believed and handed a WiFi guest's
#        identity (clientIP, internal/chat/webchat/handler.go). Plain HTTP on
#        purpose: WireGuard already encrypts it, and HTTPS would need the
#        tailnet's certificates turned on first. serve answers by name only
#        (djalgorhythm.<tailnet>.ts.net, which the panel's QR code uses), so the
#        tailnet needs MagicDNS, Tailscale's default; the 100.x address gets 404.
#
# The box is an endpoint only: no exit node, no routes taken or offered, its
# own DNS left alone, and network.nix keeps granted WiFi devices off
# tailscale0.
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.djalgorhythm.appliance;
  ts = config.services.tailscale;
  authKey = "/run/djalgorhythm-config/tailscale-authkey";

  # Applied before any login, and repeated by `tailscale up`, which refuses
  # to run unless every setting that differs from the default is named again.
  flags = [
    # The panel's button runs `tailscale login` as the kiosk user.
    "--operator=${cfg.kioskUser}"
    "--ssh"
    "--hostname=djalgorhythm"
    "--accept-dns=false"
    "--accept-routes=false"
    "--advertise-exit-node=false"
  ];

  # Keeps the chat served on the tailnet: after the first join, after a join
  # to another tailnet, after tailscaled restarts.
  serve = pkgs.writeShellApplication {
    name = "djalgorhythm-tailscale-serve";
    runtimeInputs = [
      ts.package
      pkgs.jq
    ];
    text = ''
      while true; do
        state=$(tailscale status --json --peers=false 2>/dev/null | jq -r '.BackendState // ""' || true)
        if [[ "$state" == Running ]] && ! tailscale serve status --json 2>/dev/null | jq -e '.TCP."80"' >/dev/null; then
          tailscale serve --bg --yes --http=80 http://${cfg.tailnetProxy}
        fi
        sleep 5
      done
    '';
  };
in
{
  services.tailscale = {
    enable = true;
    useRoutingFeatures = "none";
    # Direct connections; without it Tailscale still works, through relays.
    openFirewall = true;
    authKeyFile = authKey;
    extraUpFlags = flags;
    extraSetFlags = flags;
  };

  # The box is nftables through and through.
  systemd.services.tailscaled.environment.TS_DEBUG_FIREWALL_MODE = "nftables";

  # Joins with the env file's key, if it names one; skipped, not failed,
  # otherwise (the panel's QR code is the other way in).
  systemd.services.tailscaled-autoconnect = {
    requires = [ "djalgorhythm-config.service" ];
    after = [ "djalgorhythm-config.service" ];
    serviceConfig.ExecCondition = "${pkgs.coreutils}/bin/test -s ${authKey}";
  };

  systemd.services.djalgorhythm-tailscale-serve = {
    description = "Serve the DJAlgoRhythm chat on the tailnet";
    wantedBy = [ "multi-user.target" ];
    after = [ "tailscaled.service" ];
    wants = [ "tailscaled.service" ];
    serviceConfig = {
      ExecStart = lib.getExe serve;
      Restart = "always";
      RestartSec = 5;
    };
  };
}
