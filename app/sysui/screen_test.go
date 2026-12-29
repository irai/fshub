package sysui

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fake is a made-up cockpit that records what is done to it.
type fake struct {
	mu   sync.Mutex
	sys  System
	did  []string
	fail error
	said string
	none bool // no host says its settings
}

func (f *fake) get() System { f.mu.Lock(); defer f.mu.Unlock(); return f.sys }

func (f *fake) note(format string, a ...any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.did = append(f.did, fmt.Sprintf(format, a...))
	return f.fail
}

func (f *fake) Power(h uint64, typ string, on bool) error {
	return f.note("power %d %s %t", h, typ, on)
}
func (f *fake) OnTop(h uint64, typ string, on bool) error {
	return f.note("ontop %d %s %t", h, typ, on)
}
func (f *fake) Raise(h uint64, typ string) error       { return f.note("raise %d %s", h, typ) }
func (f *fake) FailItem(id string, failed bool) error  { return f.note("item %s %t", id, failed) }
func (f *fake) FailUnit(addr uint8, failed bool) error { return f.note("unit %d %t", addr, failed) }
func (f *fake) RestoreAll() error                      { return f.note("restore") }
func (f *fake) Demo(on bool) error                     { return f.note("demo %t", on) }

func (f *fake) Picture(h uint64, addr uint8) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 120, 60))
	draw.Draw(img, img.Rect, image.NewUniform(color.RGBA{20, 60, 110, 255}), image.Point{}, draw.Src)
	return img
}

var titles = [][2]string{{"Navigators", "GNC 355"}, {"Navigators", "GNS 530"}, {"Navigators", "GTN 625"}, {"Navigators", "GTN 635"},
	{"Flight displays", "G1000 MFD"}, {"Flight displays", "G1000 PFD"}, {"Flight displays", "G5 ADI"}, {"Flight displays", "G5 HSI"},
	{"Flight displays", "GDU 1210"}, {"Flight displays", "GI 275 MFD"}, {"Flight displays", "GI 275 PFD"},
	{"Autopilots", "GFC 600"}, {"Autopilots", "S-TEC System 50"}, {"Radios and audio", "Audio panel"},
	{"Instruction", "Instructor"}, {"Test and tools", "Flight test panel"}}

func typ(title string) string { return strings.ToLower(strings.ReplaceAll(title, " ", "")) }

func mkHost(id uint64, name string, on ...string) Host {
	h := Host{ID: id, Name: name, Switch: true}
	for _, t := range titles {
		is := false
		for _, o := range on {
			is = is || o == t[1]
		}
		h.Types = append(h.Types, Type{Type: typ(t[1]), Title: t[1], Group: t[0], On: is, Window: true, OnTop: t[1] == "GNS 530"})
	}
	for i, o := range on {
		h.Units = append(h.Units, Unit{Addr: uint8(id*20) + uint8(i), Type: typ(o), Name: o, Uses: "GPS 1", Items: []string{"gps.sbas"}})
	}
	return h
}

func cockpitSys() System {
	sys := System{Link: LinkUp, Sim: "MSFS 2024", Aircraft: "Cessna Skyhawk G1000", Gateway: "SIM-PC",
		Groups: []Group{
			{"Air data", []Item{{ID: "pitot", Name: "Pitot tube"}, {ID: "static", Name: "Static port"}, {ID: "adc", Name: "Computer"}}},
			{"Attitude and heading", []Item{{ID: "ahrs", Name: "AHRS"}}},
			{"GPS receiver", []Item{{ID: "gps", Name: "Receiver"}, {ID: "gps.int", Name: "Integrity"}, {ID: "gps.sbas", Name: "SBAS"}}},
			{"Radios", []Item{{ID: "nav", Name: "NAV receivers"}}},
			{"Aircraft", []Item{{ID: "engine", Name: "Engine"}, {ID: "vacuum", Name: "Vacuum pump"}, {ID: "elec", Name: "Electrical"}}},
		},
		Hosts: []Host{
			mkHost(1, "SIM-PC", "Audio panel"),
			mkHost(2, "PANEL-PC", "GTN 625", "GNS 530", "G1000 PFD", "G1000 MFD", "GFC 600", "G5 ADI", "G5 HSI", "GI 275 PFD", "GI 275 MFD"),
			mkHost(3, "cockpit-pi"),
		}}
	sys.Hosts[0].Gateway, sys.Hosts[1].This, sys.Hosts[2].New = true, true, true
	return sys
}

