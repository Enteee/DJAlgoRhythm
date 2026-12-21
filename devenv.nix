{
  pkgs,
  lib,
  config,
  inputs,
  ...
}:

let
  # fix locale (Linux only - glibc is not available on macOS)
  use-locale = "C.UTF-8";
  custom-locales =
    if pkgs.stdenv.isLinux then
      pkgs.glibcLocalesUtf8.override {
        allLocales = false;
        locales = [ "${use-locale}/UTF-8" ];
      }
    else
      null;

  # Minimal packages for CI/CD (essential tools only)
  # Go compiler comes from languages.go.enable, not from this list
  minimalPackages = with pkgs; [
    # git
    git
    git-lfs

    # Make
    gnumake

    # jq
    jq

    # Go development tools
    go-tools
    gotools
    golangci-lint
    gosec
    govulncheck
    air

    # Release management
    goreleaser

    # Web chat UI build (see internal/chat/webchat/ui)
    nodejs
    pnpm
  ];

in
{
  env = {
    # set do not track
    # see:
    # - https://consoledonottrack.com/
    DO_NOT_TRACK = 1;
  }
  // (
    if pkgs.stdenv.isLinux then
      {
        # fix locale (Linux only)
        LOCALE_ARCHIVE = "${custom-locales}/lib/locale/locale-archive";
        LC_ALL = use-locale;
        LC_CTYPE = use-locale;
        LC_ADDRESS = use-locale;
        LC_IDENTIFICATION = use-locale;
        LC_MEASUREMENT = use-locale;
        LC_MESSAGES = use-locale;
        LC_MONETARY = use-locale;
        LC_NAME = use-locale;
        LC_NUMERIC = use-locale;
        LC_PAPER = use-locale;
        LC_TELEPHONE = use-locale;
        LC_TIME = use-locale;
        LC_COLLATE = use-locale;
      }
    else
      { }
  );

  # https://devenv.sh/overlays/
  # hadolint does not build in nixpkgs 26.11 (nor in nixpkgs-unstable): GHC 9.12
  # ships Cabal-syntax 3.14 and time 1.14, which satisfy none of the version
  # bounds declared by spdx and language-docker, so the Dockerfile-lint hook
  # fails to realize. Jailbreak those two and skip hadolint's own test suite
  # (3 JUnit-formatter failures, unrelated to linting).
  # Drop this once nixpkgs ships a buildable hadolint again.
  overlays = [
    (_: prev: {
      haskellPackages = prev.haskellPackages.override {
        overrides = _: hprev: {
          spdx = prev.haskell.lib.compose.doJailbreak hprev.spdx;
          language-docker = prev.haskell.lib.compose.doJailbreak hprev.language-docker;
          hadolint = prev.haskell.lib.compose.dontCheck (prev.haskell.lib.compose.doJailbreak hprev.hadolint);
        };
      };
    })
  ];

  # https://devenv.sh/profiles/
  # Define profiles for different environments
  profiles = {
    # Minimal profile - only essential tools for CI/CD
    # Languages (like Go) are configured separately and work in all profiles
    minimal.module = {
      packages = minimalPackages;
    };
  };

  # https://devenv.sh/packages/
  # Default packages (full development environment)
  # Use --profile minimal for CI/CD to get only essential tools
  packages =
    minimalPackages
    ++ (with pkgs; [
      # Github
      gh

      # AI
      claude-code

      # Code intelligence for the web chat UI (Claude Code's typescript-lsp plugin)
      typescript-language-server

      # Appliance image: build-appliance and appliance-vm
      util-linux
      qemu

      # The dev room (devenv up) waits on the UI dev server with curl
      curl

      # IDE
      (vscode-with-extensions.override {
        vscodeExtensions =
          with vscode-extensions;
          [
            bbenoist.nix
            mkhl.direnv

            davidanson.vscode-markdownlint
            vscode-extensions.golang.go
          ]
          ++ vscode-utils.extensionsFromVscodeMarketplace [
            {
              name = "hadolint";
              publisher = "exiasr";
              version = "1.1.2";
              sha256 = "sha256-6GO1f8SP4CE8yYl87/tm60FdGHqHsJA4c2B6UKVdpgM=";
            }
          ];
      })
    ])
    # The dev room's big screen, and make screenshots. The playback bridge's
    # busctl is the host's: it has to talk to the host's own session bus.
    ++ lib.optionals pkgs.stdenv.isLinux [ pkgs.chromium ];

  # https://devenv.sh/processes/
  # The party box on this machine: `devenv up` (real backend, .env) or
  # `DJALGO_DEV=fake devenv up` (the staged party, no credentials). See
  # scripts/dev-room.sh.
  processes = lib.genAttrs [ "backend" "ui" "screen" "playback" ] (name: {
    exec = "exec ${config.devenv.root}/scripts/dev-room.sh ${name}";
  });

  # https://devenv.sh/languages/
  languages.nix.enable = true;
  languages.go.enable = true;

  treefmt.config.programs = {
    dos2unix.enable = true;
  };

  # https://devenv.sh/git-hooks/
  git-hooks.hooks = {
    trim-trailing-whitespace.enable = true;

    nixfmt.enable = true;

    shellcheck = {
      enable = true;
      args = [
        "-x"
        "-o"
        "all"
      ];
    };

    hadolint.enable = true;

    markdownlint = {
      enable = true;
      settings.configuration = {
        MD013 = {
          line_length = 120;
          tables = false;
        };
        MD033 = false; # Allow inline HTML
      };
    };

    yamllint = {
      enable = true;
      settings = {
        strict = true;
        configData = "{ extends: default, rules: { document-start: disable, line-length: {max: 165}, comments-indentation: disable } }";
      };
    };

    check-json.enable = true;

    check-toml.enable = true;

    trufflehog.enable = true;
    ripsecrets.enable = true;

    typos = {
      enable = true;
      exclude_types = [
        "svg"
      ];
      excludes = [
        # Translation catalogs are not English and trip the spell-checker.
        "internal/chat/webchat/ui/src/lib/locales/"
        "internal/i18n/messages_de.go"
        "internal/i18n/messages_de_ch.go"
        "internal/i18n/messages_wae.go"
        "internal/i18n/messages_fr.go"
        "internal/i18n/messages_it.go"
        ".golangci.yml"
        "go.mod"
        "internal/http/web/static/fontawesome/css/"
      ];
    };
  };

  dotenv = {
    enable = false;
    disableHint = true;
  };

  enterShell = ''
    init(){
      (
        set -euo pipefail
        cd '${config.devenv.root}'

        # - pull lfs artifacts
        # Note: we can not install lfs hooks because,
        # hooks are managed by devenv
        git lfs install --skip-repo
        git lfs pull

        # is interactive shell?
        if tty -s; then
          # run security audit
          echo ""
          echo "🔒 Running security audit..."
          make audit-sarif || true
          echo ""

          # print help
          devenv-help
        fi
      )
    }
    if ! init; then
      echo "[!] Failed initializing shell!"
      exit 1
    fi
  '';

  # The pinned nixpkgs from devenv.lock, handed to every script that builds
  # with Nix so there is exactly one nixpkgs in play (see devenv.yaml).
  scripts.update-nix-hashes = {
    description = "Refresh the pnpm and Go hashes in nix/package.nix after a dependency bump";
    exec = ''
      cd '${config.devenv.root}'
      exec ./scripts/update-nix-hashes.sh --nixpkgs '${inputs.nixpkgs}' "$@"
    '';
  };

  scripts.build-appliance = {
    description = "Build an appliance stick and flash it: build-appliance --env .env --device /dev/sdX [--installer], or --device /dev/sdX --wiper";
    exec = ''
      cd '${config.devenv.root}'
      exec ./scripts/build-appliance.sh --nixpkgs '${inputs.nixpkgs}' "$@"
    '';
  };

  scripts.appliance-vm = {
    description = "Boot the appliance in QEMU with UEFI: appliance-vm --env .env [--installer]";
    exec = ''
      cd '${config.devenv.root}'
      exec ./scripts/appliance-vm.sh --nixpkgs '${inputs.nixpkgs}' --ovmf '${pkgs.OVMF.fd}' "$@"
    '';
  };

  scripts.appliance-test = {
    description = "Run the appliance VM tests (wifi-portal, setup, desktop, wiper, ...); pass a name to run one";
    exec = ''
      cd '${config.devenv.root}'
      exec nix-build appliance --no-out-link --arg nixpkgs '${inputs.nixpkgs}' -A "tests''${1:+.$1}"
    '';
  };

  scripts.devenv-help = {
    description = "Print this help";
    exec = ''
      set -euo pipefail
      cd '${config.devenv.root}'

      echo
      echo "Helper scripts provided by the devenv:"
      echo
      sed -e 's| |XXXXXX|g' -e 's|=| |' <<EOF | column -t | sed -e 's|^|- |' -e 's|XXXXXX| |g'
      ${lib.generators.toKeyValue { } (lib.mapAttrs (name: value: value.description) config.scripts)}
      EOF
      echo
    '';
  };

  # See full reference at https://devenv.sh/reference/options/
}
