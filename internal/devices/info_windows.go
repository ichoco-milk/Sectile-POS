package devices

import (
	"strconv"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func readInfo() Info {
	return Info{
		System:      system(),
		Processor:   strings.Join(strings.Fields(readRegistry(`HARDWARE\DESCRIPTION\System\CentralProcessor\0`, "ProcessorNameString")), " "),
		MemoryBytes: memoryBytes(),
	}
}

func system() string {
	const path = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`
	name := readRegistry(path, "ProductName")
	// Windows 11 still says that it is 10. It starts at this build.
	const firstOf11 = 22000
	if build, err := strconv.Atoi(readRegistry(path, "CurrentBuildNumber")); err == nil && build >= firstOf11 {
		name = strings.Replace(name, "Windows 10", "Windows 11", 1)
	}
	return strings.TrimSpace(name + " " + readRegistry(path, "DisplayVersion"))
}

// readRegistry returns a text of the registry, or nothing if it is not there.
func readRegistry(path, name string) string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()
	value, _, _ := key.GetStringValue(name)
	return value
}

func memoryBytes() int64 {
	// MEMORYSTATUSEX
	status := struct {
		length, load     uint32
		total            uint64
		_, _, _, _, _, _ uint64
	}{}
	status.length = uint32(unsafe.Sizeof(status))
	if done, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&status))); done == 0 {
		return 0
	}
	return int64(status.total)
}
