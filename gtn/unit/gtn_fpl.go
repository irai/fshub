package unit

import (
	"image"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- GTN flight plan pages ----
//
// On the GTN the flight plan's menus are pages of their own, as on the GNC
// but laid out for the taller screen (trainer, PG 4.2, 4.3):
//
//   - Active Flight Plan Menu: Catalog, Preview, Store, Delete, Data
//     Fields, Parallel Track, Invert, VNAV and TEMP COMP;
//   - "<ident> – Waypoint Options": Activate Leg, Insert Before, Insert
//     After, Along Track, Hold at WPT, Load PROC, Load SAR, Waypoint Info
//     and Remove;
//   - Configure Flight Plan Data Fields: the two fields beside ALT;
//   - Flight Plan Preview, and the Flight Plan Catalog with Route Options.
//
// Back from a page opened from the menu returns to the flight plan (trainer).
// Removing, deleting and activating a leg ask first.

// defaultGTNFPLCols are the factory fields beside ALT: DTK over DIS (PG
// 4.2, trainer Restore Defaults).
var defaultGTNFPLCols = [2]fplField{fplDTK, fplDIS}

// gtnFPLFieldList is the Select Field Type list, in the trainer's order.
var gtnFPLFieldList = []struct {
	f    fplField
	long string
}{
	{fplALT, "Altitude Constraint"},
	{fplCUM, "Cumulative Distance"},
	{fplDIS, "Distance"},
	{fplDTK, "Desired Track"},
	{fplESA, "Enroute Safe Altitude"},
	{fplETA, "Est Time of Arrival"},
	{fplETE, "Est Time Enroute"},
	{fplFPA, "Flight Path Angle"},
}

// ---- Active Flight Plan Menu ----

// gtnFPLMenu is the Active Flight Plan Menu (trainer, PG 4.3). For a
// catalog plan being edited, Store, Parallel Track, VNAV and TEMP COMP are
// unavailable.
type gtnFPLMenu struct{ fpl *fplPage }

func (p *gtnFPLMenu) title() string { return "Active Flight Plan Menu" }

func (p *gtnFPLMenu) keys(u *Unit) frameKeys {
	fk := frameKeys{}
	if u.efb.connected && p.fpl.cat == nil {
		// EFB sync (MSFS 2024 bridge): activate the EFB's route
		fk.right = []*softKey{{label: "Activate\nEFB FPL", disabled: u.efb.offer == nil, fn: p.then(u, u.activateEFBOffer)}}
	}
	return fk
}

// Active Flight Plan Menu geometry (trainer, scaled)
var (
	gfmCatalog = image.Rect(76, 31, 166, 128)
	gfmPreview = image.Rect(76, 138, 166, 234)
	gfmStore   = image.Rect(177, 26, 268, 90)
	gfmDelete  = image.Rect(277, 26, 368, 90)
	gfmFields  = image.Rect(377, 26, 469, 90)
	gfmPTK     = image.Rect(224, 101, 315, 165)
	gfmInvert  = image.Rect(324, 101, 415, 165)
	gfmVNAV    = image.Rect(224, 175, 315, 240)
	gfmTemp    = image.Rect(324, 175, 415, 240)
)

// then closes the menu and runs fn: what a menu key opens replaces the
// menu, so Back returns to the flight plan (trainer).
func (p *gtnFPLMenu) then(u *Unit, fn func()) func() {
	return func() {
		u.back()
		fn()
	}
}

func (p *gtnFPLMenu) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	drawTitle(c, r, iconNone, p.title())
	fp := p.fpl.plan(u)
	cat := p.fpl.cat != nil
	n := 0
	if fp != nil {
		n = len(fp.Waypoints)
	}
	u.bigKey(c, gfmCatalog, &softKey{label: "Catalog", icon: iconCatalog, disabled: cat,
		fn: p.then(u, func() { u.push(&catalogPage{sel: -1}) })})
	u.bigKey(c, gfmPreview, &softKey{label: "Preview", icon: iconPreview, disabled: n == 0,
		fn: p.then(u, func() { u.push(newRTEPreview(u, fp, cat)) })})
	// trainer: Store shows the catalog with the plan in it
	u.bigKey(c, gfmStore, &softKey{label: "Store", disabled: n == 0 || cat, fn: p.then(u, func() {
		u.storePlan(fp)
		u.push(&catalogPage{sel: -1})
	})})
	u.bigKey(c, gfmDelete, &softKey{label: "Delete", disabled: n == 0, fn: func() {
		u.push(&gtnConfirm{text: "Delete all waypoints in flight plan?", ok: func() {
			u.back() // the menu
			if cat {
				fp.Waypoints = nil
				u.keepCatalogPlan(fp)
				return
			}
			u.Nav.DeletePlan()
			u.recompute()
			p.fpl.top = 0
		}})
	}})
	u.bigKey(c, gfmFields, &softKey{label: "Data\nFields", fn: p.then(u, func() { u.push(&gtnFPLFields{}) })})
	if u.Nav.ParallelTrack() != 0 && !cat {
		u.bigKey(c, gfmPTK, &softKey{label: "Deactivate\nPTK", fn: p.then(u, func() {
			u.Nav.SetParallelTrack(0)
			u.recompute()
		})})
	} else {
		u.bigKey(c, gfmPTK, &softKey{label: "Parallel\nTrack", disabled: n == 0 || cat, fn: p.then(u, func() { u.push(newPTKPage()) })})
	}
	u.bigKey(c, gfmInvert, &softKey{label: "Invert", disabled: n < 2, fn: func() {
		if cat {
			u.back()
			fp.Invert()
			u.keepCatalogPlan(fp)
			return
		}
		u.push(&gtnConfirm{text: "Invert active flight plan?", ok: func() {
			u.back() // the menu
			u.Nav.InvertPlan()
			u.recompute()
		}})
	}})
	u.bigKey(c, gfmVNAV, &softKey{label: "VNAV", disabled: cat, fn: p.then(u, func() { u.push(&vnavPage{}) })})
	// temperature compensation is not modelled; the key is there, unavailable
	u.bigKey(c, gfmTemp, &softKey{label: "TEMP\nCOMP", disabled: true})
}

