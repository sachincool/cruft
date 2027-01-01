package runner

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync/atomic"
)

// Budget tracks bytes reclaimed against an optional cap.
// A zero cap means unlimited.
type Budget struct {
	cap   int64
	freed atomic.Int64
}

func NewBudget(cap int64) *Budget { return &Budget{cap: cap} }

// Add records bytes freed.
func (b *Budget) Add(bytes int64) { b.freed.Add(bytes) }

// Limited reports whether a byte cap is set at all.
func (b *Budget) Limited() bool { return b.cap > 0 }

// Exhausted returns true if the cap has been reached.
func (b *Budget) Exhausted() bool { return b.Limited() && b.freed.Load() >= b.cap }

// ParseSize parses strings like "5GB", "500MB", "1.5G", "200000" (raw bytes).
func ParseSize(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, nil
	}
	upper := strings.ToUpper(s)
	multipliers := []struct {
		suffix string
		mul    float64
	}{
		{"TB", 1 << 40}, {"GB", 1 << 30}, {"MB", 1 << 20}, {"KB", 1 << 10},
		{"T", 1 << 40}, {"G", 1 << 30}, {"M", 1 << 20}, {"K", 1 << 10},
		{"B", 1},
	}
	for _, m := range multipliers {
		if strings.HasSuffix(upper, m.suffix) {
			num := strings.TrimSuffix(upper, m.suffix)
			f, err := strconv.ParseFloat(strings.TrimSpace(num), 64)
			if err != nil {
				return 0, fmt.Errorf("invalid size %q: %w", s, err)
			}
			return toBytes(s, f*m.mul)
		}
	}
	// Bare number → bytes.
	f, err := strconv.ParseFloat(upper, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid size %q: %w", s, err)
	}
	return toBytes(s, f)
}

// toBytes rejects sizes that are not a positive int64. A cap of 0 or less
// means "unlimited" to Budget, the opposite of what such an input asks for.
func toBytes(s string, f float64) (int64, error) {
	if !(f >= 1 && f < math.MaxInt64) {
		return 0, fmt.Errorf("invalid size %q: must be more than 0", s)
	}
	return int64(f), nil
}
