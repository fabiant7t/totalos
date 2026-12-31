package disk

import (
	"errors"
	"fmt"

	"github.com/fabiant7t/totalos/pkg/server"
)

// SelectStorageDisk excludes the system disk and returns the unique eligible disk
// with the required serial, or the largest eligible disk when none is required.
func SelectStorageDisk(disks []server.Disk, systemDisk server.Disk, pref *Preference) (server.Disk, error) {
	if pref == nil {
		pref = &Preference{}
	}

	var storageDisk server.Disk

	for _, disk := range disks {
		if disk.Name == systemDisk.Name || disk.Size <= 0 {
			continue
		}
		// Skip USB devices unless explicitly allowed.
		if disk.Transport == "usb" && !pref.AllowUSB {
			continue
		}
		if pref.RequiredSerial != "" {
			if disk.Serial != pref.RequiredSerial {
				continue
			}
			if storageDisk.Size > 0 {
				return server.Disk{}, fmt.Errorf("multiple eligible storage disks match serial %q", pref.RequiredSerial)
			}
		} else if disk.Size <= storageDisk.Size {
			continue
		}
		storageDisk = disk
	}
	if storageDisk.Size > 0 {
		return storageDisk, nil
	}
	if pref.RequiredSerial != "" {
		return server.Disk{}, fmt.Errorf("no eligible storage disk matches serial %q", pref.RequiredSerial)
	}
	return server.Disk{}, errors.New("cannot select storage disk")
}
