package app

import (
	"strings"
	"testing"

	"github.com/irai/fshub/panels"
)

// Panels are grouped by job, the groups in panels.Groups order, and a type
// with no group or an unknown one is under Other.
func TestByGroup(t *testing.T) {
	got := byGroup([]panels.Info{
		{Type: "x.b", Title: "B", Group: panels.GroupTools},
		{Type: "x.z", Title: "Z", Group: panels.GroupNavigators},
		{Type: "x.a", Title: "A", Group: panels.GroupNavigators},
		{Type: "x.n", Title: "N"},
		{Type: "x.q", Title: "Q", Group: "Quirky"},
	})
	var s []string
	for _, g := range got {
		var titles []string
		for _, i := range g {
			titles = append(titles, i.Title)
		}
		s = append(s, g[0].GroupOf()+":"+strings.Join(titles, ","))
	}
	if want := "Navigators:A,Z|Test and tools:B|Other:N,Q"; strings.Join(s, "|") != want {
		t.Fatalf("got %s, want %s", strings.Join(s, "|"), want)
	}
	for _, i := range panels.List() {
		if i.User && i.Viewable() && i.GroupOf() == panels.GroupOther {
			t.Errorf("%s has no group", i.Type)
		}
	}
}
