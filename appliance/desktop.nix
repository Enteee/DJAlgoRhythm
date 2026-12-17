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
# Super+D displays, Super+T terminal, F11 toggles fullscreen. The panel at the bottom has the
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

  chromiumFlags = lib.escapeShellArgs [
    "--user-data-dir=/home/${user}/.local/share/djalgorhythm-kiosk"
    "--ozone-platform=wayland"
    "--no-first-run"
    "--no-default-browser-check"
    "--noerrdialogs"
    "--disable-session-crashed-bubble"
    "--hide-crash-restore-bubble"
    "--password-store=basic"
    "--autoplay-policy=no-user-gesture-required"
    "--check-for-update-interval=31536000"
  ];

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
  # falls back to the Web API.
  playback = pkgs.writeShellApplication {
    name = "djalgorhythm-playback";
    runtimeInputs = [
      pkgs.systemd
      pkgs.jq
      pkgs.coreutils
    ];
    text = ''
      out=${cfg.playbackStateFile}
      tmp="$out.tmp"

      while true; do
        if properties=$(busctl --user --json=short get-property org.mpris.MediaPlayer2.spotify \
          /org/mpris/MediaPlayer2 org.mpris.MediaPlayer2.Player Position PlaybackStatus Metadata 2>/dev/null); then
          # mpris:trackid is /com/spotify/track/<id> or spotify:track:<id>.
          if jq -cs --argjson at "$(date +%s%3N)" '{
              positionMs: ((.[0].data / 1000) | floor),
              playing: (.[1].data == "Playing"),
              trackId: (.[2].data["mpris:trackid"].data // "" | split("/") | last | split(":") | last),
              sampledAtMs: $at
            }' <<<"$properties" >"$tmp"; then
            mv -f "$tmp" "$out"
          fi
        fi
        sleep 0.25
      done
    '';
  };

  autostart = pkgs.writeShellScript "labwc-autostart" ''
    ${lib.getExe pkgs.waybar} >/dev/null 2>&1 &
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
      "network"
      "pulseaudio"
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
    };

    time.timeZone = lib.mkDefault "Europe/Zurich";
  };
}
