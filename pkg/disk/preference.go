package disk

type Preference struct {
	AllowUSB       bool
	RequiredSerial string // Empty selects the disk automatically.
}
