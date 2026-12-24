# The DJAlgoRhythm appliance: everything except the disk image, so the VM
# tests can boot the same system the stick does.
{ lib, ... }:
{
  imports = [
    ./options.nix
    ./hardware.nix
    ./network.nix
    ./wifi.nix
    ./portal.nix
    ./djalgorhythm.nix
    ./ssh.nix
    ./netd.nix
    ./tailscale.nix
    ./desktop.nix
  ];

  # There is no password to log in with: the kiosk user is logged in by
  # greetd and has none, root is locked, so the other consoles show a prompt
  # nobody can pass. The desktop's terminal (Super+T) runs as the kiosk user
  # for looking at things; root is reachable only over SSH with a key from
  # the env file (ssh.nix).
  users.mutableUsers = false;
  users.users.root.hashedPassword = "!";
  users.allowNoPasswordLogin = true;

  # A small stick should not fill up with logs over a long weekend.
  services.journald.settings.Journal.SystemMaxUse = "200M";

  documentation.enable = false;

  # Plymouth would hide the one useful thing on a failed boot.
  boot.plymouth.enable = false;

  # Also covers system.stateVersion for the NixOS modules that care; the image
  # is never upgraded in place, so this only ever changes with a reflash.
  system.stateVersion = lib.trivial.release;
}
