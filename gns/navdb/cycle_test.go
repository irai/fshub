package navdb

import (
	"strings"
	"testing"
	"time"
)

func date(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 0, 0, 0, 0, time.UTC) }

// TestCycle: AIRAC cycles against their published dates. 2409 is the GTN
// trainer's navigation database (effective 05-SEP-24, expires 03-OCT-24);
// 2406 is X-Plane 12's.
func TestCycle(t *testing.T) {
	tests := []struct {
		name     string
		eff, exp time.Time
	}{
		{"2401", date(2024, 1, 25), date(2024, 2, 22)},
		{"2406", date(2024, 6, 13), date(2024, 7, 11)},
		{"2409", date(2024, 9, 5), date(2024, 10, 3)},
		{"2413", date(2024, 12, 26), date(2025, 1, 23)},
		{"2501", date(2025, 1, 23), date(2025, 2, 20)},
		{"2313", date(2023, 12, 28), date(2024, 1, 25)},
		{"2014", date(2020, 12, 31), date(2021, 1, 28)},  // a year with 14 cycles
		{"0711", date(2007, 10, 25), date(2007, 11, 22)}, // the GNS trainer's
		{"2612", date(2026, 11, 26), date(2026, 12, 24)},
	}
	for _, tt := range tests {
		c, ok := ParseCycle(tt.name)
		if !ok {
			t.Fatalf("ParseCycle(%s) failed", tt.name)
		}
		if c.String() != tt.name || !c.Effective().Equal(tt.eff) || !c.Expires().Equal(tt.exp) {
			t.Errorf("%s: %s effective %v expires %v", tt.name, c, c.Effective(), c.Expires())
		}
		for _, at := range []time.Time{tt.eff, tt.exp.Add(-time.Second), tt.eff.Add(36 * time.Hour)} {
			if got := CycleAt(at); got != c {
				t.Errorf("CycleAt(%v) = %s, want %s", at, got, c)
			}
		}
		if c.Status(tt.eff.Add(-time.Second)) != CycleNotYet || c.Status(tt.eff) != CycleCurrent || c.Status(tt.exp) != CycleExpired {
			t.Errorf("%s: status at the edges", tt.name)
		}
	}
	for _, bad := range []string{"", "24", "2400", "2415", "2414", "2314", "abcd", "24091"} {
		if c, ok := ParseCycle(bad); ok {
			t.Errorf("ParseCycle(%q) = %s", bad, c)
		}
	}
	if s := FormatDBDate(date(2024, 10, 3)); s != "03-OCT-24" {
		t.Errorf("FormatDBDate = %s", s)
	}
}

// TestXPlaneFixesCycle: the cycle in an earth_fix.dat header becomes the
// database's version; data with none is taken as current.
func TestXPlaneFixesCycle(t *testing.T) {
	db := New()
	hdr := "I\n1200 Version - data cycle 2406, build 20251002, metadata FixXP1200.\n\n-33.9 151.1 ABCDE ENRT YM\n99\n"
	if err := LoadXPlaneFixes(db, strings.NewReader(hdr)); err != nil {
		t.Fatal(err)
	}
	if v := db.Version(); v.Region != "X-Plane" || v.Cycle.String() != "2406" {
		t.Errorf("version %+v", v)
	}
	if db.Len() != 1 {
		t.Errorf("fixes %d", db.Len())
	}
	now := date(2026, 12, 3)
	if v := db.Version().At(now); v.Cycle.String() != "2406" || v.Cycle.Status(now) != CycleExpired {
		t.Errorf("At: %+v", v)
	}
	if v := New().Version().At(now); v.Cycle.String() != "2612" || v.Region != "Simulator" || v.Cycle.Status(now) != CycleCurrent {
		t.Errorf("no cycle: %+v", v)
	}
}
