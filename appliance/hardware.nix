# Generic x86_64 UEFI hardware, aimed at Intel NUCs but not tied to a model:
# the same stick should boot whichever NUC is at hand. The NUC-specific bits
# are the ones loom's platforms/nuc12.nix settled on.
{ pkgs, ... }:
{
  nixpkgs.hostPlatform = "x86_64-linux";

  # Booting from USB: the stick has to be readable before the root mounts.
  boot.initrd.availableKernelModules = [
    "xhci_pci"
    "ehci_pci"
    "usb_storage"
    "uas"
    "sd_mod"
    "nvme"
    "ahci"
  ];

  # Intel WiFi (iwlwifi) and the GPU's GuC/HuC both need firmware blobs.
  hardware.enableRedistributableFirmware = true;
  hardware.cpu.intel.updateMicrocode = true;
  hardware.cpu.amd.updateMicrocode = true;

  hardware.graphics = {
    enable = true;
    # Hardware video decode for Chromium and the Spotify app's canvas.
    extraPackages = [ pkgs.intel-media-driver ];
  };

  # Never blank the console under the desktop; the beamer stays on.
  boot.kernelParams = [
    "consoleblank=0"
    "quiet"
  ];
}
