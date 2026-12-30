package sysui

import (
	"fmt"
	"testing"
)

// A setting that is typed: with the keys on the screen, or a keyboard.
func TestSettingsEntry(t *testing.T) {
	s, f := open(cockpitSys())
	s.click(t, "settings")
	s.redraw()
	s.click(t, "page:home")
	s.redraw()
	if _, ok := s.rect("set:home:key:Y"); ok {
		t.Fatal("the keys show before it is opened")
	}
	s.click(t, "set:home")
	s.redraw()
	for _, k := range []string{"Y", "S", "S", "<", "B", "K"} {
		s.click(t, "set:home:key:"+k)
		s.redraw()
	}
	if s.set.typed != "YSBK" {
		t.Fatalf("typed %q", s.set.typed)
	}
	shot(t, "settings-entry", s.img)
	s.click(t, "set:home:set")
	f.wait(t, fmt.Sprintf("set %d/0 home YSBK", PageHome))
	s.redraw()
	if _, ok := s.rect("set:home:key:Y"); ok {
		t.Fatal("still open after Set")
	}

	// a keyboard; Escape closes the entry only
	s.click(t, "set:home")
	for _, k := range []string{"Enter", "K", "X", "Backspace", "7", "Left"} {
		s.KeyPress(k)
	}
	if s.set.typed != "K7" {
		t.Fatalf("typed %q", s.set.typed)
	}
	if !s.KeyPress("Escape") || s.set.entry != "" || !s.set.open {
		t.Fatal("Escape did not close the entry alone")
	}
	s.redraw()
	s.click(t, "set:home")
	s.KeyPress("K")
	s.KeyPress("Enter")
	f.wait(t, fmt.Sprintf("set %d/0 home K", PageHome))

	s.redraw()
	s.click(t, "set:home")
	s.redraw()
	s.click(t, "set:home:clear")
	f.wait(t, fmt.Sprintf("set %d/0 home ", PageHome))

	// the keys fit the smallest screen
	s.openEntry("home")
	s.DrawFlex(800, 480, 1)
	shot(t, "settings-entry-800", s.img)
	for _, h := range s.hits {
		if h.r.Max.X > 800-16 {
			t.Errorf("%s runs off the side: %v", h.id, h.r)
		}
	}
}
