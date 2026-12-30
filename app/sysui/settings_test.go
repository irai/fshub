package sysui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/cockpit"
)

func (f *fake) Set(p Page, id, value string) (string, error) {
	err := f.note("set %d/%d %s %s", p.Kind, p.Host, id, value)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.said, err
}

func (f *fake) Settings(p Page) ([]Section, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.none {
		return nil, false
	}
	opt := func(s ...string) (out []cockpit.Option) {
		for _, x := range s {
			out = append(out, cockpit.Option{Value: strings.ToLower(x), Title: x})
		}
		return out
	}
	switch p.Kind {
	case PageSystems:
		com := &Grid{Cols: []GridCol{{"1", "COM 1", "aircraft, frequency"}, {"2", "COM 2", "aircraft, frequency"}, {"3", "COM 3", "fshub only"}},
			Rows: []GridRow{{ID: "system|com|GTN#1", Name: "GTN635#1", At: "1", Primary: true}, {ID: "system|com|GNC#1", Name: "GNC355#1", At: "2", Primary: true}}}
		return []Section{
			{Section: cockpit.Section{Title: "Systems", Note: "Each table below is one job, with a row for each panel that does it and a column for each system. Click a circle to move a panel to that system."}},
			{Section: cockpit.Section{Title: "COM radios"}, Grid: com},
		}, true
	case PageHome:
		return []Section{
			{Section: cockpit.Section{Title: "Home", Items: []cockpit.Setting{{ID: "home", Kind: cockpit.KindEntry, Title: "Home airport", Value: "XMPL Example", On: true, Button: "Change",
				Note: "Several places in the world can have the same waypoint name. While there is no position from the simulator, the navigators take the one nearest your home airport."}}}},
			{Section: cockpit.Section{Title: "Navigation", Items: []cockpit.Setting{
				{ID: "plan", Kind: cockpit.KindChoice, Title: "Flight plan", Value: "shared", Options: opt("Shared", "Independent")},
				{ID: "hsi", Kind: cockpit.KindChoice, Title: "HSI 1 shows", Value: "gtn635#1", Options: opt("GTN635#1", "GNC355#1", "GNS530#1", "G1000PFD#1", "G1000MFD#1", "GTN625#2", "GTN625#3")}}}},
		}, true
	case PageSimulator:
		return []Section{
			{Section: cockpit.Section{Title: "Simulator", Items: []cockpit.Setting{{Title: "Connection", Value: "MSFS 2024 on SIM-PC"}}}},
			{Section: cockpit.Section{Title: "Aircraft profile on SIM-PC", Note: "Panels switch lights, pumps and other systems by neutral name, and the aircraft profile says how this aircraft does it.", Items: []cockpit.Setting{
				{Title: "Aircraft", Value: "Example 172"}, {Title: "Profile", Value: "Generic"},
				{ID: "2|guide", Kind: cockpit.KindAction, Title: "Write your own profile", Note: "Saves a guide with this aircraft's input events next to the profile files.", Button: "Save the guide"}}}},
		}, true
	case PageData:
		return []Section{
			{Section: cockpit.Section{Title: "Data", Note: "The data fshub brings in for the panels on every host."}},
			{Band: &Band{ID: "data:airports", Title: "Airports", Note: "Airports, runways and frequencies", On: true, State: "2 of 2 sources on", Off: "Panels find and draw no airports.",
				Sources: []BandSource{{ID: "data:airports/ourairports", Title: "OurAirports", Where: `74,123 airports, C:\Users\pilot\AppData\Roaming\fshub\navdata on SIM-PC`, State: "In use", On: true, Button: "Update", ButtonID: "get"},
					{ID: "data:airports/simulator", Title: "MS Flight Simulator", Where: "1,204 airports, the simulator's own database, through the gateway", State: "Fills gaps", On: true}},
				Users: []string{"G1000 MFD", "G1000 PFD", "GDU 1210", "GI 275 MFD", "GI 275 PFD", "GNC 355", "GNS 530", "GTN 625", "GTN 635", "Instructor"}, Credits: []string{"OurAirports: public domain."}}},
			{Band: &Band{ID: "data:airspace", Title: "Airspace", Note: "Boundaries on maps, and airspace alerts", On: true, State: "Needs attention", Bad: true,
				Sources: []BandSource{{ID: "data:airspace/file", Title: "Airspace file", Where: `D:\airspace.txt on SIM-PC`, State: "Can't read the file", Bad: true, On: true}}}},
			{Band: &Band{ID: "data:terrain", Title: "Terrain", Note: "Terrain on maps", On: true, Off: "Maps draw no terrain.",
				Sources: []BandSource{{ID: "data:terrain/aws", Title: "Terrain Tiles", On: true}}, Credits: []string{"a", "b", "c", "d", "e"},
				Items: []cockpit.Setting{
					{ID: "terrain:download", Kind: cockpit.KindSwitch, Title: "Download new terrain", Note: "As you fly. Off, panels use only the terrain already saved.", On: true},
					{ID: "terrain:max", Kind: cockpit.KindChoice, Title: "Storage limit on each computer", Value: "1 gb", Options: opt("250 MB", "500 MB", "1 GB", "2 GB", "5 GB", "10 GB")},
					{ID: "terrain:clear", Kind: cockpit.KindAction, Title: "Saved terrain", Note: "It is downloaded again when it is needed.", Button: "Clear", Confirm: "Delete the saved terrain on every computer?"}}}},
			{Band: &Band{ID: "data:none", Title: "Nothing", On: true, None: "No host has a file."}},
		}, true
	case PageStatus:
		return []Section{{Section: cockpit.Section{Title: "On the bus", Note: "Every panel on every computer."},
			Table: &Table{Head: []string{"Panel", "Type", "Host", "Roles"}, Rows: [][]string{{"GTN625#1", "garmin.gtn625", "PANEL-PC", "gps, crossfill:garmin, navigator and a list of roles that runs on and on and on"}}}}}, true
	}
	panels := &cockpit.Checks{Cols: []string{"Bezel", "Always on top"}}
	for _, n := range []string{"GNC 355", "GNS 530", "GTN 625", "GTN 635", "GDU 1210", "G5 ADI", "GI 275 PFD"} {
		panels.Rows = append(panels.Rows, cockpit.CheckRow{Title: n, Boxes: []cockpit.Check{{ID: "bezel:" + typ(n), On: true}, {ID: "ontop:" + typ(n)}}})
	}
	panels.Rows = append(panels.Rows, cockpit.CheckRow{Title: "GMA 340", Boxes: []cockpit.Check{{}, {ID: "ontop:gma340"}}}) // no bezel
	return []Section{
		{Section: cockpit.Section{Title: "Panels", Group: "Display", Checks: panels}},
		{Section: cockpit.Section{Title: "RealSimGear", Group: "Controls", Items: []cockpit.Setting{
			{ID: "rsg", Kind: cockpit.KindSwitch, Title: "RealSimGear GNS530", Note: "COM4, serial number SN42", Value: "waiting: the port is in use by another program", Bad: true, On: true}}}},
		{Section: cockpit.Section{Title: "Honeycomb Bravo", Group: "Controls", Items: []cockpit.Setting{
			{ID: "use", Kind: cockpit.KindSwitch, Title: "Use this device in fshub", On: true},
			{ID: "controls", Kind: cockpit.KindFold, Title: "Buttons and switches", Value: "2", Note: "A control set to Not used is left to the simulator's own settings."},
			{Title: "Last control used", Value: "HDG button"},
			{ID: "usual", Kind: cockpit.KindAction, Title: "Give every control its usual action", Note: "What the device is labelled for.", Button: "Use all", Confirm: "Replace the actions below?"},
			{ID: "do.hdg", Kind: cockpit.KindPick, Title: "HDG button", Value: "hdg mode", Options: opt("Not used", "Autopilot", "HDG mode", "NAV mode", "APR mode", "ALT mode", "COM 1 swap", "COM 2 swap", "NAV 1 swap", "Transponder ident")},
			{ID: "do.nav", Kind: cockpit.KindPick, Title: "NAV button", Value: "not used", Options: opt("Not used", "NAV mode")}}}},
		{Section: cockpit.Section{Title: "Stop fshub", Items: []cockpit.Setting{{ID: "stop", Kind: cockpit.KindAction, Title: "Stop fshub on PANEL-PC", Note: "Its panels stop. To start it again, run fshub on that computer.", Button: "Stop fshub", Confirm: "Stop it now?"}}}},
	}, true
}

