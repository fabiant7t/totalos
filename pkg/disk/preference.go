package disk

type Preference struct {
	AllowUSB       bool
	RequiredSerial string // Empty selects the system disk automatically.
}
