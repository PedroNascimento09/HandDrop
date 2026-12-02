package storage

import "testing"

func TestReservedDeviceAllDevices(t *testing.T) {
	devices := []string{"CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9", "LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9"}
	for _, dev := range devices {
		t.Run(dev, func(t *testing.T) {
			if !reservedDevice(dev) {
				t.Errorf("reservedDevice(%q) = false, want true", dev)
			}
			if !reservedDevice(dev + ".jpg") {
				t.Errorf("reservedDevice(%q) = false, want true", dev+".jpg")
			}
			if !reservedDevice(dev + ".txt") {
				t.Errorf("reservedDevice(%q) = false, want true", dev+".txt")
			}
		})
	}
}

func TestReservedDeviceNonDevices(t *testing.T) {
	nonDevices := []string{"FILE", "PHOTO", "IMAGE", "DOC", "CONSOLE", "COMPUTER", "LAPTOP", "PRINTER", "AUXILIARY", "COM0", "COM10", "LPT0", "LPT10", "CON1", "PRN1"}
	for _, name := range nonDevices {
		t.Run(name, func(t *testing.T) {
			if reservedDevice(name) {
				t.Errorf("reservedDevice(%q) = true, want false", name)
			}
		})
	}
}

func TestReservedDeviceCaseInsensitive(t *testing.T) {
	cases := []string{"con", "Con", "CON", "cOn", "com1", "Com1", "COM1", "lpt1", "Lpt1", "LPT1"}
	for _, c := range cases {
		t.Run(c, func(t *testing.T) {
			if !reservedDevice(c) {
				t.Errorf("reservedDevice(%q) = false, want true", c)
			}
		})
	}
}

func TestReservedDeviceTrailingDots(t *testing.T) {
	// Trailing dots should still be detected as reserved if the base is reserved
	cases := []string{"COM1.", "COM1..", "COM1..."}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			// These should still be reserved since the base name is reserved
			if !reservedDevice(name) {
				t.Errorf("reservedDevice(%q) = false, want true (base is reserved)", name)
			}
		})
	}
}

func TestReservedDeviceWithExtensions(t *testing.T) {
	// Test reserved names with common extensions - the base name is still reserved
	cases := []struct {
		name string
		want bool
	}{
		{"COM1.jpg", true},
		{"COM1.txt", true},
		{"COM1.pdf", true},
		{"LPT1.jpg", true},
		{"LPT1.txt", true},
		{"AUX.csv", true},
		{"NUL.json", true},
		{"PRN.doc", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := reservedDevice(tc.name)
			if got != tc.want {
				t.Errorf("reservedDevice(%q) = %v, want %v", tc.name, got, tc.want)
			}
		})
	}
}

func TestReservedDeviceNumbersOnly(t *testing.T) {
	// Numbers alone should not be reserved
	cases := []string{"1", "12", "123", "1234", "12345"}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			if reservedDevice(name) {
				t.Errorf("reservedDevice(%q) = true, want false", name)
			}
		})
	}
}

func TestReservedDeviceSingleChars(t *testing.T) {
	// Single characters that are not reserved
	cases := []string{"A", "B", "C", "X", "Y", "Z"}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			if reservedDevice(name) {
				t.Errorf("reservedDevice(%q) = true, want false", name)
			}
		})
	}
}
