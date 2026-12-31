package disk

import (
	"strings"
	"testing"

	"github.com/fabiant7t/totalos/pkg/server"
)

func TestSelectSystemDisk(t *testing.T) {
	a := server.Disk{Name: "sda", Serial: "A1"}
	b := server.Disk{Name: "sdb", Serial: "B2"}
	duplicate := server.Disk{Name: "sdc", Serial: "A1"}
	usb := server.Disk{Name: "sdd", Serial: "01", Transport: "usb"}
	disks := []server.Disk{usb, b, a}

	for _, tt := range []struct {
		name    string
		disks   []server.Disk
		pref    *Preference
		want    server.Disk
		wantErr string
	}{
		{"automatic", disks, &Preference{}, a, ""},
		{"nil preferences", disks, nil, a, ""},
		{"automatic with USB", disks, &Preference{AllowUSB: true}, usb, ""},
		{"automatic tie uses last", []server.Disk{a, duplicate, b}, nil, duplicate, ""},
		{"exact override", disks, &Preference{RequiredSerial: "B2"}, b, ""},
		{"missing", disks, &Preference{RequiredSerial: "C3"}, server.Disk{}, `no eligible system disk matches serial "C3"`},
		{"duplicate", []server.Disk{a, b, duplicate}, &Preference{RequiredSerial: "A1"}, server.Disk{}, `multiple eligible system disks match serial "A1"`},
		{"case sensitive", disks, &Preference{RequiredSerial: "b2"}, server.Disk{}, `no eligible system disk matches serial "b2"`},
		{"USB excluded", disks, &Preference{RequiredSerial: "01"}, server.Disk{}, `no eligible system disk matches serial "01"`},
		{"USB allowed", disks, &Preference{RequiredSerial: "01", AllowUSB: true}, usb, ""},
		{"excluded duplicate", []server.Disk{a, {Serial: "A1", Transport: "usb"}}, &Preference{RequiredSerial: "A1"}, a, ""},
		{"empty", nil, nil, server.Disk{}, "cannot select system disk"},
		{"empty with serial", nil, &Preference{RequiredSerial: "A1"}, server.Disk{}, `no eligible system disk matches serial "A1"`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SelectSystemDisk(tt.disks, tt.pref)
			if tt.wantErr == "" && err != nil {
				t.Fatal(err)
			}
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("error = %v, want %q", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
