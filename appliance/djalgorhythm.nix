# DJAlgoRhythm itself, plus the one place the ESP's env file is checked.
#
# djalgorhythm-config reads the env file once per boot and turns it into what
# the other units need: the WiFi credentials for hostapd, and the list of keys
# that are still missing, which the kiosk shows on screen. A box with an
# incomplete file therefore says what to fix instead of crash-looping.
{
  config,
  lib,
  pkgs,
  ...
}:
let
  cfg = config.djalgorhythm.appliance;
  configDir = "/run/djalgorhythm-config";
  stateDir = "/var/lib/djalgorhythm";

  # The keys without which the box cannot do its job. The LLM API key is
  # checked by DJAlgoRhythm itself, which knows which provider needs which key.
  requiredKeys = [
    "DJALGORHYTHM_WIFI_SSID"
    "DJALGORHYTHM_WIFI_PSK"
    "DJALGORHYTHM_SPOTIFY_CLIENT_ID"
    "DJALGORHYTHM_SPOTIFY_CLIENT_SECRET"
    "DJALGORHYTHM_SPOTIFY_PLAYLIST_ID"
    "DJALGORHYTHM_LLM_PROVIDER"
  ];

  checkConfig = pkgs.writeShellApplication {
    name = "djalgorhythm-config-check";
    runtimeInputs = [
      pkgs.coreutils
      pkgs.gnused
      pkgs.xxd
    ];
    text = ''
      missing=()

      if [[ ! -e ${lib.escapeShellArg cfg.envFile} ]]; then
        missing+=("${cfg.envFile} does not exist (rebuild with build-appliance --env, or create it over SSH)")
      fi

      for key in ${lib.escapeShellArgs requiredKeys}; do
        if [[ -z "''${!key:-}" ]]; then
          missing+=("$key")
        fi
      done

      ssid="''${DJALGORHYTHM_WIFI_SSID:-}"
      psk="''${DJALGORHYTHM_WIFI_PSK:-}"

      # WPA2's own limits; hostapd would refuse to start with a less useful
      # message in the journal nobody reads at a party.
      if [[ -n "$psk" ]] && { [[ ''${#psk} -lt 8 ]] || [[ ''${#psk} -gt 63 ]]; }; then
        missing+=("DJALGORHYTHM_WIFI_PSK must be 8 to 63 characters")
      fi
      if [[ -n "$ssid" ]] && [[ $(printf '%s' "$ssid" | wc -c) -gt 32 ]]; then
        missing+=("DJALGORHYTHM_WIFI_SSID must be at most 32 bytes")
      fi

      umask 022
      printf '%s\n' "''${missing[@]}" | sed '/^$/d' > ${configDir}/missing

      # sshd reads this as root and wants it not writable by anyone else.
      : > ${configDir}/authorized_keys
      IFS=';' read -ra keys <<< "''${DJALGORHYTHM_SSH_AUTHORIZED_KEYS:-}"
      for key in "''${keys[@]}"; do
        key=$(printf '%s' "$key" | sed -E 's/^[[:space:]]+|[[:space:]]+$//g')
        if [[ -n "$key" ]]; then
          printf '%s\n' "$key" >> ${configDir}/authorized_keys
        fi
      done

      umask 077
      # tailscaled-autoconnect joins with it, and is skipped while it is empty.
      printf '%s' "''${DJALGORHYTHM_TAILSCALE_AUTHKEY:-}" | sed -E 's/^[[:space:]]+|[[:space:]]+$//g' > ${configDir}/tailscale-authkey

      # hex, so an SSID with quotes, spaces or emoji needs no escaping in
      # hostapd.conf; the PSK runs to the end of its line there.
      printf '%s' "$ssid" | xxd -p | tr -d '\n' > ${configDir}/wifi-ssid.hex
      printf '%s' "$psk" > ${configDir}/wifi-psk

      if [[ -s ${configDir}/missing ]]; then
        echo "Appliance configuration is incomplete:" >&2
        cat ${configDir}/missing >&2
      fi
    '';
  };

  # Generated once and kept, so a reboot does not sign every guest out.
  sessionSecret = pkgs.writeShellScript "djalgorhythm-session-secret" ''
    set -euo pipefail
    if [ ! -s ${stateDir}/session.env ]; then
      umask 077
      secret=$(${pkgs.coreutils}/bin/head -c 32 /dev/urandom | ${pkgs.coreutils}/bin/base64 -w0)
      echo "DJALGORHYTHM_WEBCHAT_SESSION_SECRET=$secret" > ${stateDir}/session.env
    fi
  '';
in
{
  systemd.services.djalgorhythm-config = {
    description = "Check the DJAlgoRhythm appliance configuration";
    wantedBy = [ "multi-user.target" ];
    after = [ "boot.mount" ];
    wants = [ "boot.mount" ];
    serviceConfig = {
      Type = "oneshot";
      RemainAfterExit = true;
      EnvironmentFile = "-${cfg.envFile}";
      ExecStart = lib.getExe checkConfig;
      RuntimeDirectory = baseNameOf configDir;
      RuntimeDirectoryMode = "0755";
    };
  };

  users.users.djalgorhythm = {
    isSystemUser = true;
    group = "djalgorhythm";
    home = stateDir;
  };
  users.groups.djalgorhythm = { };

  systemd.services.djalgorhythm = {
    description = "DJAlgoRhythm";
    wantedBy = [ "multi-user.target" ];
    requires = [ "djalgorhythm-config.service" ];
    after = [
      "djalgorhythm-config.service"
      "network-online.target"
    ];
    wants = [ "network-online.target" ];

    # The appliance's own wiring, which the env file must not change: most of
    # it as flags (flags win over environment), the two settings without a
    # flag exported here, after systemd has loaded the env file.
    script = ''
      # Spotify only accepts plain http on loopback, which is why the login
      # happens in the kiosk browser on this box.
      export DJALGORHYTHM_SPOTIFY_REDIRECT_URL=http://127.0.0.1:8080/callback
      export DJALGORHYTHM_SPOTIFY_TOKEN_PATH=${stateDir}/spotify_token.json

      exec ${lib.getExe cfg.package} \
        --server-host 127.0.0.1 \
        --server-port 8080 \
        --public-url http://${cfg.address} \
        --webchat-open-join \
        --webchat-invite-file /run/djalgorhythm/invites.json \
        --webchat-devices-socket ${cfg.devicesSocket} \
        --playback-state-file ${cfg.playbackStateFile} \
        --queue-db ${stateDir}/state.db \
        --log-format json
    '';

    serviceConfig = {
      User = "djalgorhythm";
      Group = "djalgorhythm";
      # Skip, not fail, while the configuration is incomplete; the kiosk
      # shows what is missing.
      ExecCondition = "${pkgs.bash}/bin/sh -c '! test -s ${configDir}/missing'";
      ExecStartPre = "+${sessionSecret}";
      # Later files win: the env file may set its own session secret.
      EnvironmentFile = [
        "-${stateDir}/session.env"
        "-${cfg.envFile}"
      ];
      WorkingDirectory = stateDir;
      StateDirectory = "djalgorhythm";
      StateDirectoryMode = "0700";
      # The kiosk user is in this group to read the admin link.
      RuntimeDirectory = "djalgorhythm";
      RuntimeDirectoryMode = "0750";
      Restart = "always";
      RestartSec = 5;

      NoNewPrivileges = true;
      PrivateTmp = true;
      ProtectSystem = "strict";
      ProtectHome = true;
      ProtectKernelTunables = true;
      ProtectKernelModules = true;
      ProtectControlGroups = true;
      RestrictAddressFamilies = [
        "AF_INET"
        "AF_INET6"
        "AF_UNIX"
      ];
      LockPersonality = true;
      MemoryDenyWriteExecute = true;
    };
  };
}
