package providers

import "math"

// ParseResponse rejects negative counts, including sums that cannot fit in int64.
func sumTokens(counts ...int64) int64 {
	var total int64
	for _, count := range counts {
		if count < 0 || count > math.MaxInt64-total {
			return -1
		}
		total += count
	}
	return total
}
