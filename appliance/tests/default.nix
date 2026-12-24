# VM tests for the appliance. Each boots the same configuration the stick
# does (configuration.nix, without the disk layout) with a test env file in
# place of the one build-appliance writes to the ESP.
#
#   nix-build appliance -A tests.wifi-portal --arg nixpkgs <path>
{
  pkgs,
  baseModules,
  evalMedium,
  installerFor,
  evalWiper,
  seal,
}:
let
  inherit (pkgs) lib;

  ssid = "Party Test";
  psk = "dance-all-night";

  # Fake credentials: nothing here may reach the internet. The LLM points at
  # a closed local port and no Spotify token exists, so the bot sits waiting
  # for its owner to log in -- which is exactly when the chat must already work.
  completeEnv = pkgs.writeText "djalgorhythm.env" ''
    DJALGORHYTHM_WIFI_SSID="${ssid}"
    DJALGORHYTHM_WIFI_PSK=${psk}
    DJALGORHYTHM_SPOTIFY_CLIENT_ID=test-client
    DJALGORHYTHM_SPOTIFY_CLIENT_SECRET=test-secret
    DJALGORHYTHM_SPOTIFY_PLAYLIST_ID=test-playlist
    DJALGORHYTHM_LLM_PROVIDER=openai
    DJALGORHYTHM_LLM_API_KEY=test-key
    DJALGORHYTHM_LLM_BASE_URL=http://127.0.0.1:9
  '';

  # A throwaway key pair for the SSH checks; the private half in the store is
  # fine for a test and nowhere else.
  sshKey = pkgs.runCommand "djalgorhythm-test-ssh-key" { nativeBuildInputs = [ pkgs.openssh ]; } ''
    mkdir $out
    ssh-keygen -q -t ed25519 -N "" -C test -f $out/id_ed25519
  '';

  # completeEnv plus remote access. Two keys, the first of them junk-padded,
  # as someone pasting into the file might leave them.
  sshEnv = pkgs.runCommand "djalgorhythm.env" { } ''
    cat ${completeEnv} > $out
    echo "DJALGORHYTHM_SSH_AUTHORIZED_KEYS=\"  ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOtherKeyNotUsedForLoginXXXXXXXXXXXXXXXXXXX other ;$(cat ${sshKey}/id_ed25519.pub)\"" >> $out
  '';

  # What a stick flashed without --env carries, give or take a key.
  incompleteEnv = pkgs.writeText "djalgorhythm.env" ''
    DJALGORHYTHM_WIFI_SSID=${lib.strings.replicate 40 "x"}
    DJALGORHYTHM_WIFI_PSK=short
    DJALGORHYTHM_SPOTIFY_CLIENT_ID=test-client
  '';

  # A box node: the appliance with the given env file on "the ESP".
  box =
    env:
    { lib, ... }:
    {
      imports = baseModules;
      virtualisation = {
        memorySize = 3072;
        cores = 2;
      };
      systemd.tmpfiles.rules = [ "L+ /var/lib/djalgorhythm-secrets/djalgorhythm.env - - - - ${env}" ];
    };

  headless = {
    # The desktop has its own test; the others need no compositor.
    services.greetd.enable = lib.mkForce false;
  };

  # A udhcpc hook that configures the phone the way a phone would, without
  # touching the host's resolv.conf (ip netns exec supplies the phone's own).
  dhcpHook = pkgs.writeShellScript "udhcpc-hook" ''
    case "$1" in
      bound|renew)
        ${pkgs.iproute2}/bin/ip addr flush dev "$interface"
        ${pkgs.iproute2}/bin/ip addr add "$ip/$mask" dev "$interface"
        ${pkgs.iproute2}/bin/ip route replace default via "$router" dev "$interface"
        ;;
    esac
  '';

  test =
    args:
    pkgs.testers.runNixOSTest (
      args
      // {
        # desktop.nix allows the Spotify app through nixpkgs.config.
        node.pkgsReadOnly = false;
      }
    );

  # ---- Whole media: sealed images booted the way a NUC boots them ----------

  qemu-common = import "${pkgs.path}/nixos/lib/qemu-common.nix" { inherit (pkgs) lib stdenv; };
  qemu = qemu-common.qemuBinary pkgs.qemu_test;
  qemuImg = "${pkgs.qemu_test}/bin/qemu-img";
  password = "test-password";

  # Small media: no desktop, and the test driver's backdoor so the test can
  # look inside once a medium has booted.
  slim = [
    (
      { modulesPath, ... }:
      {
        imports = [ "${modulesPath}/testing/test-instrumentation.nix" ];
        djalgorhythm.appliance.desktop = false;
        # A simulated radio, or hostapd waits for its device for ever.
        boot.kernelModules = [ "mac80211_hwsim" ];
        boot.extraModprobeConfig = "options mac80211_hwsim radios=1";
      }
    )
  ];

  # A medium's image, sealed with the test password and the complete env --
  # what build-appliance does, here in a derivation (the only place a password
  # is allowed into the store).
  sealed =
    name: image:
    pkgs.runCommand "djalgorhythm-${name}-sealed" { nativeBuildInputs = [ seal ]; } ''
      mkdir $out
      cp "$(find ${image} -name '*.raw' | head -1)" $out/image.raw
      chmod u+w $out/image.raw
      printf '%s' '${password}' > password
      seal-image $out/image.raw ${completeEnv} password
    '';

  liveSealed = sealed "live" (evalMedium "live" slim).config.system.build.image;
  installerSealed = sealed "installer" (installerFor slim).config.system.build.image;

  # The wiper is never sealed; the test only needs the driver's backdoor.
  # Two passes rather than seven keep it quick and still show they repeat.
  wiperImage =
    (evalWiper [
      (
        { modulesPath, ... }:
        {
          imports = [ "${modulesPath}/testing/test-instrumentation.nix" ];
          djalgorhythm.wiper.passes = 2;
          # The wiper talks on /dev/console, which is the last console= given;
          # the instrumentation ends on tty0, so the driver would see nothing.
          boot.kernelParams = lib.mkAfter [ "console=ttyS0" ];
        }
      )
    ]).config.system.build.image;

  # QEMU as a NUC: UEFI, the stick on USB, internal disks on NVMe. Every disk
  # is a qcow2 overlay the test script creates, so nothing in the store is
  # written to and the stick can be bigger than its image.
  startCommand =
    {
      stick ? null,
      stickFormat ? "qcow2",
      nvme ? [ ],
    }:
    lib.concatStringsSep " " (
      [
        qemu
        "-m 3072"
        "-drive if=pflash,format=raw,unit=0,readonly=on,file=${pkgs.OVMF.firmware}"
        "-drive if=pflash,format=raw,unit=1,readonly=on,file=${pkgs.OVMF.variables}"
        "-device qemu-xhci"
      ]
      ++ lib.optionals (stick != null) [
        "-drive id=stick,file=${stick},if=none,format=${stickFormat}"
        "-device usb-storage,drive=stick,removable=on"
      ]
      ++ lib.imap0 (
        i: disk:
        "-drive id=nvme${toString i},file=${disk},if=none,format=qcow2 -device nvme,serial=nvme${toString i},drive=nvme${toString i}"
      ) nvme
    );

  # Python helpers shared by both media tests.
  mediaHelpers = ''
    import os, subprocess

    tmp = os.environ.get("TMPDIR", "/tmp")

    def overlay(name, backing=None, size="40G"):
        path = os.path.join(tmp, name)
        args = ["${qemuImg}", "create", "-q", "-f", "qcow2"]
        if backing:
            args += ["-b", backing, "-F", "raw"]
        subprocess.run(args + [path, size], check=True)
        return path

    def unlock(machine, attempt="${password}"):
        machine.wait_for_console_text("Please enter passphrase")
        machine.send_console(attempt + "\n")
  '';

