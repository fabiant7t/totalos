package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/fabiant7t/totalos/pkg/disk"
	"github.com/fabiant7t/totalos/pkg/image"
	"github.com/fabiant7t/totalos/pkg/installation"
	"github.com/fabiant7t/totalos/pkg/kernel"
	"github.com/fabiant7t/totalos/pkg/remotecommand"
	"github.com/fabiant7t/totalos/pkg/remotecommand/command"
	"github.com/fabiant7t/totalos/pkg/server"
	"golang.org/x/crypto/ssh"
	"golang.org/x/sync/errgroup"
)

var version = "dev" // default version, redacted when building

type CallArgs struct {
	LogLevel                             slog.Level
	IP                                   string
	Port                                 uint16
	User                                 string
	Password                             string
	KeyPath                              string
	Image                                string
	Webhook                              string
	Config                               string
	SetStaticInitialNetworkConfiguration bool
	Reboot                               bool
	SystemDiskSerial                     string
	StorageDiskSerial                    string
	AllowUSBSystemDisk                   bool
	AllowUSBStorageDisk                  bool
}

func diskSerialFlag(name, usage string) *string {
	var serial string
	flag.Func(name, usage+" (USB requires --allow-usb-"+name+")\n"+
		"an empty serial, no eligible match, or multiple matches aborts installation before wiping\n"+
		"does not restrict which disks are wiped", func(value string) error {
		if value == "" {
			return fmt.Errorf("--%s serial must not be empty", name)
		}
		serial = value
		return nil
	})
	return &serial
}

func NewCallArgs() *CallArgs {
	var logLevel slog.Level
	flag.TextVar(&logLevel, "loglevel", slog.LevelInfo, "log level: debug, info, warn, error")
	ip := flag.String("ip", "", "IP of the server")
	port := flag.Uint("port", 22, "SSH port of the server")
	user := flag.String("user", "root", "name of the user")
	password := flag.String("password", "", "password of the user (optional)")
	keyPath := flag.String("key", "", "path to the private key (optional)")
	image := flag.String("image", "", "URL to raw.xz or raw.zst image (optional)")
	webhook := flag.String(
		"webhook",
		"",
		"Endpoint that should receive the report through HTTP POST (optional)",
	)
	config := flag.String("config", "", "URL at which the machine configuration data may be found (optional)")
	versionFlag := flag.Bool("version", false, "prints the version")
	setStaticInitialNetworkConfigurationFlag := flag.Bool("static", false, "set kernel parameter for static initial network configuration")
	rebootFlag := flag.Bool("reboot", false, "reboot the server")
	systemDiskSerial := diskSerialFlag("system-disk", "install on the disk with this exact, case-sensitive `serial`")
	storageDiskSerial := diskSerialFlag("storage-disk", "report the non-system disk with this exact, case-sensitive `serial` as storage")
	allowUSBSystemDiskFlag := flag.Bool("allow-usb-system-disk", false, "allow USB disks in system disk selection")
	allowUSBStorageDiskFlag := flag.Bool("allow-usb-storage-disk", false, "allow USB disks in storage disk selection")

	flag.Parse()

	if *versionFlag {
		fmt.Printf("totalos v%s\n", version)
		os.Exit(0)
	}
	if *ip == "" {
		fmt.Println("Error: --ip flag is required")
		flag.Usage()
		os.Exit(1)
	}
	if *password == "" && *keyPath == "" {
		fmt.Println("Error: --password or --key required")
		flag.Usage()
		os.Exit(1)
	}
	return &CallArgs{
		LogLevel:                             logLevel,
		IP:                                   *ip,
		Port:                                 uint16(*port),
		User:                                 *user,
		Password:                             *password,
		KeyPath:                              *keyPath,
		Image:                                *image,
		Webhook:                              *webhook,
		Config:                               *config,
		SetStaticInitialNetworkConfiguration: *setStaticInitialNetworkConfigurationFlag,
		Reboot:                               *rebootFlag,
		SystemDiskSerial:                     *systemDiskSerial,
		StorageDiskSerial:                    *storageDiskSerial,
		AllowUSBSystemDisk:                   *allowUSBSystemDiskFlag,
		AllowUSBStorageDisk:                  *allowUSBStorageDiskFlag,
	}
}

func installImage(srv remotecommand.Machine, cb ssh.HostKeyCallback, disks []server.Disk, args *CallArgs, inst *installation.Installation) error {
	// Resolve both disks before stopping RAID or changing any disk contents.
	systemDisk, err := disk.SelectSystemDisk(disks, &disk.Preference{
		AllowUSB:       args.AllowUSBSystemDisk,
		RequiredSerial: args.SystemDiskSerial,
	})
	if err != nil {
		return err
	}
	storageDisk, err := disk.SelectStorageDisk(disks, systemDisk, &disk.Preference{
		AllowUSB:       args.AllowUSBStorageDisk,
		RequiredSerial: args.StorageDiskSerial,
	})
	if err != nil {
		return err
	}
	inst.SystemDisk = systemDisk
	inst.StorageDisk = storageDisk

	if err := command.SoftwareRAIDNotExists(srv, cb); err != nil {
		return err
	}
	if err := command.WipeFileSystemSignatures(srv, cb); err != nil {
		return err
	}
	return command.InstallRawImage(srv, inst.Image, systemDisk.Device(), cb)
}

