package engine

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

const idTimeLayout = "20060102T150405.000Z"

func newID(prefix string, at time.Time) string {
	return prefix + "-" + at.UTC().Format(idTimeLayout) + "-" + suffix()
}

func CampaignID(at time.Time) string     { return newID("cmp", at) }
func DispositionID(at time.Time) string  { return newID("dsp", at) }
func ReceiptID(campaignID string) string { return "rcp-" + campaignID }
func AttemptID(index int) string         { return fmt.Sprintf("attempt-%03d", index) }

func suffix() string {
	var b [2]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "0000"
	}
	return hex.EncodeToString(b[:])
}
