package devices

import "os"

// Info is what a PC says about itself, so that the user can tell which one it is. What could not be read is
// empty.
type Info struct {
	// Name is that of the PC. The user can give it another one in the network.
	Name string `json:"name"`
	// System is such as "Windows 11 Home 24H2".
	System      string `json:"system"`
	Processor   string `json:"processor"`
	MemoryBytes int64  `json:"memoryBytes"`
}

// ReadInfo returns that of this PC.
func ReadInfo() Info {
	info := readInfo()
	// Without a name there is still the processor.
	info.Name, _ = os.Hostname()
	return info
}