func main() {
	// Parse and validate arguments and populate CallArgs. Might exit early (--version).
	args := NewCallArgs()

	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: args.LogLevel,
	})))

	// Context with deadline
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	// HTTP client
	client := &http.Client{}
	// SSH host key callback, key is not being checked.
	cb := ssh.InsecureIgnoreHostKey()
	// Define target server
	srv := server.New(args.IP, args.User, &server.Args{Port: args.Port, Password: args.Password})
	if args.KeyPath != "" {
		if err := srv.SetKeyFromFile(args.KeyPath); err != nil {
			log.Fatal(err)
		}
	}

	// Machine
	var mach server.Machine
	var g errgroup.Group
	g.SetLimit(5)
	g.Go(func() error {
		arch, err := command.Arch(srv, cb)
		mach.Arch = arch
		return err
	})
	g.Go(func() error {
		ethdevname, err := command.EthernetDeviceName(srv, cb)
		mach.Ethernet.Device = ethdevname
		return err
	})
	g.Go(func() error {
		ethspeed, err := command.EthernetSpeed(srv, cb)
		mach.Ethernet.Speed = ethspeed
		return err
	})
	g.Go(func() error {
		ethidnetnames, err := command.EthernetIDNetNames(srv, cb)
		mach.Ethernet.IDNetNames.FromDatabase = ethidnetnames["ID_NET_NAME_FROM_DATABASE"]
		mach.Ethernet.IDNetNames.Onboard = ethidnetnames["ID_NET_NAME_ONBOARD"]
		mach.Ethernet.IDNetNames.Slot = ethidnetnames["ID_NET_NAME_SLOT"]
		mach.Ethernet.IDNetNames.Path = ethidnetnames["ID_NET_NAME_PATH"]
		mach.Ethernet.IDNetNames.MAC = ethidnetnames["ID_NET_NAME_MAC"]
		return err
	})
	g.Go(func() error {
		ipv4, err := command.IPv4(srv, cb)
		mach.IPv4Network.IP = ipv4.String()
		mach.Hostname = fmt.Sprintf("talos-%s", strings.ReplaceAll(ipv4.String(), ".", "-"))
		return err
	})
	g.Go(func() error {
		nm, err := command.IPv4Netmask(srv, cb)
		mach.IPv4Network.Netmask = nm.String()
		return err
	})
	g.Go(func() error {
		gw, err := command.IPv4Gateway(srv, cb)
		mach.IPv4Network.Gateway = gw.String()
		return err
	})
	g.Go(func() error {
		mac, err := command.MAC(srv, cb)
		mach.Ethernet.MAC = mac
		return err
	})
	g.Go(func() error {
		manu, err := command.SystemManufacturer(srv, cb)
		mach.System.Manufacturer = manu
		return err
	})
	g.Go(func() error {
		prodName, err := command.SystemProductName(srv, cb)
		mach.System.ProductName = prodName
		return err
	})
	g.Go(func() error {
		ver, err := command.SystemVersion(srv, cb)
		mach.System.ProductName = ver
		return err
	})
	g.Go(func() error {
		fam, err := command.SystemFamily(srv, cb)
		mach.System.Family = fam
		return err
	})
	g.Go(func() error {
		sn, err := command.SystemSerialNumber(srv, cb)
		mach.System.SerialNumber = sn
		return err
	})
	g.Go(func() error {
		sku, err := command.SystemSKUNumber(srv, cb)
		mach.System.SKUNumber = sku
		return err
	})
	g.Go(func() error {
		uuid, err := command.SystemUUID(srv, cb)
		mach.System.UUID = uuid
		return err
	})
	g.Go(func() error {
		cpuName, err := command.CPUName(srv, cb)
		mach.CPU.Name = cpuName
		return err
	})
	g.Go(func() error {
		cpuCores, err := command.CPUCores(srv, cb)
		mach.CPU.Cores = cpuCores
		return err
	})
	g.Go(func() error {
		cpuThreads, err := command.CPUThreads(srv, cb)
		mach.CPU.Threads = cpuThreads
		return err
	})
	g.Go(func() error {
		cpuCoreFreqMin, err := command.CPUCoreFreqMin(srv, cb)
		mach.CPU.CoreFreqMin = cpuCoreFreqMin
		return err
	})
	g.Go(func() error {
		cpuCoreFreqMax, err := command.CPUCoreFreqMax(srv, cb)
		mach.CPU.CoreFreqMax = cpuCoreFreqMax
		return err
	})
	g.Go(func() error {
		size, err := command.Memory(srv, cb)
		mach.Memory.Size = size
		return err
	})
	g.Go(func() error {
		modules, err := command.MemoryModules(srv, cb)
		mach.Memory.Modules = modules
		return err
	})
	g.Go(func() error {
		disks, err := command.Disks(srv, cb)
		mach.Disks = disks
		return err
	})
	if err := g.Wait(); err != nil {
		log.Fatal(err)
	}

	// Construct IPv4 CIDR notation for Talos link config.
	ip := net.ParseIP(mach.IPv4Network.IP).To4()
	netmask := net.ParseIP(mach.IPv4Network.Netmask).To4()
	if ip != nil && netmask != nil {
		mask := net.IPMask(netmask)
		ones, bits := mask.Size()
		if bits == 32 { // IPv4
			mach.IPv4Network.CIDR = fmt.Sprintf("%s/%d", ip.String(), ones)
		}
	}

	// Installation
	inst := installation.Installation{
		Image:     args.Image,
		Rebooting: args.Reboot,
		Config:    args.Config,
	}
	// If image is not given, query the latest one
	if inst.Image == "" {
		url, err := image.LatestImageURL(ctx, mach.Arch, client)
		if err != nil {
			log.Fatal(err)
		}
		inst.Image = url
	}
	if err := installImage(srv, cb, mach.Disks, args, &inst); err != nil {
		log.Fatal(err)
	}
	// If config is given, set it as talos.config option in grub.cfg
	if args.Config != "" {
		configThatGotSet, err := command.SetConfigURL(srv, args.Config, inst.SystemDisk.Device(), cb)
		if err != nil {
			log.Fatal(err)
		}
		inst.Config = configThatGotSet
	}
	// Domain name servers (IPv4)
	if resolvers, err := command.ResolvectlDNSv4(srv, cb); err == nil && len(resolvers) > 0 {
		mach.IPv4Network.ResolversV4 = resolvers
	} else if resolvers, err := command.ResolveconfDNSv4(srv, cb); err == nil {
		mach.IPv4Network.ResolversV4 = resolvers
	}
	// Domain name servers (IPv6)
	if resolvers, err := command.ResolvectlDNSv6(srv, cb); err == nil && len(resolvers) > 0 {
		mach.IPv4Network.ResolversV6 = resolvers
	} else if resolvers, err := command.ResolveconfDNSv6(srv, cb); err == nil {
		mach.IPv4Network.ResolversV6 = resolvers
	}
	// Static network config for maintenance mode (util machine config is applied)
	if args.SetStaticInitialNetworkConfiguration {
		ifaceName := mach.Ethernet.IDNetNames.InterfaceName()
		if ifaceName == "" {
			log.Fatal("cannot determine name for ethernet interface")
		}
		dns0 := "1.1.1.1" // Cloudflare as fallback
		if resolvers := mach.IPv4Network.ResolversV4; len(resolvers) > 0 {
			dns0 = resolvers[0]
		}
		dns1 := "8.8.8.8" // Google as fallback
		if resolvers := mach.IPv4Network.ResolversV4; len(resolvers) > 1 {
			dns1 = resolvers[1]
		}
		ipOpt := &kernel.IPOptionStaticV4{
			ClientIP:  mach.IPv4Network.IP,
			GatewayIP: mach.IPv4Network.Gateway,
			Netmask:   mach.IPv4Network.Netmask,
			Hostname:  strings.ReplaceAll(mach.IPv4Network.IP, ".", "-"),
			Device:    ifaceName,
			DNS0IP:    dns0,
			DNS1IP:    dns1,
			NTP0IP:    "162.159.200.1", // Cloudflare
		}
		ipOptThatGotSet, err := command.SetIPOptionStaticV4(srv, ipOpt, inst.SystemDisk.Device(), cb)
		if err != nil {
			log.Fatal(err)
		}
		inst.StaticInitialNetworkConfiguration = ipOptThatGotSet
	}
	// Create report and print it to stdout
	report := installation.Report{
		Installation: inst,
		Machine:      mach,
	}
	jsonData, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(string(jsonData))
	// Send report to webhook (if given)
	if args.Webhook != "" {
		req, err := http.NewRequestWithContext(
			ctx,
			http.MethodPost,
			args.Webhook,
			bytes.NewReader(jsonData),
		)
		if err != nil {
			log.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", fmt.Sprintf("totalos/%s", version))
		res, err := client.Do(req)
		if err != nil {
			log.Fatal(err)
		}
		defer res.Body.Close()
	}
	// Reboot (if requested)
	if args.Reboot {
		command.Reboot(srv, cb)
	}
}