func (s *Screen) redraw() { s.DrawFlex(1024, 768, 1) }

// toEnd scrolls the page to its end (d -1) or its top (d 1).
func (s *Screen) toEnd(d int) {
	s.redraw()
	for range 100 {
		s.Wheel(500, 500, d, false)
	}
	s.redraw()
	s.redraw() // the first may have found the page shorter
}

func (s *Screen) toastIs(t *testing.T, want string, ok bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		s.mu.Lock()
		got, isOK := s.toast, s.toastOK
		s.mu.Unlock()
		if got == want && isOK == ok {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("says %q (ok %t), want %q", s.toast, s.toastOK, want)
}

// The settings open over the system, a page for each host, and change
// things there.
func TestSettings(t *testing.T) {
	s, f := open(cockpitSys())
	s.click(t, "settings")
	s.redraw()
	if _, ok := s.rect("item:pitot"); ok {
		t.Fatal("the system behind the settings is still clicked")
	}
	s.click(t, "set:plan=independent")
	if s.shownAs("plan", "shared") != "independent" {
		t.Fatal("the choice waits for the cockpit")
	}
	f.wait(t, "set 0/0 plan independent")
	s.redraw()
	s.click(t, "page:systems")
	s.redraw()
	s.click(t, "grid:system|com|GTN#1=3")
	f.wait(t, fmt.Sprintf("set %d/0 system|com|GTN#1 3", PageSystems))

	s.redraw()
	s.click(t, "page:2")
	s.redraw()
	s.click(t, "set:rsg")
	f.wait(t, "set 1/2 rsg 0")

	// an action that loses something asks first
	s.toEnd(-1)
	s.click(t, "set:stop")
	s.redraw()
	shot(t, "settings-confirm", s.img)
	s.click(t, "set:stop:no")
	s.redraw()
	if _, ok := s.rect("set:stop:yes"); ok {
		t.Fatal("still asking after Cancel")
	}
	f.wait(t, "")
	// what the host says, and its refusals
	f.mu.Lock()
	f.said = "Stopping"
	f.mu.Unlock()
	s.click(t, "set:stop")
	s.redraw()
	s.click(t, "set:stop:yes")
	s.toastIs(t, "Stopping", true)
	f.wait(t, "set 1/2 stop ")
	s.toEnd(1)
	f.mu.Lock()
	f.fail = errors.New("fshub: no")
	f.mu.Unlock()
	s.redraw()
	s.click(t, "set:bezel:gi275pfd")
	s.toastIs(t, "no", false)
	if s.shownAs("bezel:gi275pfd", "1") != "1" {
		t.Fatal("a refused tick stays changed")
	}
	f.wait(t, "set 1/2 bezel:gi275pfd 0")
	f.mu.Lock()
	f.fail = nil
	f.mu.Unlock()
	s.redraw()
	s.click(t, "set:ontop:gma340")
	f.wait(t, "set 1/2 ontop:gma340 1")
	if _, ok := s.rect("set:"); ok {
		t.Fatal("a box for a bezel the panel does not have")
	}

	// the host leaves: its page goes too
	f.mu.Lock()
	f.sys.Hosts = f.sys.Hosts[:1]
	f.mu.Unlock()
	s.drawn = time.Time{}
	s.redraw()
	if s.set.page != (Page{}) || !s.set.open {
		t.Fatalf("the page is %+v", s.set.page)
	}
	if !s.KeyPress("Escape") || s.set.open {
		t.Fatal("Escape did not close the settings")
	}
}

// A pick shows its options only while it is open, and closes on a choice.
func TestSettingsPick(t *testing.T) {
	s, f := open(cockpitSys())
	s.openSettings(Page{PageHost, 2})
	s.redraw()
	if _, ok := s.rect("set:do.hdg"); ok {
		t.Fatal("the controls show before their list is opened")
	}
	s.click(t, "set:controls")
	s.toEnd(-1)
	if _, ok := s.rect("set:do.hdg=nav mode"); ok {
		t.Fatal("the options show before it is opened")
	}
	s.click(t, "set:do.hdg")
	s.toEnd(-1)
	shot(t, "settings-pick", s.img)
	if _, ok := s.rect("set:do.nav=nav mode"); ok {
		t.Fatal("another pick opened too")
	}
	s.click(t, "set:do.hdg=nav mode")
	f.wait(t, "set 1/2 do.hdg nav mode")
	s.redraw()
	if _, ok := s.rect("set:do.hdg=nav mode"); ok {
		t.Fatal("still open after a choice")
	}
	s.toEnd(-1)
	s.click(t, "set:controls")
	s.redraw()
	if _, ok := s.rect("set:do.hdg"); ok {
		t.Fatal("the list did not close")
	}
}

// A host's own panels open its settings.
func TestSettingsFromDialog(t *testing.T) {
	s, f := open(cockpitSys())
	f.mu.Lock()
	f.none = true
	f.mu.Unlock()
	s.click(t, "host:3")
	s.redraw()
	s.click(t, "host-settings")
	s.redraw()
	if s.set.page != (Page{PageHost, 3}) || s.dialog != 0 {
		t.Fatalf("page %+v, dialog %d", s.set.page, s.dialog)
	}
	shot(t, "settings-old", s.img)
	s.click(t, "done")
	if s.set.open {
		t.Fatal("Done did not close the settings")
	}
}

// Every page at the smallest and the usual size: nothing that is clicked
// runs off the side, and the end can be reached.
func TestSettingsFit(t *testing.T) {
	for _, size := range [][2]int{{800, 480}, {1024, 768}, {1920, 1080}} {
		for name, p := range map[string]Page{"home": {}, "systems": {Kind: PageSystems}, "simulator": {Kind: PageSimulator}, "data": {Kind: PageData}, "services": {Kind: PageServices}, "host": {PageHost, 2}, "status": {Kind: PageStatus}} {
			s, _ := open(cockpitSys())
			s.openSettings(p)
			s.DrawFlex(size[0], size[1], 1)
			shot(t, fmt.Sprintf("settings-%s-%d", name, size[0]), s.img)
			for _, h := range s.hits {
				if h.r.Max.X > size[0]-16 {
					t.Errorf("%v %s: %s runs off the side: %v", size, name, h.id, h.r)
				}
			}
			for i := 0; i < 100; i++ {
				s.Wheel(size[0]-100, 300, -1, false)
			}
			s.DrawFlex(size[0], size[1], 1)
			if name == "host" {
				if r, ok := s.rect("set:stop"); !ok || r.Dy() != 30 {
					t.Errorf("%v: the last setting can't be reached: %v %t", size, r, ok)
				}
			}
		}
	}
}

// The Data page has a switch for each kind of data and each source. One that
// is off with its kind can still be set.
func TestSettingsData(t *testing.T) {
	s, f := open(cockpitSys())
	s.click(t, "settings")
	s.redraw()
	s.click(t, "page:data")
	s.redraw()
	s.click(t, "set:data:airports")
	f.wait(t, fmt.Sprintf("set %d/0 data:airports 0", PageData))
	s.redraw()
	s.click(t, "set:data:airports/ourairports:get") // the button, not the switch under it
	f.wait(t, fmt.Sprintf("set %d/0 get 1", PageData))
	s.redraw()
	s.click(t, "set:data:airports/simulator")
	f.wait(t, fmt.Sprintf("set %d/0 data:airports/simulator 0", PageData))
	s.redraw()
	for i := 0; i < 100; i++ {
		s.Wheel(500, 500, -1, false)
	}
	s.redraw()
	s.click(t, "set:data:terrain/aws")
	f.wait(t, fmt.Sprintf("set %d/0 data:terrain/aws 0", PageData))
	s.toEnd(-1)
	shot(t, "settings-terrain", s.img)
	s.click(t, "set:terrain:download")
	f.wait(t, fmt.Sprintf("set %d/0 terrain:download 0", PageData))
	if s.shownAs("terrain:download", "1") != "0" {
		t.Fatal("the switch waits for the cockpit")
	}
	was := s.set.scrollM
	s.redraw()
	s.click(t, "credits:data:terrain")
	s.redraw()
	if _, ok := s.rect("credits:data:terrain"); ok || s.set.scrollM == was {
		t.Fatal("the credits are not all shown")
	}
}

// Many hosts scroll in the page list, apart from the page.
func TestSettingsPageListScrolls(t *testing.T) {
	sys := cockpitSys()
	for i := 4; i < 30; i++ {
		sys.Hosts = append(sys.Hosts, mkHost(uint64(i), fmt.Sprintf("pi-%d", i)))
	}
	s, _ := open(sys)
	s.openSettings(Page{PageHost, 2})
	s.redraw()
	for i := 0; i < 100; i++ {
		s.Wheel(50, 300, -1, false)
	}
	s.redraw()
	if _, ok := s.rect("page:1d"); !ok {
		t.Fatal("the last host can't be reached")
	}
	if s.set.scroll != 0 {
		t.Fatal("the page scrolled with the list")
	}
}

func TestWrap(t *testing.T) {
	const w = 120
	lines := wrap("a few words that take more than one line\nand a new one "+strings.Repeat("x", 80), gfx.UISmall, w)
	if len(lines) < 4 {
		t.Fatalf("lines %q", lines)
	}
	for _, l := range lines {
		if gfx.TextW(l, gfx.UISmall) > w {
			t.Errorf("%q is too wide", l)
		}
	}
	if wrap("", gfx.UISmall, w) != nil {
		t.Error("lines from nothing")
	}
}
