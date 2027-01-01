package fsutil

import (
	"strconv"
	"strings"
)

// ParseDecimalSize converts sizes as docker and brew print them ("1.2GB",
// "850kB") to bytes, with 1000-based units. Returns 0 if s is not a size.
func ParseDecimalSize(s string) int64 {
	for _, u := range []struct {
		suffix string
		mul    float64
	}{{"TB", 1e12}, {"GB", 1e9}, {"MB", 1e6}, {"KB", 1e3}, {"B", 1}} {
		if num, ok := strings.CutSuffix(strings.ToUpper(s), u.suffix); ok {
			f, _ := strconv.ParseFloat(num, 64)
			return int64(f * u.mul)
		}
	}
	return 0
}
