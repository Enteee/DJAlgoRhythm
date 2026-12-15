# Two networks, kept strictly apart:
#
#   upstream  any wired or USB-tethered link, DHCP client. Only the box itself
#             talks to Spotify and the LLM through it.
#   djwl0     the party WiFi (wifi.nix). The box is 10.42.0.1, hands out
#             leases, answers every DNS name with itself and serves the chat.
#             Guests reach nothing beyond the box: no masquerade, and anything
#             addressed elsewhere is refused at once rather than left to time
#             out, so a phone fails fast and falls back to its own mobile data
#             for everything that is not the party.
#
# The DNS and DHCP choices are loom's (nixos/network.nix), which explains each
# of them at length; the short versions are kept next to the settings.
{ config, ... }:
let
  cfg = config.djalgorhythm.appliance;
  ap = cfg.wifiInterface;
  address = cfg.address;
in
{
  networking = {
    hostName = "djalgorhythm";
    useNetworkd = true;
    useDHCP = false;
    networkmanager.enable = false;
    wireless.enable = false;
    nftables.enable = true;

    firewall = {
      enable = true;
      # Upstream gets nothing. The party WiFi gets DNS, DHCP and the portal.
      interfaces.${ap} = {
        allowedTCPPorts = [
          53
          80
        ];
        allowedUDPPorts = [
          53
          67
        ];
      };
    };

    nftables.tables.djalgorhythm-portal = {
      family = "inet";
      content = ''
        chain prerouting {
          type nat hook prerouting priority dstnat; policy accept;
          # A phone with a hardcoded resolver (8.8.8.8, 1.1.1.1) still gets
          # the box's answers, and plain http to any address lands on the
          # portal, which is what makes the "sign in" sheet appear.
          iifname "${ap}" meta l4proto { tcp, udp } th dport 53 redirect to :53
          iifname "${ap}" tcp dport 80 redirect to :80
        }

        chain forward {
          type filter hook forward priority filter; policy drop;
          # Refuse rather than drop: https to the real internet fails in one
          # round trip instead of hanging until the phone gives up.
          iifname "${ap}" meta l4proto tcp reject with tcp reset
          iifname "${ap}" reject with icmpx admin-prohibited
          oifname "${ap}" drop
        }
      '';
    };
  };

  # Forwarding is on only so that the forward chain above sees, and refuses,
  # what guests send elsewhere; with it off the kernel drops those packets
  # silently and every https connection hangs. The chain's policy is drop.
  boot.kernel.sysctl."net.ipv4.ip_forward" = 1;

  systemd.network = {
    enable = true;

    links."10-${ap}" = {
      matchConfig = cfg.wifiMatch;
      linkConfig.Name = ap;
    };

    networks."10-${ap}" = {
      matchConfig.Name = ap;
      address = [ "${address}/24" ];
      networkConfig = {
        # hostapd owns the link; the address has to be there before any
        # station associates, carrier or not.
        ConfigureWithoutCarrier = true;
        LinkLocalAddressing = "no";
        IPv6AcceptRA = false;
      };
      linkConfig.RequiredForOnline = "no";
    };

    # Ethernet, Android/iPhone USB tethering (rndis, cdc_ether, ipheth) and
    # USB modems all show up under one of these names.
    networks."20-upstream" = {
      matchConfig.Name = [
        "en*"
        "eth*"
        "usb*"
        "wwan*"
      ];
      networkConfig = {
        DHCP = "yes";
        IPv6AcceptRA = true;
      };
      linkConfig.RequiredForOnline = "routable";
    };

    # Booting without any upstream is normal (the cable comes later); waiting
    # the default two minutes for one would only delay the desktop.
    wait-online = {
      anyInterface = true;
      timeout = 20;
    };
  };

  services.resolved.enable = true;

  # iPhone USB tethering needs usbmuxd to pair before ipheth gets a link.
  services.usbmuxd.enable = true;

  services.dnsmasq = {
    enable = true;
    # The box resolves through resolved and upstream; dnsmasq is only for
    # guests and never answers the box's own lookups.
    resolveLocalQueries = false;
    settings = {
      interface = ap;
      # Binds once the address appears, so dnsmasq does not race hostapd.
      bind-dynamic = true;
      except-interface = "lo";

      dhcp-range = "10.42.0.100,10.42.0.200,255.255.255.0,12h";
      dhcp-authoritative = true;
      # Advertising a router is what makes phones probe through this link at
      # all; without one they probe over mobile data, succeed, and never show
      # the portal.
      dhcp-option = [
        "option:router,${address}"
        "option:dns-server,${address}"
      ];

      address = [
        # Every name is the box. The probe hosts are listed in portal.nix.
        "/#/${address}"
        # Windows 10 compares this answer to a literal before it probes.
        "/dns.msftncsi.com/131.107.255.255"
        # Answered NXDOMAIN, which is what each of these is specified to want:
        # Firefox turns DNS-over-HTTPS off, iCloud Private Relay stands down.
        "/use-application-dns.net/"
        "/mask.icloud.com/"
        "/mask-h2.icloud.com/"
        "/mask-api.icloud.com/"
      ];

      no-resolv = true;
      no-hosts = true;
      dhcp-ignore-names = true;
    };
  };
}
