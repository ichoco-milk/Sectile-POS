//go:build !windows

package devices

import (
	"fmt"
	"runtime"
)

func readInfo() Info {
	return Info{System: runtime.GOOS, Processor: fmt.Sprintf("%s, %d cores", runtime.GOARCH, runtime.NumCPU())}
}
