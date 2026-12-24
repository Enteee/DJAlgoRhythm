# The desktop: labwc, logged in automatically, with the big-screen view of the
# chat in a fullscreen Chromium window and the Spotify app behind it.
#
# Every connected display shows the same picture. wlroots compositors have no
# output mirroring of their own, so djalgorhythm-mirror runs wl-mirror
# fullscreen on every output but the first and keeps that true as a beamer is
# plugged in or out.
#
# The big screen's background moves with the music (lib/visuals in the web
# UI). PipeWire offers it a virtual microphone carrying whatever the speakers
# play, and a Chromium policy grants that microphone to the room's loopback
# origin only, without a prompt. Nothing is recorded or leaves the box.
#
# Keys: Super+B big screen, Super+C chat (admin), Super+S Spotify,
# Super+D displays, Super+T terminal, Super+R remote access (Tailscale), F11 toggles fullscreen. The panel at the bottom has the
# same launchers; it is hidden while a window is fullscreen.
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.djalgorhythm.appliance;
  user = cfg.kioskUser;
  local = "http://127.0.0.1:8080";

  chromiumFlags = chromiumFlagsFor "djalgorhythm-kiosk";

  # A profile of its own makes a window its own browser, which runs until the
  # window closes; one opened in the kiosk's profile hands over and exits.
  chromiumFlagsFor =
    profile:
    lib.escapeShellArgs ([
      "--user-data-dir=/home/${user}/.local/share/${profile}"
      "--ozone-platform=wayland"
      "--no-first-run"
      "--no-default-browser-check"
      "--noerrdialogs"
      "--disable-session-crashed-bubble"
      "--hide-crash-restore-bubble"
      "--password-store=basic"
      "--autoplay-policy=no-user-gesture-required"
      "--check-for-update-interval=31536000"
      # The big screen draws on canvases every frame; on the NUC's GPU, not in
      # software, whatever Chromium's blocklist thinks of its driver.
      "--ignore-gpu-blocklist"
      "--enable-gpu-rasterization"
      "--enable-zero-copy"
    ]);

  # Opens one of the room's pages in the shared kiosk profile, which holds the
  # admin session cookie. A second call opens a new window in the running
  # browser rather than a second browser.
  open = pkgs.writeShellApplication {
    name = "djalgorhythm-open";
    runtimeInputs = [ pkgs.chromium ];
    text = ''
      case "''${1:-screen}" in
        screen) exec chromium ${chromiumFlags} --app=${local}/chat/screen ;;
        chat) exec chromium ${chromiumFlags} --app=${local}/chat ;;
        *) echo "usage: djalgorhythm-open screen|chat" >&2; exit 2 ;;
      esac
    '';
  };

  # The first thing on screen. It waits for DJAlgoRhythm to publish its invite
  # links, joins as admin through loopback (the cookie is then valid for
  # every 127.0.0.1:8080 page, which is also where the Spotify login returns)
  # and lands on the big screen. While the configuration is incomplete it shows
  # what is missing instead.
  kiosk = pkgs.writeShellApplication {
    name = "djalgorhythm-kiosk";
    runtimeInputs = [
      pkgs.chromium
      pkgs.coreutils
      pkgs.gnused
      pkgs.jq
    ];
    text = ''
      invites=/run/djalgorhythm/invites.json
      missing=/run/djalgorhythm-config/missing

      show_setup() {
        page="''${XDG_RUNTIME_DIR:-/tmp}/djalgorhythm-setup.html"
        {
          cat ${./setup-head.html}
          sed -e 's/&/\&amp;/g' -e 's/</\&lt;/g' -e 's/>/\&gt;/g' -e 's|.*|<li><code>&</code></li>|' "$missing"
          cat ${./setup-tail.html}
        } > "$page"
        exec chromium ${chromiumFlags} --app="file://$page"
      }

      while true; do
        if [[ -s "$missing" ]]; then
          show_setup
        fi

        if [[ -s "$invites" ]]; then
          # The links name the WiFi address; the kiosk goes through loopback.
          path=$(jq -r .admin "$invites" | sed -E 's#^https?://[^/]+##')
          chromium ${chromiumFlags} --app="${local}$path&next=/chat/screen" || true
          # Closed by accident or crashed: bring the screen back.
          sleep 2
          continue
        fi

        sleep 1
      done
    '';
  };

  mirror = pkgs.writeShellApplication {
    name = "djalgorhythm-mirror";
    runtimeInputs = [
      pkgs.wlr-randr
      pkgs.wl-mirror
      pkgs.jq
      pkgs.coreutils
      pkgs.gnugrep
    ];
    text = ''
      declare -A mirrors=()

      while true; do
        mapfile -t outputs < <(wlr-randr --json | jq -r '.[] | select(.enabled) | .name' || true)
        primary="''${outputs[0]:-}"

        # Stop mirrors whose output went away or became the primary.
        for out in "''${!mirrors[@]}"; do
          if [[ "$out" == "$primary" ]] || ! printf '%s\n' "''${outputs[@]}" | grep -qx -- "$out"; then
            kill "''${mirrors[$out]}" 2>/dev/null || true
            unset "mirrors[$out]"
          fi
        done

        # Start one for every other output that has none running.
        for out in "''${outputs[@]:1}"; do
          pid="''${mirrors[$out]:-}"
          if [[ -z "$pid" ]] || ! kill -0 "$pid" 2>/dev/null; then
            wl-mirror --fullscreen-output "$out" --fullscreen "$primary" &
            mirrors[$out]=$!
          fi
        done

        sleep 2
      done
    '';
  };

  # The Spotify app's position for the big screen's lyrics. It runs in the
  # kiosk session because that is where the app's MPRIS interface is: on the
  # kiosk user's session bus, which the djalgorhythm service cannot reach
  # (ProtectHome, and the bus only takes its own user). Four times a second it
  # writes track, position and play state to a file the service reads; a file
  # that stops changing means the helper or the app is gone, and the service
  # falls back to the Web API. The loop itself is playback-bridge.sh, which the
  # dev room (scripts/dev-room.sh) runs too.
  playback = pkgs.writeShellApplication {
    name = "djalgorhythm-playback";
    runtimeInputs = [
      pkgs.systemd
      pkgs.jq
      pkgs.coreutils
    ];
    text = ''
      exec ${lib.getExe pkgs.bash} ${./playback-bridge.sh} ${cfg.playbackStateFile}
    '';
  };

  # Tailscale in the panel (tailscale.nix). The button says whether the box is
  # on a tailnet, and whose; clicking it opens a window that follows the
  # state: the QR code of Tailscale's login URL until the box has joined, then
  # whose tailnet it is on and a QR code of the chat there, for a phone that
  # cannot be on the party WiFi.
  tailscaleStatus = pkgs.writeShellApplication {
    name = "djalgorhythm-tailscale-status";
    runtimeInputs = [
      config.services.tailscale.package
      pkgs.jq
    ];
    text = ''
      status=$(tailscale status --json --peers=false 2>/dev/null) || status=""
      jq -cn --arg s "$status" '
        ($s | try fromjson catch null) as $st
        | if $st == null then {text: "Remote", class: "error", tooltip: "Tailscale is not running"}
          elif ($st.AuthURL // "") != "" then {text: "Scan the code", class: "pending", tooltip: "Waiting for someone to approve the box"}
          elif $st.BackendState == "Running" then {
            text: ($st.CurrentTailnet.Name // "Tailnet"),
            class: "on",
            tooltip: "On \($st.CurrentTailnet.Name // "a tailnet"), joined by \($st.User[$st.Self.UserID | tostring].LoginName // "someone")\n\($st.Self.DNSName | rtrimstr("."))  \($st.Self.TailscaleIPs[0] // "")"
          }
          elif $st.BackendState == "NeedsMachineAuth" then {text: "Awaiting approval", class: "pending", tooltip: "The tailnet admin has to approve this box"}
          elif $st.BackendState == "NeedsLogin" or $st.BackendState == "Stopped" then {text: "Remote", class: "off", tooltip: "Not on a tailnet. Click to join one."}
          else {text: "Remote", class: "starting", tooltip: "Tailscale is starting"}
          end'
    '';
  };

  # Writes the window's page; it reloads itself, so rewriting it is enough.
  tailscalePage = pkgs.writeShellApplication {
    name = "djalgorhythm-tailscale-page";
    runtimeInputs = [
      config.services.tailscale.package
      pkgs.jq
      pkgs.qrencode
      pkgs.gnused
      pkgs.coreutils
    ];
    text = ''
      page=$1
      invites=/run/djalgorhythm/invites.json

      esc() { sed -e 's/&/\&amp;/g' -e 's/</\&lt;/g' -e 's/>/\&gt;/g' -e 's/"/\&quot;/g' <<< "$1"; }
      qr() { qrencode -t SVG -m 2 -s 8 -o - "$1" | sed '1,/<svg/{/<svg/!d}'; }

      status=$(tailscale status --json --peers=false 2>/dev/null) || status='{}'
      field() { jq -r "$1 // \"\"" <<< "$status"; }
      state=$(field .BackendState)
      auth=$(field .AuthURL)

      if [[ -n "$auth" ]]; then
        body="<h1>Join a tailnet</h1>
          <div class=qr>$(qr "$auth")</div>
          <ol><li>Scan this with a phone.</li><li>Sign in to Tailscale and approve the device.</li></ol>
          <p class=warn>Whoever approves can log into this box as root, over Tailscale SSH.</p>"
      elif [[ "$state" == Running ]]; then
        tailnet=$(field .CurrentTailnet.Name)
        owner=$(jq -r '.User[.Self.UserID | tostring].LoginName // ""' <<< "$status")
        host=$(field .Self.DNSName); host=''${host%.}
        body="<h1>On $(esc "$tailnet")</h1>
          <p>Joined by <b>$(esc "$owner")</b>.</p>"
        if [[ -s "$invites" ]]; then
          link="http://$host$(jq -r .admin "$invites" | sed -E 's#^https?://[^/]+##')&next=/chat"
          body+="<div class=qr>$(qr "$link")</div>
            <p>The chat as admin, from any device on this tailnet (scan it with the phone
            that shares its internet with the box).</p>"
        fi
        body+="<p class=small>Remote support: <code>ssh root@$(esc "$host")</code></p>"
      elif [[ "$state" == NeedsMachineAuth ]]; then
        body="<h1>Waiting for approval</h1><p>The tailnet's admin has to approve this box.</p>"
      elif [[ "$state" == NeedsLogin || "$state" == Stopped ]]; then
        body="<h1>Getting a login code…</h1>"
      elif [[ -z "$state" ]]; then
        body="<h1>Tailscale is not running</h1>"
      else
        body="<h1>Starting Tailscale…</h1>"
      fi

      cat > "$page.tmp" <<EOF
      <!doctype html><html><head><meta charset="utf-8">
      <meta http-equiv="refresh" content="2">
      <title>DJAlgoRhythm remote access</title>
      <style>
        body { font-family: "Noto Sans", sans-serif; background: #171a21; color: #e7e9ee;
               display: flex; justify-content: center; align-items: center; min-height: 100vh; margin: 0; }
        main { max-width: 34rem; padding: 2rem; text-align: center; }
        h1 { color: #1db954; }
        .qr svg { width: 18rem; height: 18rem; background: #fff; border-radius: 8px; }
        ol { text-align: left; display: inline-block; }
        .warn { color: #f0d9a8; }
        .small { color: #9aa3b5; }
        code { color: #e7e9ee; }
      </style></head>
      <body><main>$body</main></body></html>
      EOF
      mv "$page.tmp" "$page"
    '';
  };

  tailscaleWindow = pkgs.writeShellApplication {
    name = "djalgorhythm-tailscale";
    runtimeInputs = [
      config.services.tailscale.package
      pkgs.jq
      pkgs.chromium
      pkgs.util-linux
      tailscalePage
    ];
    text = ''
      page="''${XDG_RUNTIME_DIR:-/tmp}/djalgorhythm-tailscale.html"

      # Not on a tailnet and no login under way: start one. It runs until
      # someone approves, and the URL to approve it at appears in the status.
      # `up`, not `login`: login makes a new profile, without the operator
      # setting that lets this user start it at all.
      status=$(tailscale status --json --peers=false 2>/dev/null) || status='{}'
      state=$(jq -r '.BackendState // ""' <<< "$status")
      auth=$(jq -r '.AuthURL // ""' <<< "$status")
      if [[ ( "$state" == NeedsLogin || "$state" == Stopped ) && -z "$auth" ]]; then
        setsid tailscale up ${lib.escapeShellArgs config.services.tailscale.extraSetFlags} >/dev/null 2>&1 &
      fi

      djalgorhythm-tailscale-page "$page"
      (while sleep 2; do djalgorhythm-tailscale-page "$page"; done) &
      writer=$!
      trap 'kill "$writer" 2>/dev/null || true' EXIT
      chromium ${chromiumFlagsFor "djalgorhythm-tailscale"} --app="file://$page" || true
    '';
  };

  blueman = "${pkgs.blueman}/bin/blueman-manager";

  autostart = pkgs.writeShellScript "labwc-autostart" ''
    ${lib.getExe pkgs.waybar} >/dev/null 2>&1 &
    # Bluetooth's pairing agent (PIN and confirmation dialogs) and reconnects;
    # labwc does not run XDG autostart.
    ${pkgs.blueman}/bin/blueman-applet >/dev/null 2>&1 &
    ${lib.getExe mirror} &
    ${lib.getExe pkgs.spotify} >/dev/null 2>&1 &
    (while true; do ${lib.getExe playback}; sleep 2; done) >/dev/null 2>&1 &
    # After Spotify, so the big screen opens on top of it.
    sleep 3
    ${lib.getExe kiosk} &
  '';

  waybarConfig = builtins.toJSON {
    layer = "top";
    position = "bottom";
    height = 34;
    modules-left = [
      "custom/screen"
      "custom/chat"
      "custom/spotify"
      "custom/terminal"
    ];
    modules-center = [ "clock" ];
    # The system's own settings, together on the right.
    modules-right = [
      "custom/tailscale"
      "network"
      "pulseaudio"
      "bluetooth"
      "custom/displays"
      "custom/power"
    ];
    "custom/screen" = {
      format = "📺 Screen";
      on-click = "${lib.getExe open} screen";
      tooltip = false;
    };
    "custom/chat" = {
      format = "💬 Chat";
      on-click = "${lib.getExe open} chat";
      tooltip = false;
    };
    "custom/spotify" = {
      format = "🎵 Spotify";
      on-click = lib.getExe pkgs.spotify;
      tooltip = false;
    };
    # Resolution, refresh rate, scale, rotation, position and on/off for every
    # connected output -- the NUC's two HDMI ports and whatever beamer is on
    # them. Every enabled output beyond the first stays a mirror of it
    # (djalgorhythm-mirror); switching one off here ends its mirror.
    "custom/displays" = {
      # With the emoji selector (U+FE0F), so it is drawn from the colour emoji
      # font like the other buttons' icons; the bare character falls back to
      # a text font with other metrics and sits off the line.
      format = "🖥️ Displays";
      on-click = lib.getExe pkgs.wdisplays;
      tooltip = false;
    };
    "custom/terminal" = {
      format = "⌨ Terminal";
      on-click = lib.getExe pkgs.foot;
      tooltip = false;
    };
    # Whose tailnet the box is on; a click joins one, or shows the chat's code.
    "custom/tailscale" = {
      exec = lib.getExe tailscaleStatus;
      return-type = "json";
      interval = 5;
      on-click = lib.getExe tailscaleWindow;
    };
    clock.format = "{:%H:%M}";
    # Says at a glance whether the box has its upstream (Spotify needs it).
    network = {
      format-ethernet = "🌐 {ifname}";
      format-wifi = "🌐 {ifname}";
      format-disconnected = "⚠ no internet";
      tooltip-format = "{ifname} {ipaddr}";
    };
    pulseaudio = {
      format = "🔊 {volume}%";
      format-muted = "🔇";
      on-click = lib.getExe pkgs.pavucontrol;
    };
    # Speakers: which one plays; a click pairs and connects them (blueman).
    bluetooth = {
      format = "🔵 Bluetooth";
      format-off = "🔵 off";
      format-disabled = "🔵 off";
      format-no-controller = "";
      format-connected = "🔵 {device_alias}";
      format-connected-battery = "🔵 {device_alias} {device_battery_percentage}%";
      tooltip-format = "No speaker connected. Click to pair one.";
      tooltip-format-connected = "{device_enumerate}";
      tooltip-format-enumerate-connected = "{device_alias}";
      tooltip-format-enumerate-connected-battery = "{device_alias} {device_battery_percentage}%";
      on-click = blueman;
    };
    "custom/power" = {
      format = "⏻";
      on-click = "systemctl poweroff";
      tooltip-format = "Shut down";
    };
  };

  labwcRc = ''
    <?xml version="1.0"?>
    <labwc_config>
      <core><decoration>server</decoration></core>
      <keyboard>
        <keybind key="W-b"><action name="Execute" command="${lib.getExe open} screen"/></keybind>
        <keybind key="W-c"><action name="Execute" command="${lib.getExe open} chat"/></keybind>
        <keybind key="W-s"><action name="Execute" command="${lib.getExe pkgs.spotify}"/></keybind>
        <keybind key="W-d"><action name="Execute" command="${lib.getExe pkgs.wdisplays}"/></keybind>
        <keybind key="W-t"><action name="Execute" command="${lib.getExe pkgs.foot}"/></keybind>
        <keybind key="W-r"><action name="Execute" command="${lib.getExe tailscaleWindow}"/></keybind>
        <keybind key="W-a"><action name="Execute" command="${blueman}"/></keybind>
        <keybind key="F11"><action name="ToggleFullscreen"/></keybind>
        <keybind key="A-Tab"><action name="NextWindow"/></keybind>
        <keybind key="A-F4"><action name="Close"/></keybind>
      </keyboard>
      <!-- Fullscreen is left to labwc: Chromium's own start-fullscreen flag
           sizes the page smaller than the output under labwc, and a rule on top
           of it would toggle it back off. The app_id is derived from the URL the
           window was opened with: the
           kiosk opens the big screen through the admin join link, the panel
           opens it directly, and the setup page is a local file. -->
      <windowRules>
        <windowRule identifier="chrome-127.0.0.1__join*"><action name="ToggleFullscreen"/></windowRule>
        <windowRule identifier="chrome-127.0.0.1__chat_screen*"><action name="ToggleFullscreen"/></windowRule>
        <windowRule identifier="chrome-__*djalgorhythm-setup*"><action name="ToggleFullscreen"/></windowRule>
      </windowRules>
    </labwc_config>
  '';

  labwcMenu = ''
    <?xml version="1.0"?>
    <openbox_menu>
      <menu id="root-menu" label="DJAlgoRhythm">
        <item label="Big screen"><action name="Execute" command="${lib.getExe open} screen"/></item>
        <item label="Chat (admin)"><action name="Execute" command="${lib.getExe open} chat"/></item>
        <item label="Spotify"><action name="Execute" command="${lib.getExe pkgs.spotify}"/></item>
        <item label="Displays"><action name="Execute" command="${lib.getExe pkgs.wdisplays}"/></item>
        <item label="Terminal"><action name="Execute" command="${lib.getExe pkgs.foot}"/></item>
        <item label="Remote access"><action name="Execute" command="${lib.getExe tailscaleWindow}"/></item>
        <item label="Bluetooth speakers"><action name="Execute" command="${blueman}"/></item>
        <separator/>
        <item label="Shut down"><action name="Execute" command="systemctl poweroff"/></item>
      </menu>
    </openbox_menu>
  '';
in
{
  # The VM tests that boot whole media leave the desktop out, to keep their
  # images small; the stick and the installed NUC always have it.
  config = lib.mkIf cfg.desktop {
    nixpkgs.config.allowUnfreePredicate = pkg: builtins.elem (lib.getName pkg) [ "spotify" ];

    # The playback helper writes here; the service reads through its group.
    systemd.tmpfiles.rules = [
      "d ${dirOf cfg.playbackStateFile} 0750 ${user} djalgorhythm -"
    ];

    users.users.${user} = {
      isNormalUser = true;
      description = "DJAlgoRhythm kiosk";
      extraGroups = [
        "video"
        "audio"
        "input"
        # Reads the admin invite link the service writes.
        "djalgorhythm"
      ];
    };

    # Logged in on every boot and after every logout; there is no one to type
    # a password at a party.
    services.greetd = {
      enable = true;
      settings = rec {
        initial_session = {
          command = lib.getExe pkgs.labwc;
          inherit user;
        };
        default_session = initial_session;
      };
    };

    programs.labwc.enable = true;

    # Only writes the policy file: the kiosk's microphone (the visuals source
    # below) is granted to the room's own pages and nothing else -- not the
    # Spotify login, not any page a guest could get the kiosk to open.
    programs.chromium = {
      enable = true;
      extraOpts.AudioCaptureAllowedUrls = [ local ];
    };
    programs.xwayland.enable = true;

    environment.etc = {
      "xdg/labwc/autostart".source = autostart;
      "xdg/labwc/rc.xml".text = labwcRc;
      "xdg/labwc/menu.xml".text = labwcMenu;
      "xdg/waybar/config".text = waybarConfig;
      "xdg/waybar/style.css".source = ./waybar.css;
      "xdg/waybar/tailscale.svg".source = ./tailscale.svg;
    };

    environment.sessionVariables.NIXOS_OZONE_WL = "1";

    environment.systemPackages = [
      pkgs.chromium
      pkgs.spotify
      pkgs.foot
      pkgs.pavucontrol
      pkgs.wlr-randr
      pkgs.wl-mirror
      pkgs.wdisplays
      open
      # Writes the remote access window's page; handy over SSH too.
      tailscalePage
    ];

    fonts.packages = [
      pkgs.noto-fonts
      # The chat is full of emoji reactions.
      pkgs.noto-fonts-color-emoji
    ];

    # On by default with a desktop, and it brings 700 MiB of speech synthesis
    # voices that nothing here uses.
    services.speechd.enable = false;

    security.polkit.enable = true;
    security.rtkit.enable = true;

    # Bluetooth speakers, paired from the panel. Pairing always starts at the
    # box: it is never discoverable, and it is a source only (wireplumber below),
    # so no guest's phone can play through it. Pairings live in /var/lib/bluetooth
    # and trusted speakers reconnect on their own after a reboot.
    hardware.bluetooth = {
      enable = true;
      powerOnBoot = true;
      settings = {
        General = {
          Discoverable = false;
          FastConnectable = true;
          JustWorksRepairing = "never";
        };
        Policy = {
          AutoEnable = true;
          ReconnectAttempts = 7;
        };
      };
    };
    services.blueman.enable = true;
    # The kiosk user is no admin, and nobody is there to answer a password
    # prompt: blueman's own privileged helper is the kiosk's to use.
    security.polkit.extraConfig = ''
      polkit.addRule(function(action, subject) {
        if (action.id.indexOf("org.blueman.") == 0 && subject.user == "${user}") {
          return polkit.Result.YES;
        }
      });
    '';

    services.pipewire = {
      enable = true;
      alsa.enable = true;
      pulse.enable = true;
      # A beamer or TV with speakers takes over playback when it is plugged in;
      # the headphone jack is the fallback.
      # What the speakers play, offered as a microphone named "DJAlgoRhythm
      # visuals" for the big screen's background to listen to. It follows the
      # default output, so it keeps working when a beamer takes the audio, and it
      # is passive: it never keeps an output awake on its own, and it plays
      # nothing.
      extraConfig.pipewire."60-djalgorhythm-visuals" = {
        "context.modules" = [
          {
            name = "libpipewire-module-loopback";
            args = {
              "node.description" = "DJAlgoRhythm visuals";
              "capture.props" = {
                "node.name" = "djalgorhythm-visuals-capture";
                # A fixed layout on both ends: without one the source has no
                # format until something links to it, and pipewire-pulse (which
                # is what Chromium asks) does not list it at all.
                "audio.position" = [
                  "FL"
                  "FR"
                ];
                "stream.capture.sink" = true;
                "node.passive" = true;
              };
              "playback.props" = {
                "node.name" = "djalgorhythm-visuals";
                "node.description" = "DJAlgoRhythm visuals";
                "media.class" = "Audio/Source";
                "audio.position" = [
                  "FL"
                  "FR"
                ];
              };
            };
          }
        ];
      };

      wireplumber.extraConfig."50-prefer-hdmi" = {
        "monitor.alsa.rules" = [
          {
            matches = [ { "node.name" = "~alsa_output.*hdmi.*"; } ];
            actions.update-props = {
              "priority.session" = 2000;
              "priority.driver" = 2000;
            };
          }
        ];
      };

      # A connected Bluetooth speaker beats HDMI, and the music (and the
      # visuals' loopback, which follows the default output) moves to it; when
      # it goes, HDMI takes over again. A2DP out only: no headset profile a
      # speaker with a microphone could drop to (mono, telephone quality), and
      # nothing that would make the box a speaker for someone's phone.
      wireplumber.extraConfig."51-bluetooth-speakers" = {
        "monitor.bluez.properties" = {
          "bluez5.roles" = [ "a2dp_source" ];
          "bluez5.hfphsp-backend" = "none";
        };
        "monitor.bluez.rules" = [
          {
            matches = [ { "node.name" = "~bluez_output.*"; } ];
            actions.update-props = {
              "priority.session" = 3000;
              "priority.driver" = 3000;
            };
          }
        ];
      };
    };

    time.timeZone = lib.mkDefault "Europe/Zurich";
  };
}
