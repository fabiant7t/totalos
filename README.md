# totalos

`totalos` is a small CLI that installs Talos Linux on bare-metal servers that are booted into a rescue environment (Hetzner Rescue System or the custom `totalos rescue` ISO). It connects over SSH, inventories the machine, wipes disk signatures, writes a Talos metal image, optionally injects a config URL and a static IP kernel option, and emits a JSON report (optionally POSTed to a webhook).

**This tool is destructive.** It wipes filesystem signatures and writes a disk image with `dd`.

**What It Does**

- Connects via SSH to a rescue-booted server.
- Collects hardware and network details (CPU, memory, disks, NIC, DMI info, IPv4).
- Writes a Talos raw image to the selected system disk.
- Optionally injects `talos.config=<url>` into `grub.cfg`.
- Optionally injects `ip=<...>` static network config into `grub.cfg`.
- Selects a separate storage disk for reporting.
- Prints a JSON report and optionally POSTs it to a webhook.
- Optionally reboots the server.

**How It Chooses the Image**

- If `--image` is provided, it is used as-is.
- Otherwise, it queries the Talos GitHub releases API and picks the latest non-draft, non-prerelease `metal-*.raw.zst` matching the machine architecture.

**Disk Selection Rules**

- `totalos` selects the system disk first. It installs on the disk with the alphabetically lowest serial number unless you specify `--system-disk <serial>`.
- A separate storage disk is required for reporting. By default, `totalos` selects the largest remaining disk. Use `--storage-disk <serial>` to choose another. This does not change which disk is selected for installation.
- USB disks are excluded from both automatic and pinned selection unless you set `--allow-usb-system-disk` or `--allow-usb-storage-disk` for the corresponding role.
- Each supplied serial must be nonempty and match exactly one eligible disk, including case. If either disk cannot be selected, installation stops before stopping software RAID, wiping signatures, or writing the image. There is no fallback to automatic selection.

**Pinning either disk does not restrict which disks are wiped.** `totalos` still wipes filesystem signatures on all NVMe and SATA disks, including disks other than the installation target.

**Requirements**
Remote rescue system must provide:

- `ssh` access as root
- `lsblk`, `jq`, `dmidecode`, `ip`, `udevadm`, `fdisk`, `mdadm`, `wipefs`, `wget`, `xz` or `zstd`, `dd`, `mount`, `umount`

Local build environment:

- Go toolchain; the required version is the `go` directive in `go.mod`

**Build**

```sh
go build -o totalos ./cmd/totalos
```

**Usage**

```sh
./totalos \
  --ip 203.0.113.10 \
  --user root \
  --password 'secret' \
  --config https://example.com/talos-config.yaml \
  --webhook https://example.com/hook \
  --static \
  --reboot
```

**Flags**

- `--ip` (required) target server IP
- `--port` SSH port (default `22`)
- `--user` SSH user (default `root`)
- `--password` SSH password (required unless `--key` is set)
- `--key` path to SSH private key (required unless `--password` is set)
- `--image` URL to `raw.xz`, `raw.zst`, or `iso` image (optional)
- `--config` URL to Talos machine config (optional, injected as `talos.config=...`)
- `--webhook` URL to receive JSON report via HTTP POST (optional)
- `--static` set static initial network configuration (adds `ip=...` kernel option)
- `--system-disk <serial>` install on the disk with this exact, case-sensitive serial (optional)
- `--storage-disk <serial>` report the non-system disk with this exact, case-sensitive serial as storage (optional)
- `--allow-usb-system-disk` allow USB disks in system disk selection (default `false`)
- `--allow-usb-storage-disk` allow USB disks in storage disk selection (default `false`)
- `--reboot` reboot server after install
- `--version` print version and exit

**Static Network Option Details**
When `--static` is set, the tool builds an `ip=` kernel command-line entry using the current IPv4 address, netmask, gateway, and interface name. It also sets DNS and NTP:

- DNS: `86.54.11.100` (DNS4EU) and `9.9.9.9` (Quad9)
- NTP: `162.159.200.1` (Cloudflare)

**Report Output**
The tool prints a JSON report to stdout and optionally POSTs it to `--webhook`.

Example structure:

```json
{
  "installation": {
    "image": "https://.../metal-amd64.raw.zst",
    "rebooting": true,
    "config": "https://example.com/talos-config.yaml",
    "static_initial_network_configuration": "...",
    "storage_disk": { "name": "sdb", "size": 2000398934016, "serial": "..." },
    "system_disk": { "name": "sda", "size": 500107862016, "serial": "..." }
  },
  "machine": {
    "arch": "x86_64",
    "hostname": "talos-203-0-113-10",
    "ipv4_network": {
      "ip": "203.0.113.10",
      "netmask": "255.255.255.0",
      "gateway": "203.0.113.1",
      "cidr": "203.0.113.10/24"
    },
    "cpu": { "name": "...", "cores": 8, "threads": 16 },
    "memory": { "size_gb": 64 },
    "system": { "manufacturer": "...", "product_name": "...", "uuid": "..." },
    "ethernet": { "device": "enp0s31f6", "mac": "...", "speed_mbps": 1000 }
  }
}
```

**Rescue System ISO**
For the custom rescue environment, see `rescuesystem/README.md`.
