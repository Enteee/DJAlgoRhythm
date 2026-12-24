# The captive portal: nginx on the party WiFi in front of DJAlgoRhythm.
#
# Every phone that joins asks some vendor host whether it is online. dnsmasq
# answers all of them with the box, the catch-all vhost below answers with a
# redirect to the chat, the phone concludes it is behind a portal and opens
# the chat in its sign-in sheet. Requests addressed to the box itself are
# proxied to DJAlgoRhythm, which listens on loopback only.
#
# The probe answer is never "online". That keeps the sheet a portal, which is
# the point: closing it and opening http://10.42.0.1 in the real browser works
# too, but the sheet is how most guests will find the chat.
{ config, lib, ... }:
let
  cfg = config.djalgorhythm.appliance;
  address = cfg.address;
  landing = "http://${address}/join?next=/chat";

  # Operational endpoints stay on loopback. /callback is useless from a phone
  # (Spotify redirects to the box's own loopback) and the metrics are nobody's
  # business.
  hidden."~ ^/(metrics|readyz|callback)".return = "404";

  # The chat behind nginx. realIP is what the chat is told the guest's address
  # is, which it asks netd about to hand a portal sheet that forgot its cookie
  # its guest back.
  chat = host: realIP: {
    proxyPass = "http://127.0.0.1:8080";
    proxyWebsockets = true;
    extraConfig = ''
      # The chat checks that a WebSocket's Origin matches its Host.
      proxy_set_header Host ${host};
      # X-Forwarded-For would not do for the address: nginx appends to
      # whatever the client sent.
      proxy_set_header X-Real-IP "${realIP}";
      proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
      # A quiet room still holds its sockets open.
      proxy_read_timeout 1h;
      proxy_send_timeout 1h;
    '';
  };
in
{
  services.nginx = {
    enable = true;

    # One zone for the probe vhost. Phones re-probe often; a misbehaving one
    # must not be able to keep the box busy.
    appendHttpConfig = ''
      limit_req_zone $binary_remote_addr zone=probes:1m rate=10r/s;

      # tailscale serve names the host the tailnet client asked for here.
      map $http_x_forwarded_host $tailnet_host {
        "" $host;
        default $http_x_forwarded_host;
      }
    '';

    virtualHosts = {
      # Any host name that is not the box: every captive-portal probe
      # (connectivitycheck.gstatic.com, captive.apple.com,
      # www.msftconnecttest.com, detectportal.firefox.com, ...) and anything a
      # guest typed. Sent to the chat by literal IP.
      "portal-redirect" = {
        default = true;
        serverName = "_";
        listen = [
          {
            addr = address;
            port = 80;
          }
        ];
        locations."/".extraConfig = ''
          limit_req zone=probes burst=20 nodelay;
          return 302 ${landing};
        '';
      };

      # The box by address: the chat itself.
      "portal-chat" = {
        serverName = address;
        listen = [
          {
            addr = address;
            port = 80;
          }
        ];
        locations = hidden // {
          "= /".return = "302 ${landing}";
          # From the connection itself: the phone holding that lease.
          "/" = chat "$host" "$remote_addr";
        };
      };

      # The chat on the tailnet (tailscale.nix), from tailscale serve. Nobody
      # here is on the WiFi, so nobody has a device to be found by: an empty
      # address, whatever the client sent.
      "tailnet-chat" = {
        serverName = "_";
        listen = [
          (
            let
              hostPort = lib.splitString ":" cfg.tailnetProxy;
            in
            {
              addr = builtins.elemAt hostPort 0;
              port = lib.toInt (builtins.elemAt hostPort 1);
            }
          )
        ];
        # serve keeps the client's host but not its port: an absolute
        # redirect would send the phone to this listener's own port.
        extraConfig = "absolute_redirect off;";
        locations = hidden // {
          "= /".return = "302 /join?next=/chat";
          "/" = chat "$tailnet_host" "";
        };
      };
    };
  };

  # nginx binds the AP address, which only exists once networkd has
  # configured the radio, and not at all on a box whose WiFi card is missing.
  # Binding it anyway keeps nginx up either way.
  boot.kernel.sysctl."net.ipv4.ip_nonlocal_bind" = 1;
}
