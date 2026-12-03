package unit

import (
	"fmt"
	"image"
	"image/color"
	"time"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- start-up screens (pilot's guide 1.4) ----
//
// At power up the GTN shows the installed software and databases, then the
// Instrument Panel Self-Test with the fuel settings; Continue on each leads
// to the Home page (PG 1.4.1, 1.4.2, figures 1-10 to 1-12; trainer). The
// trainer's own demo-mode notice before them is not shown.

// startupPage marks the start-up pages: the frame shows no MSG or Back key
// and no annunciations, and HOME and Direct-To do nothing until Continue
// (PG 1.4.1: "Some functions may be unavailable until after the databases
// are verified").
type startupPage interface{ startup() }

// ShowStartup puts the GTN's start-up screens over the Home page, as at
// power up. The GNC 355 has none here.
func (u *Unit) ShowStartup() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.model == GNC355 {
		return
	}
	u.stack = []page{u.home, &startupDBPage{}}
}

// onStartup reports whether a start-up page is shown.
func (u *Unit) onStartup() bool {
	_, ok := u.top().(startupPage)
	return ok
}

// captionBox is a black rounded box with a large caption breaking its top
// edge (trainer start-up screens).
func captionBox(c *gfx.Canvas, r image.Rectangle, caption string, size int) {
	c.FillRound(r, 8, black)
	c.RoundRect(r, 8, 1, keyRim)
	if caption == "" {
		return
	}
	w := gfx.TextW(caption, size)
	h := gfx.LineH(size)
	c.Fill(image.Rect(r.Min.X+10, r.Min.Y-2, r.Min.X+16+w, r.Min.Y+2), black)
	c.Text(r.Min.X+13, r.Min.Y-h/2, caption, label, size)
}

// ---- software and databases (PG figure 1-11) ----

// dbRow is a line of the database list.
type dbRow struct {
	ic         icon
	name, info string
	col        color.RGBA
}

// dbNotAvailable is the line of a database fshub does not have.
const dbNotAvailable = "Not Available"

// navVersion is the navigation database's version as the unit shows it
// now: the cycle its data states, else the cycle in effect today
// (navdb.Version.At).
func (u *Unit) navVersion() navdb.Version { return u.DB.Version().At(u.now()) }

// dbValidity is the start-up line of a database with a cycle: "2409,
// Expires 03-OCT-24" while current, "2409, Expired 03-OCT-24" after and
// "2409, Effective 05-SEP-24" before it takes effect (trainer). A database
// that is not current is amber (PG 1.4.1).
func dbValidity(c navdb.Cycle, now time.Time) (string, color.RGBA) {
	switch c.Status(now) {
	case navdb.CycleExpired:
		return c.String() + ", Expired " + navdb.FormatDBDate(c.Expires()), yellow
	case navdb.CycleNotYet:
		return c.String() + ", Effective " + navdb.FormatDBDate(c.Effective()), yellow
	case navdb.CycleUnknown:
		return "unknown", white // PG 8.7.3
	}
	return c.String() + ", Expires " + navdb.FormatDBDate(c.Expires()), white
}

// cycleColors are the colours of a cycle's Effective and Expires dates on
// the database info pages: amber before the cycle takes effect and after it
// expires, else white (PG 8.7.3).
func cycleColors(c navdb.Cycle, now time.Time) (eff, exp color.RGBA) {
	eff, exp = white, white
	switch c.Status(now) {
	case navdb.CycleNotYet:
		eff = yellow
	case navdb.CycleExpired:
		exp = yellow
	}
	return eff, exp
}

// terrainInfo says what terrain the unit has, in place of a terrain
// database version.
func (u *Unit) terrainInfo() string {
	if u.terrain == nil {
		return "None"
	}
	return "Tiles as you fly"
}

type startupDBPage struct{}

func (p *startupDBPage) startup()      {}
func (p *startupDBPage) title() string { return "Start-Up Databases" }

func (p *startupDBPage) keys(u *Unit) frameKeys {
	return frameKeys{noBack: true, right: []*softKey{{label: "Continue", fn: func() {
		u.stack = []page{u.home, &startupTestPage{}}
	}}}}
}

func (p *startupDBPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, colorRGBA(20, 22, 26))
	sw := image.Rect(r.Min.X+4, 12, r.Max.X-3, 84)
	captionBox(c, sw, "Currently Installed Software", gfx.Ident)
	x := sw.Min.X + 18
	for _, s := range [][2]string{{"SW Version:", "fshub"}, {"GPS Version:", "Simulator"}} {
		c.Text(x, 38, s[0], label, gfx.Body)
		x += gfx.TextW(s[0], gfx.Body) + 8
		c.Text(x, 38, s[1], white, gfx.Body)
		x += gfx.TextW(s[1], gfx.Body) + 24
	}
	db := image.Rect(r.Min.X+4, 108, r.Max.X-3, r.Max.Y-6)
	captionBox(c, db, "Currently Installed Databases", gfx.Ident)
	// the GTN's database lines in the trainer's order. Navigation gives
	// the cycle and its validity, so the pilot learns to check them;
	// procedures and airspace are part of it, as on the GTN. fshub has no
	// basemap, obstacle or SafeTaxi data: their lines say so.
	nav, col := dbValidity(u.navVersion().Cycle, u.now())
	rows := []dbRow{
		{iconAirport, "Navigation", nav, col},
		{iconMap, "Basemap", dbNotAvailable, white},
		{iconNone, "OBST/HOT", dbNotAvailable, white},
		{iconRunway, "SafeTaxi", dbNotAvailable, white},
		{iconTerrain, "Terrain", u.terrainInfo(), white},
	}
	for i, rw := range rows {
		y := db.Min.Y + 14 + i*24
		drawIcon(c, rw.ic, image.Rect(db.Min.X+6, y, db.Min.X+24, y+18), false)
		c.Text(db.Min.X+30, y, rw.name, white, gfx.Body)
		c.Text(db.Min.X+120, y, rw.info, rw.col, gfx.Body)
	}
}

