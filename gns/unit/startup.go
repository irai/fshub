package unit

import (
	"image"
	"time"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// Power-up sequence observed on the trainer (and in the quick reference):
// a database confirmation page acknowledged with ENT, then the instrument
// panel self-test page, acknowledged with ENT on "OK?", then the Map page.
// The trainer first shows the land, terrain and obstacle database pages
// while it tests itself; fshub has no such databases and leaves them out.
// The database page names fshub's navigation data and its AIRAC cycle
// (navdb.Version) where the trainer names the Jeppesen database.
const (
	startupDone = iota
	startupDatabase
	startupSelfTest
)

// PowerOn starts the power-up sequence. New units start already running
// (useful for tests); the runner calls PowerOn.
func (u *Unit) PowerOn() {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.startup = startupDatabase
	u.showDefaultNav()
	u.pageIdx[GroupNAV] = 1
}

// Starting reports whether the power-up pages are showing.
func (u *Unit) Starting() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.startup != startupDone
}

// startupKey handles keys during power-up; only ENT advances.
func (u *Unit) startupKey(k Key) {
	if k != KeyENT {
		return
	}
	switch u.startup {
	case startupDatabase:
		u.startup = startupSelfTest
	case startupSelfTest:
		u.startup = startupDone
	}
}

func (u *Unit) drawStartup(c *gfx.Canvas) {
	r := image.Rect(0, 0, ScreenW, ScreenH)
	c.Fill(r, gfx.Blue)
	cx := ScreenW / 2
	switch u.startup {
	case startupDatabase:
		// the trainer's Database Confirmation page: the database's name,
		// its provider, then Cycle, Effective and Expires for the pilot to
		// check (500W PG "Powering up"; trainer). The trainer marks an
		// expired database no other way, and neither does fshub.
		v := u.DB.Version().At(time.Now())
		y := 22
		c.TextC(cx, y, "Worldwide", gfx.White, 1)
		y += gfx.CharH + 4
		c.TextC(cx, y, "Aviation Database", gfx.White, 1)
		y += 2*gfx.CharH + 2
		c.TextC(cx, y, v.Region+" navigation data", gfx.Cyan, 1)
		y += 3 * gfx.CharH
		c.TextC(cx, y, "Cycle "+v.Cycle.String(), gfx.Cyan, 1)
		y += 2 * gfx.CharH
		for _, row := range [][2]string{
			{"Effective", navdb.FormatDBDate(v.Cycle.Effective())},
			{"Expires", navdb.FormatDBDate(v.Cycle.Expires())},
		} {
			c.Text(cx-75, y, row[0], gfx.Cyan, 1)
			c.Text(cx+5, y, row[1], gfx.White, 1)
			y += gfx.CharH + 6
		}
		c.TextInv(ScreenW-40, ScreenH-24, "OK?", gfx.White, 1)
	case startupSelfTest:
		c.TextC(cx, 4, "INSTRUMENT PANEL SELF-TEST", gfx.White, 1)
		rows := [][2]string{
			{"LCDI", "Half Left"}, {"LFLG", "Out of View"}, {"VCDI", "Half Up"},
			{"VFLG", "Out of View"}, {"TO/FRM", "To"}, {"ANNUN", "On"},
			{"RMI", "135°"}, {"OBS", "000°"}, {"DTK", "150°"},
		}
		y := 22
		for _, row := range rows {
			c.Text(10, y, row[0], gfx.Cyan, 1)
			c.Text(70, y, row[1], gfx.Green, 1)
			y += gfx.CharH + 2
		}
		c.Text(190, 40, "Compare with", gfx.White, 1)
		c.Text(190, 40+gfx.CharH, "panel CDI/HSI", gfx.White, 1)
		c.TextInv(ScreenW-40, ScreenH-24, "OK?", gfx.White, 1)
	}
}
