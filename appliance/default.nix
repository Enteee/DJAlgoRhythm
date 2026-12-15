# Entry point for the appliance, deliberately not a flake: devenv.lock is the
# only pin in this repository, and devenv hands its nixpkgs in here (see the
# build-appliance script in devenv.nix).
#
#   nix-build appliance -A image  --arg nixpkgs <path>   the USB stick image
#   nix-build appliance -A system --arg nixpkgs <path>   the system closure
#   nix-build appliance -A tests  --arg nixpkgs <path>   the VM tests
{
  nixpkgs,
  version ? "dev",
}:
let
  system = "x86_64-linux";
  pkgs = import nixpkgs { inherit system; };
  djalgorhythm = pkgs.callPackage ../nix/package.nix { inherit version; };

  # The image and the tests evaluate the same configuration; only the image
  # adds the disk layout.
  baseModules = [
    ./configuration.nix
    { djalgorhythm.appliance.package = djalgorhythm; }
  ];

  appliance = import "${nixpkgs}/nixos/lib/eval-config.nix" {
    inherit system;
    modules = baseModules ++ [ ./image.nix ];
  };
in
{
  inherit djalgorhythm;
  system = appliance.config.system.build.toplevel;
  image = appliance.config.system.build.image;
  tests = import ./tests {
    inherit pkgs baseModules;
  };
}