// ---- confirmation ----

// gtnConfirm asks for OK in a window over the dimmed page it came from;
// Back is Cancel and returns to that page (trainer Delete, Remove,
// Activate Leg). A leg (from, to) is drawn as "FROM → TO" under the
// question.
type gtnConfirm struct {
	text     string
	from, to string
	hold     bool // from is a hold's length: the hold's symbol in the arrow's place
	ok       func()
}

func (p *gtnConfirm) title() string { return p.text }

// keys: Back is Cancel. The knobs keep their page function (the 635's
// standby stays cyan under the window on the trainer), so OK is touch only.
func (p *gtnConfirm) keys(u *Unit) frameKeys {
	return frameKeys{back: &softKey{label: "Cancel", icon: iconCancel, fn: u.back}}
}

func (p *gtnConfirm) accept(u *Unit) {
	u.back()
	p.ok()
}

// confirmation geometry (trainer, scaled)
var (
	gtnConfirmWin = image.Rect(90, 13, 460, 232)
	gtnConfirmOK  = image.Rect(205, 157, 343, 218)
)

func (p *gtnConfirm) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	if n := len(u.stack); n >= 2 {
		below := u.stack[n-2]
		u.drawBehind(c, r, func() { below.draw(u, c, r) })
	} else {
		c.Fill(r, black)
	}
	wr := gtnConfirmWin
	c.FillRound(wr, 8, black)
	c.RoundRect(wr, 8, 1, keyRim)
	u.block(r)
	cx := wr.Min.X + wr.Dx()/2
	if p.from != "" {
		// "Activate Leg?" at the top, the leg below it
		c.TextC(cx, wr.Min.Y+8, p.text, white, gfx.Ident)
		w := gfx.TextW(p.from, gfx.Ident) + gfx.TextW(p.to, gfx.Ident) + 34
		x, y := cx-w/2, wr.Min.Y+72
		c.Text(x, y, p.from, white, gfx.Ident)
		ax := x + gfx.TextW(p.from, gfx.Ident) + 9
		if p.hold {
			drawHoldIcon(c, ax+7, y+gfx.LineH(gfx.Ident)/2, 20, magenta)
		} else {
			drawArrow(c, ax+6, y+gfx.LineH(gfx.Ident)/2, magenta)
		}
		c.Text(ax+24, y, p.to, white, gfx.Ident)
	} else {
		lines := wrapText(p.text, gfx.Ident, wr.Dx()-20)
		y := wr.Min.Y + 86 - len(lines)*gfx.LineH(gfx.Ident)/2
		for i, l := range lines {
			c.TextC(cx, y+i*gfx.LineH(gfx.Ident), l, white, gfx.Ident)
		}
	}
	u.bigKey(c, gtnConfirmOK, &softKey{label: "OK", fn: func() { p.accept(u) }})
}

// ---- Waypoint Options ----

// gtnWptOptions is a flight plan waypoint's options page (trainer, PG
// 4.2.1). Along Track and Hold at WPT are in userleg.go. Load SAR is not
// modelled: its key is there, unavailable.
type gtnWptOptions struct {
	fpl   *fplPage
	i     int
	ident string // the waypoint, for the title
}

func (p *gtnWptOptions) title() string { return p.ident + " – Waypoint Options" }

func (p *gtnWptOptions) keys(*Unit) frameKeys { return frameKeys{} }

// Waypoint Options geometry (trainer, scaled)
var (
	gwoLegG    = image.Rect(75, 29, 268, 92)
	gwoBeforeG = image.Rect(75, 100, 168, 163)
	gwoAfterG  = image.Rect(175, 100, 268, 163)
	gwoAlongG  = image.Rect(75, 171, 168, 234)
	gwoHoldG   = image.Rect(175, 171, 268, 234)
	gwoProcG   = image.Rect(281, 29, 375, 92)
	gwoSARG    = image.Rect(382, 29, 475, 92)
	gwoInfoG   = image.Rect(281, 100, 475, 163)
	gwoRemoveG = image.Rect(281, 171, 475, 234)
)

