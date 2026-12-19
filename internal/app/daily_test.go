package app

import (
	"testing"
	"time"
)

// Refresh when the local calendar day changes, even across a year or time zone.
func TestDailyRenewed(t *testing.T) {
	jp := time.FixedZone("JST", 9*3600)
	before := time.Date(2026, 12, 31, 23, 59, 0, 0, jp)
	if !dailyRenewed(before.UTC(), before.Add(time.Minute)) {
		t.Fatal("missed local midnight")
	}
	if dailyRenewed(before.UTC(), before.Add(30*time.Second)) {
		t.Fatal("refreshed on the same local day")
	}
}
