# DJAlgoRhythm as a Nix package: the Svelte web chat built with pnpm, embedded
# into the Go binary the same way `make build-frontend` + goreleaser do it.
#
# Both fixed-output hashes below change whenever go.sum or pnpm-lock.yaml do.
# Run `update-nix-hashes` (devenv) after a dependency bump to refresh them.
{
  lib,
  stdenv,
  buildGoModule,
  nodejs,
  pnpm,
  fetchPnpmDeps,
  pnpmConfigHook,
  version ? "dev",
}:

let
  fs = lib.fileset;
  root = ../.;
  uiRoot = ../internal/chat/webchat/ui;

  # The UI sources only, so editing Go code does not rebuild the bundle and
  # neither a local node_modules nor a previous build leaks into the store.
  uiSrc = fs.toSource {
    root = uiRoot;
    fileset = fs.unions [
      (uiRoot + "/package.json")
      (uiRoot + "/pnpm-lock.yaml")
      (uiRoot + "/pnpm-workspace.yaml")
      (uiRoot + "/index.html")
      (uiRoot + "/svelte.config.js")
      (uiRoot + "/vite.config.js")
      (uiRoot + "/public")
      (uiRoot + "/src")
    ];
  };

  frontend = stdenv.mkDerivation (finalAttrs: {
    pname = "djalgorhythm-webchat-ui";
    inherit version;
    src = uiSrc;

    pnpmDeps = fetchPnpmDeps {
      inherit (finalAttrs) pname version src;
      inherit pnpm;
      fetcherVersion = 5;
      hash = "sha256-C+rj9YWz6VUxToGWhDMjg3kjpqgLSvH9sXO2Q7DtVs0=";
    };

    nativeBuildInputs = [
      nodejs
      pnpm
      pnpmConfigHook
    ];

    # vite.config.js writes to ../public for the //go:embed next door; here the
    # bundle goes straight to $out instead.
    buildPhase = ''
      runHook preBuild
      pnpm exec vite build --outDir "$out" --emptyOutDir
      runHook postBuild
    '';

    dontInstall = true;
  });
in
buildGoModule {
  pname = "djalgorhythm";
  inherit version;

  # Everything the Go build reads, minus the UI's own build inputs and outputs.
  src = fs.toSource {
    inherit root;
    fileset = fs.difference (fs.unions [
      (root + "/go.mod")
      (root + "/go.sum")
      (root + "/cmd")
      (root + "/internal")
      (root + "/pkg")
    ]) (fs.maybeMissing (uiRoot + "/node_modules"));
  };

  vendorHash = "sha256-Ijs8TG6Vl1bABJnzykfPfVhJN5z+SbdsjbT/9wVNZlg=";

  # The network helper only matters on the appliance, but it is the same
  # module and costs a second small binary.
  subPackages = [
    "cmd/djalgorhythm"
    "cmd/djalgorhythm-netd"
  ];

  env.CGO_ENABLED = 0;

  ldflags = [
    "-s"
    "-w"
  ];

  # //go:embed all:public picks up whatever is in the directory, so replace a
  # stale local build with the one built above.
  preBuild = ''
    find internal/chat/webchat/public -mindepth 1 ! -name .gitkeep -delete
    cp -r ${frontend}/. internal/chat/webchat/public/
  '';

  # The tests run in `make check`; several of them bind sockets, which the
  # sandbox allows, but running them twice buys nothing.
  doCheck = false;

  passthru = { inherit frontend; };

  meta = {
    description = "AI-powered chat-to-Spotify DJ bot with a self-hosted web chat";
    mainProgram = "djalgorhythm";
    platforms = lib.platforms.linux;
  };
}
