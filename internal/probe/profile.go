package probe

import (
	"fmt"
	"hash/fnv"
)

// DeriveSeed is the stable contract that binds a campaign seed and attempt
// number to one reproducibly generated mock sample.
func DeriveSeed(campaignSeed int64, attempt int) int64 {
	h := fnv.New64a()
	fmt.Fprintf(h, "attempt:%d:campaign:%d", attempt, campaignSeed)
	return int64(h.Sum64())
}

// SeedLabel is used in human-facing evidence.
func SeedLabel(seed int64) string { return fmt.Sprintf("%d", seed) }
