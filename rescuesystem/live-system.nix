{
  config,
  lib,
  pkgs,
  modulesPath,
  ...
}:
let
  rootPasswordLine =
    if config.rescueSystem.rootPassword == null then
      "The password for user `root` is `totalos`. SSH login is permitted.\n"
    else
      "The password for user `root` was set at build time (rescueSystem.rootPassword). SSH login is permitted.\n";
  banner =
    builtins.readFile ./banner.txt
    + rootPasswordLine
    + "Quickly use `totalos` to install Talos on this machine and NEVER\n"
    + "leave the server running this system unattended.\n";
in
{
  imports = [ (modulesPath + "/profiles/minimal.nix") ];

  options.rescueSystem.rootPassword = lib.mkOption {
    type = lib.types.nullOr lib.types.str;
    default = null;
    description = ''
      Initial root password for console and SSH. null means the built-in
      default "totalos". The value ends up world-readable in the Nix store.
    '';
  };

  config = {
    system.stateVersion = "26.05";
    networking.hostName = "rescuesystem";
    i18n.defaultLocale = "en_US.UTF-8";
    console.font = "${pkgs.terminus_font}/share/consolefonts/ter-v16n.psf.gz";
    services.getty.greetingLine = banner;
    environment.etc.issue.text = banner;

    environment.systemPackages = with pkgs; [
      bash
      coreutils
      gnugrep
      gnused
      gawk
      jq
      util-linux
      dmidecode
      iproute2
      mdadm
      wget
      xz
      zstd
      systemd
      cacert
    ];
    security.pki.installCACerts = true;
    hardware.enableRedistributableFirmware = true;

    networking.useDHCP = false;
    networking.useNetworkd = true;
    systemd.network.networks."20-wired" = {
      matchConfig.Name = "en* eth*";
      networkConfig.DHCP = "ipv4";
    };
    services.resolved.enable = true;
    networking.firewall.allowedTCPPorts = [ 22 ];

    users.users.root = {
      shell = pkgs.bashInteractive;
      initialPassword =
        if config.rescueSystem.rootPassword == null then
          "totalos"
        else
          config.rescueSystem.rootPassword;
    };
    services.openssh = {
      enable = true;
      settings = {
        PermitRootLogin = "yes";
        PasswordAuthentication = true;
        KbdInteractiveAuthentication = false;
        PermitEmptyPasswords = false;
        MaxStartups = "100:30:200";
      };
      hostKeys = [
        {
          path = "/run/ssh/ssh_host_ed25519_key";
          type = "ed25519";
        }
        {
          path = "/run/ssh/ssh_host_mldsa44-ed25519_key";
          type = "mldsa44-ed25519";
        }
      ];
    };
    systemd.services.sshd.unitConfig.StartLimitIntervalSec = 0;
    systemd.services."sshd@".unitConfig.StartLimitIntervalSec = 0;
    systemd.tmpfiles.rules = [ "d /mnt 0755 root root -" ];

    documentation.enable = false;
    services.xserver.enable = false;
    services.udisks2.enable = false;
  };
}
