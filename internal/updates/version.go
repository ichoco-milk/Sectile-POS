package updates

import (
	"fmt"
	"strconv"
	"strings"
)

// version is that of a release, such as 0.9.0.
type version [3]int

func parseVersion(text string) (version, error) {
	var parsed version
	parts := strings.Split(text, ".")
	if len(parts) != len(parsed) {
		return version{}, fmt.Errorf("version %q: expected three numbers", text)
	}
	for i, part := range parts {
		// Windows keeps each one in 16 bits, and the installer compares those.
		number, err := strconv.ParseUint(part, 10, 16)
		if err != nil {
			return version{}, fmt.Errorf("version %q: %w", text, err)
		}
		parsed[i] = int(number)
	}
	return parsed, nil
}

func (v version) String() string { return fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2]) }

func (v version) isAfter(other version) bool {
	for i := range v {
		if v[i] != other[i] {
			return v[i] > other[i]
		}
	}
	return false
}
