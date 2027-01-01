package zim

import "math"

func int64FromU64(v uint64) int64 {
	if v > math.MaxInt64 {
		return math.MaxInt64
	}
	return int64(v) // #nosec G115 -- bounded by the check above.
}

func u64FromInt(v int) uint64 {
	if v < 0 {
		return 0
	}
	return uint64(v) // #nosec G115 -- bounded by the check above.
}

func u64FromI64(v int64) uint64 {
	if v < 0 {
		return 0
	}
	return uint64(v) // #nosec G115 -- bounded by the check above.
}
