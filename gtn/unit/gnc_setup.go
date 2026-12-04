package unit

import (
	"fmt"
	"image"
	"strings"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- GNC 355 System Setup (PG 2-24 to 2-27, 2-50 to 2-56) ----
//
// The GNC's Setup is one page in three panes, changed with the inner knob or
// a swipe (trainer): CDI scale and the runway criteria; date and time; the
// COM radio. The settings are the GTN's (u.setup, u.Nav.CDIScale) plus the
// COM's.

const gncSetupPanes = 3

type gncSetupPage struct {
	pane  int
	swipe int
}

func (p *gncSetupPage) title() string { return "Sys Setup" }

func (p *gncSetupPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *gncSetupPage) knob(u *Unit, k Knob, n int) {
	p.pane = clamp(p.pane+n, 0, gncSetupPanes-1)
}

func (p *gncSetupPage) drag(u *Unit, x, y, dx, dy int) {
	p.swipe += dx
	if p.swipe <= -60 {
		p.swipe, p.pane = 0, min(p.pane+1, gncSetupPanes-1)
	} else if p.swipe >= 60 {
		p.swipe, p.pane = 0, max(p.pane-1, 0)
	}
}

// geometry (trainer, scaled)
var (
	gsTop   = image.Rect(196, 8, 356, 60) // the single key at the top of a pane
	gsRow   = [3]image.Rectangle{image.Rect(80, 96, 204, 152), image.Rect(212, 96, 337, 152), image.Rect(345, 96, 470, 152)}
	gsGroup = image.Rect(74, 80, 476, 158)
)

// group draws a captioned frame around a pane's keys.
func group(c *gfx.Canvas, r image.Rectangle, caption string) {
	c.RoundRect(r, 4, 1, keyRim)
	w := gfx.TextW(caption, gfx.Label)
	c.Fill(image.Rect(r.Min.X+8, r.Min.Y-7, r.Min.X+14+w, r.Min.Y+7), black)
	c.Text(r.Min.X+11, r.Min.Y-8, caption, label, gfx.Label)
}

func (p *gncSetupPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	s := &u.setup
	switch p.pane {
	case 0:
		cur, name := 0, u.Nav.CDIScale.String()
		for i, sc := range cdiChoices {
			if sc == u.Nav.CDIScale {
				cur, name = i, cdiNames[i]
			}
		}
		// a scale shared from a GNS (5.0 NM) shows as it is
		u.valueKey(c, gsTop, "CDI Scale", name, "", true, func() {
			u.push(&choicePage{heading: "CDI Scale", choices: cdiNames, sel: cur, set: func(i int) {
				u.Nav.CDIScale = cdiChoices[i]
				u.sol = u.Nav.Update(u.state)
			}})
		})
		group(c, gsGroup, "Runway Criteria (NRST / TER Alerts)")
		changed := func() { u.nearestAt = time.Time{} }
		u.valueKey(c, gsRow[0], "Runway SRFC", surfaceNames[s.rwySurface], "", true, func() {
			u.push(&choicePage{heading: "Runway Surface", choices: surfaceNames[:], sel: s.rwySurface,
				set: func(i int) { s.rwySurface = i; changed() }})
		})
		u.valueKey(c, gsRow[1], "MIN Runway", fmt.Sprintf("%d", s.minRwyFt), "FT", true, func() {
			u.push(newNumPage("Minimum Runway Length", "FT", "", 5, fmt.Sprintf("%d", s.minRwyFt), func(d string, _ bool) {
				s.minRwyFt = atoi(d)
				changed()
			}))
		})
		u.toggleKey(c, gsRow[2], "Include User\nAirports", s.userApts, true, func() { s.userApts = !s.userApts; changed() })
	case 1:
		group(c, image.Rect(74, 30, 476, 150), "Date / Time:")
		now := u.now().UTC()
		lt := u.localTime(now)
		_, suffix := u.clock(now)
		clockText := lt.Format("15:04:05")
		if s.timeFormat == timeLocal12 {
			clockText = lt.Format("3:04:05")
		}
		c.Text(84, 62, fmtDate(lt), white, gfx.Body)
		drawValueUnit(c, 84, 88, clockText, suffix, white, gfx.Body, 0)
		u.valueKey(c, image.Rect(222, 44, 342, 140), "Local Offset", fmtOffset(s.localOffset), "", true, func() {
			np := newNumPage("Local Offset", "", "##:##", 0, fmtOffset(s.localOffset), func(d string, neg bool) {
				off := parseHMS(d)
				if off > 14*time.Hour {
					return
				}
				if neg {
					off = -off
				}
				s.localOffset = off
			})
			np.signed, np.neg = true, s.localOffset < 0
			u.push(np)
		})
		u.valueKey(c, image.Rect(350, 44, 470, 140), "Time Format", strings.Replace(timeFormatNames[s.timeFormat], " hour", "", 1), "", true, func() {
			u.push(&choicePage{heading: "Time Format", choices: timeFormatNames[:], sel: s.timeFormat,
				set: func(i int) { s.timeFormat = i }})
		})
	case 2:
		g := &u.com
		// PG 2-25: the GNC 355A's channel spacing; fshub offers it on every unit
		sp := "25.0 kHz"
		if g.spacing833 {
			sp = "8.33 kHz"
		}
		u.valueKey(c, image.Rect(96, 8, 256, 60), "Channel Spacing", sp, "", true, func() { g.spacing833 = !g.spacing833 })
		u.toggleKey(c, image.Rect(266, 8, 456, 60), "Reverse Frequency\nLookup", g.lookup, true, func() { g.lookup = !g.lookup })
		group(c, gsGroup, "Sidetone Volume:")
		u.toggleKey(c, image.Rect(90, 96, 270, 152), "Link to COM VOL", g.sideLink, true, func() { g.sideLink = !g.sideLink })
		u.valueKey(c, image.Rect(280, 96, 460, 152), "Offset", fmt.Sprintf("%d%%", g.sideOffset), "", true, func() {
			np := newNumPage("Sidetone Offset", "%", "", 2, fmt.Sprintf("%d", abs(g.sideOffset)), func(d string, neg bool) {
				v := min(atoi(d), 10) // PG 2-27: +/-10%
				if neg {
					v = -v
				}
				g.sideOffset = v
			})
			np.signed, np.neg = true, g.sideOffset < 0
			u.push(np)
		})
	}
	// pane dots
	for i := 0; i < gncSetupPanes; i++ {
		col := dim
		if i == p.pane {
			col = cyan
		}
		c.Disc(r.Min.X+r.Dx()/2-10+i*10, r.Max.Y-6, 2, col)
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// ---- Page Shortcuts (PG 2-56) ----

// shortcutChoices are the pages a locator slot can hold, with their
// locator labels.
var shortcutChoices = []struct{ name, label string }{
	{"Traffic", "TRFC"}, {"Terrain", "TERR"}, {"Weather", "WX"}, {"Nearest Airport", "NRST"}, {"Flight Plan", "FPL"},
}

func shortcutName(label string) string {
	for _, s := range shortcutChoices {
		if s.label == label {
			return s.name
		}
	}
	return label
}

type shortcutsPage struct{}

func (p *shortcutsPage) title() string        { return "Shortcuts" }
func (p *shortcutsPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *shortcutsPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	// slot 1 is the Map, not changeable (PG 2-56)
	s1 := image.Rect(80, 8, 200, 70)
	c.TextC(s1.Min.X+s1.Dx()/2, s1.Min.Y+5, "Knob Slot 1", label, gfx.Body)
	c.TextC(s1.Min.X+s1.Dx()/2, s1.Min.Y+32, "Map", white, gfx.Ident)
	for k := 1; k <= 2; k++ {
		kr := image.Rect(210+(k-1)*134, 8, 334+(k-1)*134, 70)
		k := k
		u.valueKey(c, kr, fmt.Sprintf("Knob Slot %d", k+1), strings.Replace(shortcutName(u.gnc.shortcuts[k]), "Airport", "APT", 1), "", true, func() {
			var names []string
			sel := 0
			for i, s := range shortcutChoices {
				names = append(names, s.name)
				if s.label == u.gnc.shortcuts[k] {
					sel = i
				}
			}
			u.push(&choicePage{heading: fmt.Sprintf("Knob Slot %d", k+1), choices: names, sel: sel,
				set: func(i int) { u.gnc.shortcuts[k] = shortcutChoices[i].label }})
		})
	}
	u.drawKey(c, image.Rect(210, 90, 334, 160), &softKey{label: "Restore\nDefaults", fn: func() {
		u.gnc.shortcuts = defaultShortcuts // PG 2-56: Terrain and Nearest Airport
	}})
}

// defaultShortcuts is the page locator's default (PG 2-56).
var defaultShortcuts = [3]string{"MAP", "TERR", "NRST"}

// ---- reverse frequency look-up (PG 2-26) ----

// comLookup names the nearest facility using frequency khz: its identifier
// and type ("YSBK TWR"), "+" when it has more than one type there. Only the
// nearest airports are searched, as on the unit.
func (u *Unit) comLookup(khz int) string {
	if !u.com.lookup || khz <= 0 || !u.state.Valid {
		return ""
	}
	for _, n := range u.nearest[navdb.Airport] {
		var types []string
		for _, f := range n.W.Freqs {
			if int(f.MHz*1000+0.5) == khz {
				types = append(types, strings.ToUpper(f.Type))
			}
		}
		switch len(types) {
		case 0:
			continue
		case 1:
			return n.W.Ident + " " + types[0]
		default:
			return n.W.Ident + " " + types[0] + "+"
		}
	}
	return ""
}

// ---- Direct-To OBS key (PG 3-35) ----

// obsKey is the OBS key the GNC shows on the Direct-To page: it starts OBS
// mode and asks for the course, or ends it; at a suspended leg it reads
// UNSUSP and releases the suspension.
func (u *Unit) obsKey() *softKey {
	on, crs := u.Nav.OBS()
	lbl := "OBS"
	if u.sol.OBSAnnun == "SUSP" {
		lbl = "UNSUSP"
	}
	return &softKey{label: lbl, disabled: !u.sol.Active, fn: func() {
		u.Nav.PressOBS()
		u.sol = u.Nav.Update(u.state)
		if now, _ := u.Nav.OBS(); now && !on {
			_, crs = u.Nav.OBS()
			u.push(newNumPage("OBS Course", "°", "", 3, geo.FormatBearing(crs), func(d string, _ bool) {
				u.Nav.SetOBSCourse(float64(atoi(d) % 360))
				u.sol = u.Nav.Update(u.state)
			}))
		}
	}}
}

// SetExternalOBS feeds the course set on an external HSI or CDI. It takes
// effect only in OBS mode (PG 3-35: "or with an external OBS selector").
func (u *Unit) SetExternalOBS(courseMag float64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if on, _ := u.Nav.OBS(); on {
		u.Nav.SetOBSCourse(courseMag)
	}
}
