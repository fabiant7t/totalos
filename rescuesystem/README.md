# TotalOS rescue system

A minimal, RAM-backed NixOS live ISO for preparing bare-metal servers with
[TotalOS](https://github.com/fabiant7t/totalos). The NixOS release is the nixpkgs channel in
`flake.nix`; `flake.lock` pins the exact revision. It provides root SSH access
and the tools TotalOS needs to inspect hardware and write a Talos Linux image.
Booting the ISO does not itself run TotalOS or install Talos.

## Build

Requirements: an `x86_64-linux` build environment, Nix with `nix-command` and
`flakes` enabled, GNU Make, and network access to fetch dependencies.

From this directory:

```sh
make
```

Make uses `totalos` as the initial password for root access through the console
and SSH. To use a different password, run:

```sh
make ROOT_PASSWORD='change-me'
```

If you run `make ROOT_PASSWORD=''`, the build fails. It does not use `totalos`
instead.

**Do not reuse a sensitive password.** Nix stores the password as plaintext in
the world-readable Nix store.

Make puts the image in `dist/rescuesystem.iso`. Make copies the build files to a
temporary directory and writes the password to `root-password` in that directory.
Nix uses this directory to build the ISO without Git flake filtering. Use `make`
instead of `nix build .`.

Other targets:

```sh
make checksum  # Build the ISO and print its SHA-256 checksum
make up        # Update the pinned nixpkgs input in flake.lock
make clean     # Remove dist/rescuesystem.iso (not the Nix store build outputs)
```

## Boot and connect

**WARNING: The ISO permits SSH access to the root account with a password.**
The default password `totalos` is public. Before you boot the ISO, isolate the
server or restrict SSH access to authorized clients. Do not leave the server
unattended while it runs the rescue system.

Boot `dist/rescuesystem.iso` using a server's virtual media feature, or write it to
a USB drive. The image is copied into RAM at boot, so the USB stick or virtual
media can be removed once the system is up. The image supports legacy BIOS and
UEFI boot on x86-64 machines.

Wired interfaces matching `en*` or `eth*` request an IPv4 address through DHCP.
A DHCP server is therefore needed for the default network setup. At the local
console, log in and find the assigned address with `ip -4 addr`.

Default credentials:

- User: `root`
- Password: `totalos` unless overridden at build time
- SSH port: `22`

```sh
ssh root@<server-ip>
```

The console banner does not show the password. After login, use `passwd` to
change the password for the current session.

The rescue system generates two SSH host keys in `/run/ssh` at each boot:
Ed25519 and the ML-DSA-44 Ed25519 hybrid (`ssh-mldsa44-ed25519`). If a key
changes, check the new key before you update `known_hosts`. Clients need
OpenSSH 10.6 or newer to use the hybrid key. Older clients and the TotalOS Go
SSH client use Ed25519.

## Use with TotalOS

Run the TotalOS CLI from your workstation, not inside the rescue environment.
For example, after building the CLI in the repository root:

```sh
./totalos --ip <server-ip> --user root --password 'totalos'
```

`'totalos'` is Make's default password. If you set a different password at build
time or changed it after boot, pass the current password instead. See the
[main README on GitHub](https://github.com/fabiant7t/totalos/blob/main/README.md)
for image selection, configuration, networking, reporting, and reboot options.

**TotalOS is destructive:** it wipes disk signatures and writes the Talos image
to the selected disk. Verify the target server before running it.

## Live environment

- Hostname: `rescuesystem`; locale: `en_US.UTF-8`.
- Console-only system, with no X server or UDisks service.
- Hardware support and redistributable firmware enabled.
- Tools include Bash, coreutils, grep, sed, awk, jq, util-linux, dmidecode,
  iproute2, mdadm, wget, xz, zstd, systemd, and CA certificates.
- The writable root filesystem, including `/root` and `/mnt`, lives in RAM.
  Changes and downloaded files are lost on reboot. Internal disks are not used
  automatically as scratch space.
- The root tmpfs has a default size ceiling of **75% of RAM**. This is a limit,
  not a reservation. Allow enough memory for image downloads and the running
  system; the ceiling does not guarantee that this much memory is available.
  The whole ISO image (the compressed squashfs) is also copied into RAM, on top
  of the tmpfs ceiling, so the server needs memory beyond that.

## Configuration

| File | Purpose |
| --- | --- |
| `flake.nix` | Defines the x86-64 NixOS configuration and ISO package. |
| `flake.lock` | Pins the nixpkgs revision used for builds. |
| `iso.nix` | Configures boot, compression, the RAM-backed root, and copying to RAM. |
| `live-system.nix` | Configures packages, networking, console, SSH, and root password. |
| `banner.txt` | ASCII art and footer for the console banner. |
| `Makefile` | Builds, copies, checksums, updates, and removes the ISO. |

To change the network settings, edit `live-system.nix` before you build the ISO.
To change the root tmpfs size limit, set `rescueSystem.rootTmpfsSize` in `iso.nix`.

### Use the rescue flake as an input

Prepare a directory with the same layout that Make uses:

```text
rescue-source/
├── flake.nix
├── flake.lock
├── root-password          (optional with a module override)
└── rescuesystem/
    ├── banner.txt
    ├── iso.nix
    └── live-system.nix
```

The `root-password` file contains only the password. Do not add a trailing
newline. The rescue configuration uses this file as the module default for
`rescueSystem.rootPassword`. Without the file, Nix requires a module override.
The option does not accept an empty password.

Use the prepared directory as the `rescue` flake input. In the consuming flake,
add this package to `outputs` to override the password:

```nix
packages.x86_64-linux.custom-rescue =
  (rescue.nixosConfigurations.rescuesystem.extendModules {
    modules = [ { rescueSystem.rootPassword = "change-me"; } ];
  }).config.system.build.isoImage;
```

Run `nix build .#custom-rescue` from the directory of the consuming flake.
The original `rescue` package does not use the override. Nix also stores the
override password as plaintext in the world-readable Nix store.