func (p *gtnWptOptions) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	f := p.fpl
	fp := f.plan(u)
	if fp == nil || p.i >= len(fp.Waypoints) {
		u.back()
		return
	}
	w, i, cat := fp.Waypoints[p.i], p.i, f.cat != nil
	fillSlate(c, r)
	drawTitle(c, r, iconNone, w.Ident+" – Waypoint Options")
	c.VLine(274, 30, 234, keyRim)
	then := func(fn func()) func() { return func() { u.back(); fn() } }
	insert := func(at int) func() {
		return then(func() { u.push(newKeypad(nil, func(nw *navdb.Waypoint) { f.insert(u, at, nw) })) })
	}
	n, atk, held := len(fp.Waypoints), fp.ATK(w) != nil, fp.HoldAt(i) >= 0
	u.bigKey(c, gwoLegG, &softKey{label: "Activate Leg", disabled: cat || i == 0 || n < 2, fn: func() {
		u.push(&gtnConfirm{text: "Activate Leg?", from: fp.Waypoints[i-1].Ident, to: w.Ident, ok: func() {
			u.back() // the options
			u.Nav.ActivateLeg(i)
			u.recompute()
		}})
	}})
	u.bigKey(c, gwoBeforeG, &softKey{label: "Insert\nBefore", fn: insert(i)})
	u.bigKey(c, gwoAfterG, &softKey{label: "Insert\nAfter", disabled: held, fn: insert(i + 1)})
	u.bigKey(c, gwoAlongG, &softKey{label: "Along\nTrack", disabled: !fp.CanATK(i), fn: func() { f.openATK(u, i, u.back) }})
	hold := "Hold at\nWPT"
	if held {
		hold = "Edit\nHold"
	}
	u.bigKey(c, gwoHoldG, &softKey{label: hold, disabled: !fp.CanHold(i), fn: func() { f.openHold(u, i, u.back) }})
	u.bigKey(c, gwoProcG, &softKey{label: "Load\nPROC", disabled: cat || atk, fn: then(func() { u.push(&procMainPage{}) })})
	u.bigKey(c, gwoSARG, &softKey{label: "Load\nSAR", disabled: true})
	u.bigKey(c, gwoInfoG, &softKey{label: "Waypoint Info", disabled: atk, fn: then(func() { u.push(u.wptInfoPage(w)) })})
	u.bigKey(c, gwoRemoveG, &softKey{label: "Remove", fn: func() {
		u.push(&gtnConfirm{text: "Remove " + w.Ident + "?", ok: func() {
			u.back() // the options
			if cat {
				fp.Remove(i)
				u.keepCatalogPlan(fp)
				return
			}
			u.Nav.RemoveWaypoint(i)
			if len(u.Nav.Plan().Waypoints) == 0 {
				u.Nav.DeletePlan()
			}
			u.recompute()
		}})
	}})
}

// ---- Configure Flight Plan Data Fields ----

// gtnFPLFields chooses the two fields beside ALT; ALT itself is fixed
// (trainer: its key is grey). Each key opens Select Field Type; Restore
// Defaults is in the right column (trainer).
type gtnFPLFields struct{}

func (p *gtnFPLFields) title() string { return "Configure Flight Plan Data Fields" }

func (p *gtnFPLFields) keys(u *Unit) frameKeys {
	return frameKeys{right: []*softKey{{label: "Restore\nDefaults", fn: func() { u.fplCols = defaultGTNFPLCols }}}}
}

// Configure Flight Plan Data Fields geometry (trainer, scaled)
var (
	gffALT  = image.Rect(83, 86, 268, 150)
	gffKeys = [2]image.Rectangle{image.Rect(277, 86, 461, 150), image.Rect(277, 157, 461, 220)}
)

func (p *gtnFPLFields) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	drawTitle(c, r, iconNone, p.title())
	c.HLine(r.Min.X+2, r.Max.X-2, r.Min.Y+30, colorRGBA(50, 56, 64))
	grey := colorRGBA(150, 158, 166)
	c.TextC(gffALT.Min.X+gffALT.Dx()/2, r.Min.Y+40, "ALT", grey, gfx.Ident)
	c.TextC(gffKeys[0].Min.X+gffKeys[0].Dx()/2, r.Min.Y+40, fplFieldNames[u.fplCols[0]]+" / "+fplFieldNames[u.fplCols[1]], grey, gfx.Ident)
	u.valueKey(c, gffALT, "Data Field", "ALT", "", false, nil)
	for k := range u.fplCols {
		k := k
		u.valueKey(c, gffKeys[k], "Data Field", fplFieldNames[u.fplCols[k]], "", true, func() {
			l := &listPage{heading: "Select Field Type", sel: -1}
			for j, it := range gtnFPLFieldList {
				f := it.f
				if f == u.fplCols[k] {
					l.sel = j
				}
				l.items = append(l.items, listItem{text: fplFieldNames[f] + " – " + it.long, fn: func() { u.fplCols[k] = f }})
			}
			l.top = max(0, l.sel-1)
			u.push(l)
		})
	}
}