in
{
  wifi-portal = test {
    name = "djalgorhythm-appliance-wifi-portal";

    nodes.box = {
      imports = [
        (box sshEnv)
        headless
      ];

      # The test network's eth1 has a static address of the driver's making;
      # leave it to that rather than to the upstream DHCP client (whose "en*"
      # would also catch it, by its alternative name).
      systemd.network.networks."20-upstream".enable = false;

      # Simulated radios in one VM: the box's access point on wlan0, and on
      # wlan1-3 a guest phone, a speaker and a second phone, each moved into a
      # network namespace of its own so it can only reach the box over the air.
      boot.kernelModules = [ "mac80211_hwsim" ];
      boot.extraModprobeConfig = "options mac80211_hwsim radios=4";
      # The stations' radios match no .network file, so networkd leaves them be.
      djalgorhythm.appliance.wifiMatch = lib.mkForce { OriginalName = "wlan0"; };

      environment.etc."netns/phone/resolv.conf".text = "nameserver 10.42.0.1\n";
      environment.etc."phone-wpa.conf".text = ''
        network={
          ssid="${ssid}"
          psk="${psk}"
          key_mgmt=WPA-PSK
        }
      '';
      environment.systemPackages = [
        pkgs.iw
        pkgs.wpa_supplicant
        pkgs.busybox
        pkgs.dnsutils
        pkgs.curl
      ];
    };

    # The owner's laptop, on the box's upstream side; it also plays "the
    # internet" for granted devices, with a web server on port 8000.
    nodes.laptop = {
      environment.systemPackages = [
        pkgs.openssh
        pkgs.python3
      ];
      networking.firewall.allowedTCPPorts = [ 8000 ];
    };

    testScript = ''
      import json
      phone = "ip netns exec phone"

      def phone_curl(host, args):
          # glibc in the namespace would still ask the host's nscd and
          # resolved (they share /run), so resolve the way the phone does --
          # through the DNS server its lease named -- and hand curl the answer.
          ip = box.succeed(f"{phone} dig +short {host}").strip()
          return f"{phone} curl --resolve {host}:80:{ip} {args}"

      box.start()

      with subtest("the box comes up waiting for its Spotify login"):
          for unit in ["djalgorhythm-config", "hostapd", "dnsmasq", "nginx", "djalgorhythm"]:
              box.wait_for_unit(f"{unit}.service")
          box.wait_until_succeeds("curl -sf http://127.0.0.1:8080/healthz")
          box.succeed("test ! -s /run/djalgorhythm-config/missing")
          box.succeed("test -s /run/djalgorhythm/invites.json")
          box.succeed("journalctl -u djalgorhythm | grep -q 'Spotify login required'")

      with subtest("a phone joins the WiFi with the passphrase from the env file"):
          box.succeed("ip netns add phone")
          phy = box.succeed("cat /sys/class/net/wlan1/phy80211/name").strip()
          box.succeed(f"iw phy {phy} set netns name phone")
          box.succeed(f"{phone} ip link set wlan1 up")
          box.succeed(f"{phone} wpa_supplicant -B -i wlan1 -c /etc/phone-wpa.conf")
          box.wait_until_succeeds(f"{phone} iw dev wlan1 link | grep -q 'SSID: ${ssid}'", timeout=60)

      with subtest("it gets a lease, and every name resolves to the box"):
          box.succeed(f"{phone} busybox udhcpc -i wlan1 -n -q -f -s ${dhcpHook}")
          box.succeed(f"{phone} ip -4 addr show wlan1 | grep -E 'inet 10\\.42\\.0\\.(1[0-9][0-9]|200)/'")
          assert box.succeed(f"{phone} dig +short captive.apple.com").strip() == "10.42.0.1"
          # A hardcoded resolver is answered by the box too.
          assert box.succeed(f"{phone} dig +short @8.8.8.8 example.com").strip() == "10.42.0.1"

      with subtest("the captive-portal probe is sent to the chat"):
          out = box.succeed(phone_curl(
              "connectivitycheck.gstatic.com",
              "-s -o /dev/null -w '%{http_code} %{redirect_url}' http://connectivitycheck.gstatic.com/generate_204",
          ))
          assert out == "302 http://10.42.0.1/join?next=/chat", out

      with subtest("joining without a token opens the room"):
          box.succeed(f"{phone} curl -sf -c /tmp/jar -L http://10.42.0.1/join?next=/chat -o /tmp/chat.html")
          box.succeed("grep -q 'id=\"app\"' /tmp/chat.html")
          upgrade = box.succeed(
              f"{phone} curl -s -i -N -b /tmp/jar --max-time 3 "
              "-H 'Connection: Upgrade' -H 'Upgrade: websocket' -H 'Sec-WebSocket-Version: 13' "
              # RFC 6455's own sample nonce, not a credential.
              "-H 'Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==' -H 'Origin: http://10.42.0.1' "  # pragma: allowlist secret
              "http://10.42.0.1/chat/ws || true"
          )
          assert "101 Switching Protocols" in upgrade, upgrade

      with subtest("a portal sheet that forgot its cookie gets the same guest back"):
          import base64

          def session_user(jar):
              # The cookie is base64url(JSON).signature; the JSON names the user.
              line = next(l for l in box.succeed(f"cat {jar}").splitlines() if "djalgorhythm_session" in l)
              payload = line.split("\t")[-1].split(".")[0]
              return json.loads(base64.urlsafe_b64decode(payload + "=" * (-len(payload) % 4)))["uid"]

          # netd names the phone by the address nginx passes on.
          phone_ip = box.succeed(f"{phone} ip -4 -o addr show wlan1 | awk '{{print $4}}' | cut -d/ -f1").strip()
          phone_mac = box.succeed(f"{phone} cat /sys/class/net/wlan1/address").strip()
          by_ip = json.loads(box.succeed(
              f"curl -sf --unix-socket /run/djalgorhythm-netd/sock http://netd/devices/by-ip/{phone_ip}"
          ))
          assert by_ip["mac"] == phone_mac, by_ip

          # A fresh cookie jar is the sheet opening again after a reconnect.
          box.succeed(f"{phone} curl -sf -c /tmp/jar2 -o /dev/null http://10.42.0.1/join?next=/chat")
          first, again = session_user("/tmp/jar"), session_user("/tmp/jar2")
          assert first == again, f"the phone came back as {again}, want {first}"

      with subtest("guests reach nothing but the chat"):
          assert box.succeed(f"{phone} curl -s -o /dev/null -w '%{{http_code}}' http://10.42.0.1/metrics") == "404"
          assert box.succeed(f"{phone} curl -s -o /dev/null -w '%{{http_code}}' http://10.42.0.1/callback") == "404"
          # The internet is refused at once (curl exit 7), not left to time
          # out (28), so phones fall back to mobile data without a wait.
          status, _ = box.execute(f"{phone} curl -s --max-time 10 https://1.1.1.1")
          assert status == 7, f"internet: curl exited {status}, want 7 (connection refused)"
          # DJAlgoRhythm itself listens on loopback only; the box's firewall
          # drops the attempt.
          status, _ = box.execute(f"{phone} curl -s --max-time 3 http://10.42.0.1:8080/")
          assert status != 0, "port 8080 must not be reachable from the WiFi"
          # Nor is SSH, though it is running.
          status, _ = box.execute(f"{phone} curl -s --max-time 3 telnet://10.42.0.1:22 </dev/null")
          assert status != 0, "SSH must not be reachable from the WiFi"

      with subtest("the owner logs in over the upstream with a key from the env file"):
          box.wait_for_unit("sshd.service")
          laptop.start()
          laptop.succeed("install -m 600 ${sshKey}/id_ed25519 /root/key")
          upstream = box.succeed("ip -4 -o addr show eth1 | awk '{print $4}' | cut -d/ -f1").strip()
          ssh = "ssh -i /root/key -o StrictHostKeyChecking=no -o BatchMode=yes"
          assert laptop.wait_until_succeeds(f"{ssh} root@{upstream} whoami", timeout=60).strip() == "root"
          # The kiosk user is not reachable with the same key, and nobody
          # gets in with a password.
          laptop.fail(f"{ssh} dj@{upstream} true")
          laptop.fail("ssh -o StrictHostKeyChecking=no -o BatchMode=yes -o PubkeyAuthentication=no root@{upstream} true")

      # The Devices panel's back end: granted devices get internet and see
      # each other; everyone else stays a guest.
      def station(name, radio):
          box.succeed(f"ip netns add {name}")
          phy = box.succeed(f"cat /sys/class/net/{radio}/phy80211/name").strip()
          box.succeed(f"iw phy {phy} set netns name {name}")
          box.succeed(f"ip netns exec {name} ip link set {radio} up")
          box.succeed(f"ip netns exec {name} wpa_supplicant -B -i {radio} -c /etc/phone-wpa.conf")
          box.wait_until_succeeds(f"ip netns exec {name} iw dev {radio} link | grep -q 'SSID: ${ssid}'", timeout=60)
          box.succeed(f"ip netns exec {name} busybox udhcpc -i {radio} -n -q -f -s ${dhcpHook}")
          ip = box.succeed(f"ip netns exec {name} ip -4 -o addr show {radio} | awk '{{print $4}}' | cut -d/ -f1").strip()
          mac = box.succeed(f"ip netns exec {name} cat /sys/class/net/{radio}/address").strip()
          return f"ip netns exec {name}", ip, mac

      sock = "curl -sf --unix-socket /run/djalgorhythm-netd/sock"
      internet = f"http://{laptop.succeed("ip -4 -o addr show eth1 | awk '{print $4}' | cut -d/ -f1").strip()}:8000/"
      laptop.succeed("systemd-run --unit web python3 -m http.server 8000 --directory /etc")
      laptop.wait_for_open_port(8000)

      with subtest("before any grant, a new device is a guest"):
          box.wait_for_unit("djalgorhythm-netd.service")
          speaker, speaker_ip, speaker_mac = station("speaker", "wlan2")
          helper, helper_ip, helper_mac = station("helper", "wlan3")
          status, _ = box.execute(f"{speaker} curl -s --max-time 5 {internet}")
          assert status == 7, f"ungranted speaker: curl exited {status}, want 7"
          box.fail(f"{speaker} busybox ping -c1 -W2 {helper_ip}")
          # Like a Chromecast, ask Google's DNS from one fixed source port:
          # the box answers for it, and the kernel remembers that redirect.
          dns = f"{speaker} dig +short +tries=1 +time=2 -b 0.0.0.0#5353 @8.8.8.8 example.com"
          assert box.succeed(dns).strip() == "10.42.0.1"

      with subtest("an admin grants the speaker and a phone"):
          box.succeed(f"{sock} -X POST http://netd/devices/{speaker_mac}/grant")
          box.succeed(f"{sock} -X POST http://netd/devices/{helper_mac}/grant")
          devices = json.loads(box.succeed(f"{sock} http://netd/devices"))
          granted = {d["mac"] for d in devices if d["granted"] and d["connected"]}
          assert granted == {speaker_mac, helper_mac}, devices
          # The same flow no longer reaches the box's portal DNS: the grant
          # made the kernel forget the old redirect (the real 8.8.8.8 is
          # unreachable from the test, so the query just times out).
          status, out = box.execute(dns)
          assert "10.42.0.1" not in out, f"granted speaker still gets the portal's DNS: {out!r}"

      with subtest("granted devices reach the internet and each other, guests neither"):
          box.succeed(f"{speaker} curl -sf --max-time 5 {internet}")
          box.succeed(f"{helper} curl -sf --max-time 5 {internet}")
          box.succeed(f"{speaker} busybox ping -c1 -W2 {helper_ip}")
          box.succeed(f"{helper} busybox ping -c1 -W2 {speaker_ip}")
          guest_ip = box.succeed(f"{phone} ip -4 -o addr show wlan1 | awk '{{print $4}}' | cut -d/ -f1").strip()
          box.fail(f"{phone} busybox ping -c1 -W2 {speaker_ip}")
          box.fail(f"{speaker} busybox ping -c1 -W2 {guest_ip}")
          status, _ = box.execute(f"{phone} curl -s --max-time 5 {internet}")
          assert status == 7, f"guest: curl exited {status}, want 7"
          # The WiFi still cannot reach SSH, bridge or not.
          box.fail(f"{speaker} curl -s --max-time 3 telnet://10.42.0.1:22 </dev/null")

      with subtest("revoking takes the internet away again"):
          box.succeed(f"{sock} -X POST http://netd/devices/{helper_mac}/revoke")
          status, _ = box.execute(f"{helper} curl -s --max-time 5 {internet}")
          assert status == 7, f"revoked phone: curl exited {status}, want 7"
          box.fail(f"{speaker} busybox ping -c1 -W2 {helper_ip}")

      with subtest("grants survive a firewall reload and a helper restart"):
          box.succeed("systemctl reload nftables")
          box.wait_until_succeeds(f"{speaker} curl -sf --max-time 5 {internet}", timeout=30)
          # Empty the sets first, as a reboot would: the restarted helper
          # must restore the grant from its file, not find it still there.
          box.succeed("nft flush set inet djalgorhythm-portal granted")
          box.succeed("nft flush set bridge djalgorhythm-isolation granted")
          box.succeed("systemctl restart djalgorhythm-netd")
          box.wait_for_unit("djalgorhythm-netd.service")
          box.wait_until_succeeds(f"nft list set inet djalgorhythm-portal granted | grep -q {speaker_mac}")
          box.succeed(f"nft list set bridge djalgorhythm-isolation granted | grep -q {speaker_mac}")
          box.wait_until_succeeds(f"{speaker} curl -sf --max-time 5 {internet}", timeout=30)
          box.succeed(f"grep -qx {speaker_mac} /var/lib/djalgorhythm-netd/granted")
    '';
  };

  tailscale =
    let
      # A self-signed headscale, as nixpkgs' own headscale test sets it up:
      # the tailnet's control server, inside the test.
      cert = pkgs.runCommand "headscale-cert" { nativeBuildInputs = [ pkgs.openssl ]; } ''
        mkdir $out
        openssl req -x509 -newkey rsa:2048 -sha256 -days 365 -nodes \
          -out $out/cert.pem -keyout $out/key.pem \
          -subj '/CN=headscale' -addext "subjectAltName=DNS:headscale"
      '';
      loginServer = "--login-server=https://headscale";
    in
    test {
      name = "djalgorhythm-appliance-tailscale";

      nodes.headscale = {
        services.headscale = {
          enable = true;
          port = 8080;
          settings = {
            server_url = "https://headscale";
            ip_prefixes = [ "100.64.0.0/10" ];
            derp = {
              server = {
                enabled = true;
                region_id = 999;
                stun_listen_addr = "0.0.0.0:3478";
              };
              urls = [ ];
            };
            dns = {
              base_domain = "tailnet";
              override_local_dns = false;
            };
          };
        };
        services.nginx = {
          enable = true;
          virtualHosts.headscale = {
            addSSL = true;
            sslCertificate = "${cert}/cert.pem";
            sslCertificateKey = "${cert}/key.pem";
            locations."/" = {
              proxyPass = "http://127.0.0.1:8080";
              proxyWebsockets = true;
            };
          };
        };
        networking.firewall = {
          allowedTCPPorts = [
            80
            443
          ];
          allowedUDPPorts = [ 3478 ];
        };
        environment.systemPackages = [ pkgs.headscale ];
      };

      nodes.box = {
        imports = [
          (box completeEnv)
          headless
        ];
        systemd.network.networks."20-upstream".enable = false;
        boot.kernelModules = [ "mac80211_hwsim" ];
        boot.extraModprobeConfig = "options mac80211_hwsim radios=1";
        security.pki.certificateFiles = [ "${cert}/cert.pem" ];
        # The one difference from a real box: the tailnet is headscale.
        services.tailscale.extraUpFlags = [ loginServer ];
        environment.systemPackages = [ pkgs.jq ];
      };

      # The owner's phone, somewhere on the internet, on the same tailnet.
      nodes.phone = {
        services.tailscale.enable = true;
        security.pki.certificateFiles = [ "${cert}/cert.pem" ];
        environment.systemPackages = [ pkgs.curl ];
      };

      testScript =
        { nodes, ... }:
        ''
          import json

          start_all()
          headscale.wait_for_unit("headscale.service")
          headscale.wait_for_open_port(443)
          headscale.succeed("headscale users create party")
          key = headscale.succeed("headscale preauthkeys -u 1 create --reusable").strip().splitlines()[-1]

          tray = json.loads(box.succeed("cat /etc/xdg/waybar/config"))["custom/tailscale"]
          status = tray["exec"]
          page = "djalgorhythm-tailscale-page"

          def tray_state():
              return json.loads(box.succeed(f"sudo -u dj {status}"))

          with subtest("without a key the box waits to be joined, and says so"):
              box.wait_for_unit("tailscaled.service")
              box.wait_until_succeeds("systemctl show -p Result --value tailscaled-autoconnect.service | grep -qx exec-condition")
              box.wait_until_succeeds("tailscale status --json | jq -e '.BackendState == \"NeedsLogin\"'")
              assert tray_state()["class"] == "off", tray_state()
              prefs = json.loads(box.succeed("tailscale debug prefs"))
              assert prefs["RunSSH"] and prefs["OperatorUser"] == "dj", prefs
              assert not prefs["CorpDNS"] and not prefs["RouteAll"], prefs

          with subtest("the kiosk user can start a login, and the window shows its code"):
              box.succeed("sudo -u dj setsid tailscale up ${loginServer} ${lib.escapeShellArgs nodes.box.services.tailscale.extraSetFlags} >/tmp/login.log 2>&1 &")
              try:
                  box.wait_until_succeeds("tailscale status --json | jq -e '.AuthURL != \"\"'", timeout=60)
              except Exception:
                  print(box.execute("cat /tmp/login.log; tailscale status --json | jq '{BackendState, AuthURL}'; journalctl -u tailscaled | grep -iE 'login|auth|control' | tail -20")[1])
                  raise
              assert tray_state()["class"] == "pending", tray_state()
              box.succeed(f"sudo -u dj {page} /tmp/page.html")
              box.succeed("grep -q 'Join a tailnet' /tmp/page.html")
              box.succeed("grep -q '<svg' /tmp/page.html")
              box.succeed("pkill -x tailscale || true")

          with subtest("an auth key in the env file joins the box"):
              box.succeed(
                  "rm /var/lib/djalgorhythm-secrets/djalgorhythm.env",
                  "cat ${completeEnv} > /var/lib/djalgorhythm-secrets/djalgorhythm.env",
                  f"echo 'DJALGORHYTHM_TAILSCALE_AUTHKEY= {key} ' >> /var/lib/djalgorhythm-secrets/djalgorhythm.env",
                  "systemctl restart djalgorhythm-config",
              )
              box.succeed(f"test \"$(cat /run/djalgorhythm-config/tailscale-authkey)\" = '{key}'")
              box.succeed("test \"$(stat -c %a /run/djalgorhythm-config/tailscale-authkey)\" = 600")
              box.succeed("systemctl restart tailscaled-autoconnect")
              box.wait_until_succeeds("tailscale status --json | jq -e '.BackendState == \"Running\"'", timeout=90)
              state = tray_state()
              assert state["class"] == "on", state
              box.wait_until_succeeds("tailscale serve status --json | jq -e '.TCP.\"80\"'", timeout=30)

          with subtest("the window then offers the chat on the tailnet"):
              box.wait_for_unit("djalgorhythm.service")
              box.wait_until_succeeds("test -s /run/djalgorhythm/invites.json")
              box.succeed(f"sudo -u dj {page} /tmp/page.html")
              box.succeed("grep -q 'ssh root@' /tmp/page.html")
              box.succeed("grep -q '<svg' /tmp/page.html")

          box_ip = box.succeed("tailscale ip -4").strip()
          # tailscale serve answers by name only (the QR code uses it too).
          host = box.succeed("tailscale status --json | jq -r .Self.DNSName").strip().rstrip(".")
          to = f"--resolve {host}:80:{box_ip}"
          admin = box.succeed("jq -r .admin /run/djalgorhythm/invites.json | sed -E 's#^https?://[^/]+##'").strip()

          with subtest("a phone on the tailnet joins the chat as admin"):
              phone.succeed(f"tailscale up ${loginServer} --auth-key {key}")
              phone.wait_until_succeeds(f"tailscale ping {box_ip}", timeout=60)
              out = phone.wait_until_succeeds(
                  f"curl -s -o /dev/null -w '%{{http_code}} %{{redirect_url}}' -c /tmp/jar {to} 'http://{host}{admin}&next=/chat'",
                  timeout=60,
              )
              assert out.startswith("303 ") and out.endswith("/chat"), out
              upgrade = phone.succeed(
                  f"curl -s -i -N -b /tmp/jar --max-time 3 {to} "
                  "-H 'Connection: Upgrade' -H 'Upgrade: websocket' -H 'Sec-WebSocket-Version: 13' "
                  # RFC 6455's own sample nonce, not a credential.
                  "-H 'Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==' "  # pragma: allowlist secret
                  f"-H 'Origin: http://{host}' http://{host}/chat/ws || true"
              )
              assert "101 Switching Protocols" in upgrade, upgrade
              assert phone.succeed(f"curl -s -o /dev/null -w '%{{http_code}}' {to} http://{host}/metrics") == "404"
              # The bare name lands on the join page, not on nginx's own port behind serve.
              root = phone.succeed(f"curl -s -o /dev/null -w '%{{http_code}} %{{redirect_url}}' {to} http://{host}/")
              assert root == f"302 http://{host}/join?next=/chat", root

          with subtest("the tailnet reaches nothing else, and granted WiFi devices not the tailnet"):
              # Only what tailscaled serves itself answers on the tailnet address.
              phone.fail(f"curl -s --max-time 3 http://{box_ip}:8080/")
              phone.fail(f"curl -s --max-time 3 http://{box_ip}:8081/")
              box.succeed("nft list chain inet djalgorhythm-portal forward | grep -q 'oifname != { \"djbr0\", \"tailscale0\" }'")
        '';
    };

  setup = test {
    name = "djalgorhythm-appliance-setup";

    nodes.box = {
      imports = [
        (box incompleteEnv)
        headless
      ];
      # A radio, so hostapd gets as far as deciding not to start.
      boot.kernelModules = [ "mac80211_hwsim" ];
      boot.extraModprobeConfig = "options mac80211_hwsim radios=1";
    };

    testScript = ''
      box.start()
      box.wait_for_unit("djalgorhythm-config.service")

      with subtest("every problem with the env file is listed"):
          missing = box.succeed("cat /run/djalgorhythm-config/missing")
          for expected in [
              "DJALGORHYTHM_SPOTIFY_CLIENT_SECRET",
              "DJALGORHYTHM_SPOTIFY_PLAYLIST_ID",
              "DJALGORHYTHM_LLM_PROVIDER",
              "DJALGORHYTHM_WIFI_PSK must be 8 to 63 characters",
              "DJALGORHYTHM_WIFI_SSID must be at most 32 bytes",
          ]:
              assert expected in missing, f"{expected!r} not in {missing!r}"
          assert "DJALGORHYTHM_SPOTIFY_CLIENT_ID\n" not in missing

      with subtest("nothing crash-loops on it: the services are skipped, not failed"):
          # sshd because the file names no key.
          for unit in ["djalgorhythm", "hostapd", "sshd"]:
              box.wait_until_succeeds(f"systemctl show -p Result --value {unit}.service | grep -qx exec-condition")
              box.succeed(f"! systemctl is-failed {unit}.service")
    '';
  };

  desktop = test {
    name = "djalgorhythm-appliance-desktop";

    nodes.box = {
      imports = [ (box completeEnv) ];
      virtualisation.resolution = {
        x = 1920;
        y = 1080;
      };
      # No GPU in the VM; wlroots renders in software.
      environment.sessionVariables.WLR_RENDERER = "pixman";
      # pactl: the PulseAudio view of PipeWire is what Chromium asks.
      environment.systemPackages = [ pkgs.pulseaudio ];
    };

    testScript = ''
      import json
      import re

      box.start()

      with subtest("the kiosk user is logged into labwc"):
          box.wait_for_unit("greetd.service")
          box.wait_until_succeeds("pgrep -u dj -x labwc", timeout=120)

      with subtest("the big screen opens as admin"):
          box.wait_until_succeeds("pgrep -u dj -f 'chromium.*chat/screen'", timeout=180)
          box.wait_until_succeeds("pgrep -u dj -f waybar")
          # Chromium needs a moment to paint the room.
          box.sleep(15)
          box.screenshot("big-screen")

      with subtest("the panel pairs Bluetooth speakers, which play as a source only and beat HDMI"):
          # No adapter in a VM: the wiring only; the radio is checked on the NUC.
          bt = json.loads(box.succeed("cat /etc/xdg/waybar/config"))["bluetooth"]
          assert bt["on-click"].endswith("/bin/blueman-manager"), bt
          box.succeed("test -x " + bt["on-click"])
          box.succeed("grep -q 'key=\"W-a\"' /etc/xdg/labwc/rc.xml")
          box.succeed("grep -q blueman-applet /etc/xdg/labwc/autostart")
          # wireplumber finds its drop-ins through the XDG_DATA_DIRS its unit sets.
          unit = box.succeed("cat /etc/systemd/user/wireplumber.service.d/*.conf")
          found = re.search(r'XDG_DATA_DIRS=([^" ]+)', unit)
          assert found, unit
          dirs = found.group(1).split(":")
          wp = box.succeed(
              "cat " + " ".join(f"{d}/wireplumber/wireplumber.conf.d/51-bluetooth-speakers.conf" for d in dirs)
              + " 2>/dev/null || true"
          )
          assert "a2dp_source" in wp and "hfp_ag" not in wp and "3000" in wp, wp

      with subtest("the visuals follow the music to a new output, as to a connected speaker"):
          # A null sink stands in for the speaker: when it becomes the default,
          # the visuals' capture must listen to it, not to the output it left.
          dj = "sudo -u dj XDG_RUNTIME_DIR=/run/user/$(id -u dj) "
          box.wait_until_succeeds(dj + "pactl info", timeout=60)
          box.succeed(dj + "pactl load-module module-null-sink sink_name=speaker")
          box.succeed(dj + "pactl set-default-sink speaker")
          box.wait_until_succeeds(
              dj + "pw-link -l | grep -A2 '^speaker:monitor_FL' | grep -q djalgorhythm-visuals-capture",
              timeout=30,
          )

      with subtest("the Spotify app's position is published for the lyrics"):
          # Spotify does not play in a VM, so no state.json appears; the
          # helper runs and the service can read where it would write.
          box.wait_until_succeeds("pgrep -u dj -f djalgorhythm-playback", timeout=60)
          box.succeed("test \"$(stat -c '%a %U %G' /run/djalgorhythm-player)\" = '750 dj djalgorhythm'")

      with subtest("the big screen can hear the music, and only it"):
          # The virtual microphone the background listens to is offered as a
          # source where Chromium looks for one: PipeWire's PulseAudio side.
          # (Without a fixed channel layout PipeWire has the node but
          # pipewire-pulse does not list it.)
          box.wait_until_succeeds(
              "sudo -u dj XDG_RUNTIME_DIR=/run/user/$(id -u dj) pactl list sources short"
              " | grep -q djalgorhythm-visuals",
              timeout=60,
          )
          # ...and Chromium may grant it to the room's origin alone.
          policy = box.succeed("cat /etc/chromium/policies/managed/extra.json")
          # The panel offers display settings, and the tool behind it is there.
          box.succeed("grep -q custom/displays /etc/xdg/waybar/config")
          box.succeed("grep -q 'key=\"W-d\"' /etc/xdg/labwc/rc.xml")
          box.succeed("command -v wdisplays")
          assert '"AudioCaptureAllowedUrls":["http://127.0.0.1:8080"]' in policy, policy
    '';
  };

  luks-live = test {
    name = "djalgorhythm-appliance-luks-live";
    nodes = { };
    testScript = mediaHelpers + ''
      # A 6G stick written the way build-appliance writes one: the sealed image,
      # then the root partition grown over the rest.
      stick = os.path.join(tmp, "stick.raw")
      subprocess.run(["cp", "${liveSealed}/image.raw", stick], check=True)
      os.chmod(stick, 0o644)
      subprocess.run(["truncate", "-s", "6G", stick], check=True)
      subprocess.run(["${seal}/bin/grow-root", stick], check=True)
      live_cmd = "${
        startCommand {
          stick = "@STICK@";
          stickFormat = "raw";
        }
      }"
      live = create_machine(live_cmd.replace("@STICK@", stick), name="live")
      live.start()

      with subtest("a wrong password is refused, the right one unlocks"):
          unlock(live, "not-the-password")
          unlock(live)
          live.wait_for_unit("multi-user.target")
          live.succeed("findmnt -no SOURCE / | grep -qx /dev/mapper/root")
          live.succeed("cryptsetup isLuks /dev/disk/by-partlabel/djalgo-root")

      with subtest("the env file came in sealed, and nowhere else"):
          live.succeed("test \"$(stat -c %a /var/lib/djalgorhythm-secrets/djalgorhythm.env)\" = 600")
          live.wait_for_unit("djalgorhythm-config.service")
          live.succeed("test ! -s /run/djalgorhythm-config/missing")
          live.succeed("findmnt /boot")
          live.fail("ls /boot/djalgorhythm.env")

      with subtest("the filesystem fills the grown partition"):
          size = int(live.succeed("lsblk -bno SIZE /dev/disk/by-partlabel/djalgo-root").strip())
          assert size > 5 * 1024**3, f"root partition is {size} bytes, want it grown to ~6G"
          fs = int(live.succeed("df -B1 --output=size / | tail -1").strip())
          assert fs > 5 * 1024**3, f"root filesystem is {fs} bytes"
    '';
  };

  installer = test {
    name = "djalgorhythm-appliance-installer";
    nodes = { };
    testScript = mediaHelpers + ''
      stick = overlay("installer.qcow2", "${installerSealed}/image.raw", "12G")
      disk = overlay("nvme.qcow2")

      with subtest("two internal disks: the installer refuses and touches neither"):
          spare = overlay("spare.qcow2")
          cmd = "${
            startCommand {
              stick = "@STICK@";
              nvme = [
                "@A@"
                "@B@"
              ];
            }
          }"
          refuse = create_machine(cmd.replace("@STICK@", stick).replace("@A@", disk).replace("@B@", spare), name="refuse")
          refuse.start()
          unlock(refuse)
          refuse.wait_for_console_text("Expected exactly one internal disk")
          refuse.wait_for_unit("multi-user.target")
          refuse.succeed("! blkid /dev/nvme0n1 /dev/nvme1n1")
          # Leave an old system's LVM volume on the target, as a NUC that ran
          # another OS has: the next boot activates it and it holds the disk.
          refuse.succeed(
              "pvcreate -q /dev/nvme0n1",
              "vgcreate -q oldsystem /dev/nvme0n1",
              "lvcreate -q -L 1G -n root oldsystem",
              "mkfs.ext4 -q /dev/oldsystem/root",
          )
          refuse.shutdown()

      with subtest("one internal disk: installed after the countdown, then powered off"):
          cmd = "${
            startCommand {
              stick = "@STICK@";
              nvme = [ "@A@" ];
            }
          }"
          installer = create_machine(cmd.replace("@STICK@", stick).replace("@A@", disk), name="installer")
          installer.start()
          unlock(installer)
          # Not asked again: the password from boot is reused.
          installer.wait_for_console_text("Installing in")
          installer.wait_for_console_text("Releasing what still uses")
          installer.wait_for_console_text("Copying the system")
          installer.wait_for_console_text("Installed. Remove the stick", timeout=1800)
          installer.wait_for_shutdown()

      with subtest("the NUC boots from its own disk with the same password"):
          cmd = "${startCommand { nvme = [ "@A@" ]; }}"
          nuc = create_machine(cmd.replace("@A@", disk), name="nuc")
          nuc.start()
          unlock(nuc)
          nuc.wait_for_unit("multi-user.target")
          nuc.succeed("findmnt -no SOURCE / | grep -qx /dev/mapper/root")
          nuc.succeed("test -b /dev/disk/by-partlabel/djalgo-disk-root")
          nuc.succeed("test -b /dev/disk/by-partlabel/djalgo-disk-esp")
          nuc.succeed("test \"$(stat -c %a /var/lib/djalgorhythm-secrets/djalgorhythm.env)\" = 600")
          nuc.wait_for_unit("djalgorhythm-config.service")
          nuc.succeed("test ! -s /run/djalgorhythm-config/missing")
          nuc.succeed("test -e /boot/EFI/Linux/*.efi")
    '';
  };

  wiper = test {
    name = "djalgorhythm-appliance-wiper";
    nodes = { };
    testScript = mediaHelpers + ''
      import glob
      raw = glob.glob("${wiperImage}/*.raw")[0]
      stick = overlay("wiper.qcow2", raw, "4G")
      # A disk with an old system's LVM, and one with a plain partition table
      # whose size is no whole number of MiB (the backup GPT must go too).
      lvm = overlay("lvm.qcow2", size="1G")
      odd = overlay("odd.qcow2", size="1073742336")
      cmd = "${
        startCommand {
          stick = "@STICK@";
          nvme = [
            "@A@"
            "@B@"
          ];
        }
      }".replace("@STICK@", stick).replace("@A@", lvm).replace("@B@", odd)

      def boot(name):
          machine = create_machine(cmd, name=name)
          machine.start()
          machine.wait_for_console_text("Wiping in")
          return machine

      with subtest("any key aborts, and nothing is touched"):
          setup = boot("setup")
          setup.send_console("x")
          setup.wait_for_console_text("Aborted; no disk was touched")
          setup.wait_for_unit("multi-user.target")
          # The stick itself is never a candidate.
          setup.succeed("test -b /dev/disk/by-partlabel/djalgo-wipe-root")
          setup.succeed(
              "pvcreate -q /dev/nvme0n1",
              "vgcreate -q oldsystem /dev/nvme0n1",
              "lvcreate -q -L 512M -n root oldsystem",
              "mkfs.ext4 -q /dev/oldsystem/root",
              "printf 'label: gpt\\n,\\n' | sfdisk -q /dev/nvme1n1",
              "udevadm settle",
              "mkfs.ext4 -q /dev/nvme1n1p1",
          )
          setup.shutdown()

      with subtest("after the countdown every disk but the stick is wiped, then it powers off"):
          wiper = boot("wiper")
          wiper.wait_for_console_text("Releasing what still uses")
          wiper.wait_for_console_text(r"nvme0n1 +\[[#.]+\] +\d+%  pass 2/2")
          wiper.wait_for_console_text(r"nvme1n1 +\[[#.]+\] +\d+%  pass 2/2")
          wiper.wait_for_console_text("All disks wiped", timeout=600)
          wiper.wait_for_shutdown()

      with subtest("nothing is left on the disks; the stick still boots"):
          check = boot("check")
          check.send_console("x")
          check.wait_for_unit("multi-user.target")
          check.succeed("! blkid -p /dev/nvme0n1 /dev/nvme1n1")
          check.succeed("! sfdisk -d /dev/nvme1n1")
          check.succeed("! vgs oldsystem")
          check.succeed("test -b /dev/disk/by-partlabel/djalgo-wipe-root")
          check.shutdown()
    '';
  };

}
