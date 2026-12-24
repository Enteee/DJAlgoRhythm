# Two networks, kept strictly apart:
#
#   upstream  any wired or USB-tethered link, DHCP client. Only the box itself
#             talks to Spotify and the LLM through it.
#   djbr0     the party WiFi (wifi.nix): a bridge whose one port is the
#             access point djwl0. The box is 10.42.0.1, hands out leases,
#             answers every DNS name with itself and serves the chat. Guests
#             reach nothing beyond the box: no masquerade, and anything
#             addressed elsewhere is refused at once rather than left to time
#             out, so a phone fails fast and falls back to its own mobile data
#             for everything that is not the party.
#
# Granted devices are the exception (the Devices panel, netd.nix): their MACs
# sit in the `granted` sets below. They get real DNS, internet through the
# upstream, and may reach each other -- a Chromecast speaker group streams
# between its members, and a phone sets the speakers up from the same WiFi.
#
# Why a bridge: hostapd's ap_isolate stops the radio passing frames between
# stations itself, and hands them to the kernel instead. As a hairpin port of
# djbr0 the AP gets them back out, and the bridge table below decides which
# station may talk to which -- granted to granted, nobody else.
#
# The DNS and DHCP choices are loom's (nixos/network.nix), which explains each
# of them at length; the short versions are kept next to the settings.
{ config, ... }:
let
  cfg = config.djalgorhythm.appliance;
  ap = cfg.wifiInterface;
  br = cfg.wifiBridge;
  address = cfg.address;
  tailnet = config.services.tailscale.interfaceName;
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
      # Upstream gets nothing. The party WiFi gets DNS, DHCP and the portal,
      # and mDNS, so the box's Spotify app can find Cast speakers on it.
      interfaces.${br} = {
        allowedTCPPorts = [
          53
          80
        ];
        allowedUDPPorts = [
          53
          67
          5353
        ];
      };
    };

    nftables.tables.djalgorhythm-portal = {
      family = "inet";
      content = ''
        # Devices an admin granted internet; filled at runtime by
        # djalgorhythm-netd, which re-applies it after every reload.
        set granted {
          type ether_addr
        }

        chain prerouting {
          type nat hook prerouting priority dstnat; policy accept;
          # Granted devices get real DNS whatever server they ask (the lease
          # names the box; Chromecasts ask 8.8.8.8 anyway) and no portal.
          iifname "${br}" ether saddr @granted meta l4proto { tcp, udp } th dport 53 dnat ip to 1.1.1.1
          iifname "${br}" ether saddr @granted return
          # A phone with a hardcoded resolver (8.8.8.8, 1.1.1.1) still gets
          # the box's answers, and plain http to any address lands on the
          # portal, which is what makes the "sign in" sheet appear.
          iifname "${br}" meta l4proto { tcp, udp } th dport 53 redirect to :53
          iifname "${br}" tcp dport 80 redirect to :80
        }

        chain forward {
          type filter hook forward priority filter; policy drop;
          ct state established,related accept
          # Granted devices reach the internet, not the owner's tailnet.
          iifname "${br}" ether saddr @granted oifname != { "${br}", "${tailnet}" } accept
          # Refuse rather than drop: https to the real internet fails in one
          # round trip instead of hanging until the phone gives up.
          iifname "${br}" meta l4proto tcp reject with tcp reset
          iifname "${br}" reject with icmpx admin-prohibited
          oifname "${br}" drop
        }

        chain postrouting {
          type nat hook postrouting priority srcnat; policy accept;
          # Only granted devices get this far (forward refuses the rest).
          iifname "${br}" oifname != "${br}" masquerade
        }
      '';
    };

    # Which station may reach which, for frames the hairpin port hands back
    # (see the top of this file). Traffic to and from the box itself never
    # passes this hook.
    nftables.tables.djalgorhythm-isolation = {
      family = "bridge";
      content = ''
        set granted {
          type ether_addr
        }

        chain forward {
          type filter hook forward priority filter; policy accept;
          iifname "${ap}" oifname "${ap}" ether saddr @granted ether daddr @granted accept
          # Speakers find each other by mDNS and broadcast; guests may hear
          # it, but cannot reach a granted device.
          iifname "${ap}" oifname "${ap}" ether saddr @granted ether daddr & 01:00:00:00:00:00 == 01:00:00:00:00:00 accept
          iifname "${ap}" oifname "${ap}" drop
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

    # The radio itself is hostapd's: it puts it into AP mode and only then
    # into the bridge (a WiFi card in client mode cannot be a bridge port).
    networks."10-${ap}" = {
      matchConfig.Name = ap;
      linkConfig = {
        Unmanaged = true;
        RequiredForOnline = "no";
      };
    };

    netdevs."10-${br}".netdevConfig = {
      Kind = "bridge";
      Name = br;
    };

    networks."10-${br}" = {
      matchConfig.Name = br;
      address = [ "${address}/24" ];
      networkConfig = {
        # The address has to be there before any station associates, and
        # before the AP has even joined the bridge.
        ConfigureWithoutCarrier = true;
        LinkLocalAddressing = "no";
        IPv6AcceptRA = false;
      };
      linkConfig.RequiredForOnline = "no";
    };

    # A phone's USB tethering (Android: rndis_host or cdc_ncm; iPhone: ipheth)
    # and a USB modem are standby uplinks: they spend mobile data, so their
    # routes rank below any cable's and take over only while no cable is
    # plugged in. Equal metrics would leave it to whichever came up last.
    networks."15-upstream-metered" = {
      matchConfig = {
        Name = [
          "en*"
          "eth*"
          "usb*"
          "wwan*"
        ];
        Driver = [
          "rndis_host"
          "cdc_ncm"
          "ipheth"
          "cdc_mbim"
          "qmi_wwan"
        ];
      };
      networkConfig = {
        DHCP = "yes";
        IPv6AcceptRA = true;
      };
      dhcpV4Config.RouteMetric = 600;
      ipv6AcceptRAConfig.RouteMetric = 600;
      linkConfig.RequiredForOnline = "routable";
    };

    # Ethernet, built in or USB, and anything else upstream-shaped.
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
      dhcpV4Config.RouteMetric = 100;
      ipv6AcceptRAConfig.RouteMetric = 100;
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
      interface = br;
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