// shot saves a picture of the screen when FSHUB_SCREENSHOTS names a folder.
func shot(t *testing.T, name string, img image.Image) {
	t.Helper()
	dir := os.Getenv("FSHUB_SCREENSHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// click presses and lets go of the thing named id.
func (s *Screen) click(t *testing.T, id string) {
	t.Helper()
	s.mu.Lock()
	p := image.Pt(-1, -1)
	for _, h := range s.hits {
		if h.id == id {
			p = h.r.Min.Add(h.r.Size().Div(2))
		}
	}
	s.mu.Unlock()
	if p.X < 0 {
		t.Fatalf("nothing to click named %s", id)
	}
	s.Touch(p.X, p.Y)
	s.DrawFlex(s.w, s.h, s.s)
	s.Release(p.X, p.Y)
}

func (f *fake) wait(t *testing.T, want string) {
	t.Helper()
	for i := 0; i < 200; i++ {
		f.mu.Lock()
		got := strings.Join(f.did, "; ")
		f.mu.Unlock()
		if got == want {
			f.mu.Lock()
			f.did = nil
			f.mu.Unlock()
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	t.Fatalf("did %q, want %q", f.did, want)
}

func open(sys System) (*Screen, *fake) {
	f := &fake{sys: sys}
	s := New(f.get, f)
	s.DrawFlex(1024, 768, 1)
	return s, f
}

func (s *Screen) rect(id string) (image.Rectangle, bool) {
	for _, h := range s.hits {
		if h.id == id {
			return h.r, true
		}
	}
	return image.Rectangle{}, false
}

// Every host has a row to itself: no part of a host is beside another's,
// at any width and however many panels it has.
func TestHostsHaveTheirOwnRow(t *testing.T) {
	for _, w := range []int{800, 1024, 1600, 2560} {
		s, _ := open(cockpitSys())
		s.DrawFlex(w, 2000, 1)
		type span struct{ top, bottom int }
		rows := map[uint64]span{}
		for _, h := range s.sys.Hosts {
			sp := span{1 << 30, 0}
			for _, hit := range s.hits {
				if strings.HasPrefix(hit.id, fmt.Sprintf("host:%x", h.ID)) || strings.HasPrefix(hit.id, fmt.Sprintf("unit:%x:", h.ID)) ||
					hit.id == fmt.Sprintf("empty:%x", h.ID) {
					sp = span{min(sp.top, hit.r.Min.Y), max(sp.bottom, hit.r.Max.Y)}
					if hit.r.Max.X > w-16 {
						t.Errorf("width %d: %s runs off the screen: %v", w, hit.id, hit.r)
					}
				}
			}
			rows[h.ID] = sp
		}
		for i := 1; i < len(s.sys.Hosts); i++ {
			a, b := rows[s.sys.Hosts[i-1].ID], rows[s.sys.Hosts[i].ID]
			if b.top <= a.bottom {
				t.Errorf("width %d: host %d starts at %d, beside the one before, which ends at %d", w, i, b.top, a.bottom)
			}
		}
	}
}

// Clicks do what they say, and only on release in the same place.
func TestClicks(t *testing.T) {
	s, f := open(cockpitSys())
	s.click(t, "item:pitot")
	f.wait(t, "item pitot true")
	s.click(t, "group:GPS receiver")
	f.wait(t, "item gps true; item gps.int true; item gps.sbas true")
	s.DrawFlex(1024, 768, 1)
	s.click(t, "unit:2:40")
	f.wait(t, "raise 2 gtn625")
	s.DrawFlex(1024, 768, 1)
	s.click(t, "unit-fail")
	f.wait(t, "unit 40 true")
	s.DrawFlex(1024, 768, 1)
	s.click(t, "unit-off")
	f.wait(t, "power 2 gtn625 false")

	// a press that moves away is not a click
	r, _ := s.rect("item:pitot")
	s.Touch(r.Min.X+5, r.Min.Y+5)
	s.Release(r.Min.X+5, r.Max.Y+200)
	s.Touch(r.Min.X+5, r.Min.Y+5)
	s.Drag(r.Min.X+5, r.Min.Y+40, 0, 35)
	s.Release(r.Min.X+5, r.Min.Y+5)
	time.Sleep(20 * time.Millisecond)
	f.wait(t, "")
}

// A host's panels open over the screen, flick at once, and go back when
// the host refuses.
func TestHostDialog(t *testing.T) {
	s, f := open(cockpitSys())
	s.click(t, "host:3")
	shot(t, "dialog", s.DrawFlex(1024, 768, 1))
	if _, ok := s.rect("item:pitot"); ok {
		t.Fatal("the screen behind the dialog is still clicked")
	}
	s.click(t, "type:gns530")
	if !s.shownOn(3, Type{Type: "gns530"}) {
		t.Fatal("the switch waits for the host")
	}
	f.wait(t, "power 3 gns530 true")

	f.mu.Lock()
	f.fail = errors.New("fshub: no room")
	f.mu.Unlock()
	s.click(t, "type:gtn625")
	f.wait(t, "power 3 gtn625 true")
	for i := 0; i < 100; i++ {
		s.mu.Lock()
		toast := s.toast
		s.mu.Unlock()
		if toast != "" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	s.DrawFlex(1024, 768, 1)
	if s.toast != "no room" || s.shownOn(3, Type{Type: "gtn625"}) {
		t.Fatalf("toast %q; switch still on %t", s.toast, s.shownOn(3, Type{Type: "gtn625"}))
	}
	if !s.KeyPress("Escape") || s.dialog != 0 {
		t.Fatal("Escape did not close the dialog")
	}
	s.DrawFlex(1024, 768, 1)
	s.click(t, "empty:3")
	if s.dialog != 3 {
		t.Fatal("Turn panels on did not open the dialog")
	}
	s.DrawFlex(1024, 768, 1)
	s.click(t, "done")
	if s.dialog != 0 {
		t.Fatal("Done did not close the dialog")
	}
}

// "Always on top" is ticked in a host's panels, on or off, without flicking
// the panel's switch, and only where panels open in windows.
func TestDialogOnTop(t *testing.T) {
	sys := cockpitSys()
	for i := range sys.Hosts[2].Types {
		sys.Hosts[2].Types[i].Window = false
	}
	s, f := open(sys)
	s.click(t, "host:2")
	shot(t, "dialog-ontop", s.DrawFlex(1024, 768, 1))
	shot(t, "dialog-ontop-800", s.DrawFlex(800, 480, 1))
	s.DrawFlex(1024, 768, 1)
	s.click(t, "ontop:gtn635")
	f.wait(t, "ontop 2 gtn635 true")
	s.mu.Lock()
	p, ok := s.pending[topKey(2, "gtn635")]
	s.mu.Unlock()
	if !ok || !p.on {
		t.Fatal("the box waits for the host")
	}
	s.click(t, "ontop:gns530") // ticked already
	f.wait(t, "ontop 2 gns530 false")
	s.click(t, "type:gtn635")
	f.wait(t, "power 2 gtn635 true")
	s.KeyPress("Escape")
	s.DrawFlex(1024, 768, 1)
	s.click(t, "host:3")
	s.DrawFlex(1024, 768, 1)
	if _, ok := s.rect("ontop:gtn635"); ok {
		t.Fatal("offered on a host without windows")
	}
}

// More hosts than fit scroll under a gateway that stays.
func TestScroll(t *testing.T) {
	sys := cockpitSys()
	for i := 4; i < 12; i++ {
		sys.Hosts = append(sys.Hosts, mkHost(uint64(i), fmt.Sprintf("pi-%d", i), "G5 ADI", "G5 HSI"))
	}
	s, _ := open(sys)
	before, _ := s.rect("item:pitot")
	for i := 0; i < 100; i++ {
		s.Wheel(500, 500, -1, false)
	}
	img := s.DrawFlex(1024, 768, 1)
	shot(t, "scrolled", img)
	if after, _ := s.rect("item:pitot"); after != before {
		t.Fatalf("the gateway moved: %v, was %v", after, before)
	}
	last, ok := s.rect("host:b")
	if !ok || last.Max.Y > 768-footerH || last.Dy() != tileH {
		t.Fatalf("the last host is not in view: %v %t", last, ok)
	}
	// on a short screen the gateway leaves no room, so all of it scrolls
	s.DrawFlex(800, 400, 1)
	for i := 0; i < 100; i++ {
		s.Wheel(500, 300, -1, false)
	}
	s.DrawFlex(800, 400, 1)
	if last, ok = s.rect("host:b"); !ok || last.Dy() != tileH {
		t.Fatalf("short screen: the last host is not in view: %v %t", last, ok)
	}
}

// The states of the cockpit, drawn, with a picture of each on request.
func TestStates(t *testing.T) {
	faults := cockpitSys()
	faults.Groups[0].Items[0].Failed = true
	faults.Failures = 2
	for i := range faults.Hosts[1].Units {
		if i < 5 {
			faults.Hosts[1].Units[i].Reason = "Pitot blocked"
		}
	}
	faults.Hosts[1].Units[7].Failed = true
	lost := cockpitSys()
	lost.Link = LinkLost
	first := System{Hosts: []Host{mkHost(1, "DESKTOP-1")}}
	first.Hosts[0].This = true
	menu, silent := first, first
	menu.Wait, menu.WaitHost = WaitFlight, "DESKTOP-1"
	silent.Wait, silent.WaitHost = WaitAnswer, "DESKTOP-1"
	menu.WaitSim, silent.WaitSim, silent.WaitLink = "X-Plane", "X-Plane", "UDP port 49000"
	old := cockpitSys()
	old.Hosts[2].Switch, old.Hosts[2].New, old.Demo, old.Sim = false, false, true, "Demo aircraft"
	for name, sys := range map[string]System{"system": cockpitSys(), "faults": faults, "lost": lost, "first": first, "menu": menu, "silent": silent, "old": old} {
		s, f := open(sys)
		for _, size := range [][2]int{{1024, 768}, {800, 480}} {
			img := s.DrawFlex(size[0], size[1], 1)
			if b := img.Bounds(); b.Dx() != size[0] || b.Dy() != size[1] {
				t.Fatalf("%s: drawn %v, want %v", name, b, size)
			}
			shot(t, fmt.Sprintf("%s-%d", name, size[0]), img)
		}
		if name == "first" {
			s.click(t, "demo")
			f.wait(t, "demo true")
		}
		if name == "faults" {
			s.DrawFlex(1024, 768, 1)
			s.click(t, "restore")
			f.wait(t, "restore")
			s.click(t, "unit:2:40")
			shot(t, "selected-2x", s.DrawFlex(1024, 768, 2))
		}
	}
}
