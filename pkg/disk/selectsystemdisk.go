package disk

import (
	"errors"
	"fmt"

	"github.com/fabiant7t/totalos/pkg/server"
)

// SelectSystemDisk returns the unique eligible disk with the required serial,
// or the eligible disk with the lowest serial when none is required.
func SelectSystemDisk(disks []server.Disk, pref *Preference) (server.Disk, error) {
	if pref == nil {
		pref = &Preference{}
	}

	var selected server.Disk
	found := false
	for _, disk := range disks {
		if disk.Transport == "usb" && !pref.AllowUSB {
			continue
		}
		if pref.RequiredSerial != "" {
			if disk.Serial != pref.RequiredSerial {
				continue
			}
			if found {
				return server.Disk{}, fmt.Errorf("multiple eligible system disks match serial %q", pref.RequiredSerial)
			}
		} else if found && disk.Serial > selected.Serial {
			// As before, the last disk wins ties in automatic selection.
			continue
		}
		selected = disk
		found = true
	}
	if found {
		return selected, nil
	}
	if pref.RequiredSerial != "" {
		return server.Disk{}, fmt.Errorf("no eligible system disk matches serial %q", pref.RequiredSerial)
	}
	return server.Disk{}, errors.New("cannot select system disk")
}
