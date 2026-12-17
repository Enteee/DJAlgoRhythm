# Entry point for the appliance, deliberately not a flake: devenv.lock is the
# only pin in this repository, and devenv hands its nixpkgs in here (see the
# build-appliance script in devenv.nix).
#
#   nix-build appliance -A images.live       --arg nixpkgs <path>   the live stick
#   nix-build appliance -A images.installer  --arg nixpkgs <path>   the installer stick
#   nix-build appliance -A images.wiper      --arg nixpkgs <path>   erases every disk but itself
#   nix-build appliance -A systems.disk      --arg nixpkgs <path>   what the installer installs
#   nix-build appliance -A ukis.disk         --arg nixpkgs <path>   its boot image (in-place updates)
#   nix-build appliance -A seal              --arg nixpkgs <path>   seals an image (seal.nix)
#   nix-build appliance -A tests             --arg nixpkgs <path>   the VM tests
#
# The images are unencrypted; build-appliance seals a copy with the password
# and the env file before writing it anywhere. The wiper is not the appliance
# at all and is never sealed: it holds nothing secret.
{
  nixpkgs,
  version ? "dev",
}:
let
  system = "x86_64-linux";
  pkgs = import nixpkgs { inherit system; };
  djalgorhythm = pkgs.callPackage ../nix/package.nix { inherit version; };

  # Everything the media and the tests share.
  baseModules = [
    ./configuration.nix
    { djalgorhythm.appliance.package = djalgorhythm; }
  ];

  # One configuration, booted from three kinds of media (media.nix).
  # `extra` adds modules, which is how the tests slim a medium down.
  evalMedium =
    medium: extra:
    import "${nixpkgs}/nixos/lib/eval-config.nix" {
      inherit system;
      modules =
        baseModules
        ++ [
          ./media.nix
          { djalgorhythm.appliance.medium = medium; }
        ]
        ++ extra;
    };

  # The installer carries a disk system built with the same extra modules.
  installerFor =
    extra:
    let
      disk = evalMedium "disk" extra;
    in
    evalMedium "installer" (
      extra
      ++ [
        ./installer.nix
        {
          djalgorhythm.appliance.installTarget = {
            system = disk.config.system.build.toplevel;
            uki = "${disk.config.system.build.uki}/${disk.config.system.boot.loader.ukiFile}";
            inherit (disk.config.djalgorhythm.appliance) labels;
          };
        }
      ]
    );

  live = evalMedium "live" [ ];
  disk = evalMedium "disk" [ ];
  installer = installerFor [ ];

  # Not a medium of the appliance: its own minimal system (wiper.nix).
  evalWiper =
    extra:
    import "${nixpkgs}/nixos/lib/eval-config.nix" {
      inherit system;
      modules = [ ./wiper.nix ] ++ extra;
    };
  wiper = evalWiper [ ];

  seal = pkgs.callPackage ./seal.nix { };
in
{
  inherit djalgorhythm seal;

  images = {
    live = live.config.system.build.image;
    installer = installer.config.system.build.image;
    wiper = wiper.config.system.build.image;
  };

  systems = {
    live = live.config.system.build.toplevel;
    disk = disk.config.system.build.toplevel;
    installer = installer.config.system.build.toplevel;
    wiper = wiper.config.system.build.toplevel;
  };

  # The installed system's boot image, for updating a NUC in place: it goes on
  # the ESP as EFI/Linux/<ukiFile>, next to systems.disk in the store.
  ukis.disk = disk.config.system.build.uki;

  tests = import ./tests {
    inherit
      pkgs
      baseModules
      evalMedium
      installerFor
      evalWiper
      seal
      ;
  };
}
