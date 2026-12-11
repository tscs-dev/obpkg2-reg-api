package Utility

import (
	"strconv"
	"strings"
)

// CompareVersions compares two dot-separated numeric version strings.
// Returns positive if a > b, negative if a < b, 0 if equal.
// Missing segments are treated as 0 (e.g. "1.2" == "1.2.0").
func CompareVersions(a, b string) int {
	partsA := strings.Split(a, ".")
	partsB := strings.Split(b, ".")
	maxLen := len(partsA)
	if len(partsB) > maxLen {
		maxLen = len(partsB)
	}
	for i := 0; i < maxLen; i++ {
		var va, vb int
		if i < len(partsA) {
			va, _ = strconv.Atoi(partsA[i])
		}
		if i < len(partsB) {
			vb, _ = strconv.Atoi(partsB[i])
		}
		if va != vb {
			return va - vb
		}
	}
	return 0
}