// ---- Instrument Panel Self-Test and fuel (PG figure 1-12) ----

// selfTestRows are the test conditions the trainer lists. fshub shows them
// but does not drive the CDI with them: the instruments belong to the
// simulator.
var selfTestRows = [4][4]string{
	{"LCDI", "Half Left", "TO/FROM", "To"},
	{"LFLG", "Out of View", "ANNUN", "On"},
	{"VCDI", "Half Up", "OBS", "150°"},
	{"VFLG", "Out of View", "DTK", "150°"},
}

type startupTestPage struct{}

func (p *startupTestPage) startup()      {}
func (p *startupTestPage) title() string { return "Instrument Panel Self-Test" }

func (p *startupTestPage) keys(u *Unit) frameKeys {
	return frameKeys{noBack: true, right: []*softKey{{label: "Continue", fn: func() {
		u.stack = []page{u.home}
	}}}}
}

func (p *startupTestPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, colorRGBA(20, 22, 26))
	b := image.Rect(r.Min.X+4, 8, r.Max.X-3, 186)
	captionBox(c, b, "Instrument Panel Self-Test", gfx.Body)
	for i, row := range selfTestRows {
		y := b.Min.Y + 12 + i*23
		c.Text(b.Min.X+32, y, row[0], label, gfx.Body)
		c.Text(b.Min.X+122, y, row[1], white, gfx.Body)
		c.Text(b.Min.X+248, y, row[2], label, gfx.Body)
		c.Text(b.Min.X+336, y, row[3], white, gfx.Body)
	}
	c.HLine(b.Min.X+1, b.Max.X-2, 112, keyRim)
	// fuel on board and fuel flow: the Fuel Planning values (PG 1.4.2 step 3)
	t := &u.trip
	fuel := func(cx int, lbl, unit string, v *float64) {
		kr := image.Rect(cx-90, 114, cx+90, 184)
		c.TextC(cx, 120, lbl, label, gfx.Body)
		drawValueUnit(c, cx, 142, fmt.Sprintf("%.1f", *v), unit, white, gfx.Ident, 1)
		u.hit(kr, func() {
			u.push(newNumPage(lbl, unit, "", 4, fmt.Sprintf("%.0f", *v), func(d string, _ bool) { *v = float64(atoi(d)) }))
		})
	}
	fuel(b.Min.X+110, "Fuel on Board", u.fuelU(), &t.fob)
	fuel(b.Min.X+295, "Fuel Flow", u.fuelFlowU(), &t.ff)
	// the notice under the test (trainer), in fshub's words
	c.Text(r.Min.X+8, 194, "Map and terrain data are for general reference", white, gfx.Body)
	c.Text(r.Min.X+8, 216, "and situational awareness only.", white, gfx.Body)
}
