package navdb

import (
	"strings"
	"testing"
)

func TestWaypointSources(t *testing.T) {
	if c := Demo().CountBySource(); c[SourceDemo] == 0 || len(c) != 1 {
		t.Fatalf("demo data sources %v", c)
	}
	db := New()
	if err := LoadXPlaneFixes(db, strings.NewReader("I\n1101 Version\n\n-33.9 151.1 ABCDE ENRT YM\n99\n")); err != nil {
		t.Fatal(err)
	}
	if c := db.CountBySource(); c[SourceXPlaneFix] != 1 {
		t.Fatalf("X-Plane fix sources %v", c)
	}
	for s, want := range map[Source]string{SourceUnit: "unit", SourceOpenData: "open data", SourceSimulator: "simulator"} {
		if s.String() != want {
			t.Errorf("%d: %q", s, s.String())
		}
	}
}
