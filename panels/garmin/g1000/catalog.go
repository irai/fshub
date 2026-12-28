package g1000

import (
	"encoding/json"
	"image"
	"os"
	"strconv"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/panels/garmin/efis"
)

// catalogSize is the number of stored flight plans (PG 5.6: up to 99).
const catalogSize = 99

// savedCatalog is the stored flight plans file: each plan's waypoints by
// ident, kind and position (nav.SharedWaypoint), so they are found again
// in whatever database is loaded. Procedures are not stored: they are
// loaded again from the database (PG 5.6 stores them, see README).
type savedCatalog struct {
	Plans    [][]nav.SharedWaypoint `json:"plans"`
	Comments []string               `json:"comments,omitempty"`
}

// LoadCatalog implements navpanel.Unit: it reads the stored flight plans
// from path and remembers path for saving. A missing file is not an
// error.
func (u *Unit) LoadCatalog(path string) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.catalogPath = path
	u.catalog = make([]*nav.FlightPlan, catalogSize)
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var sc savedCatalog
	if err := json.Unmarshal(b, &sc); err != nil {
		return err
	}
	for i, wps := range sc.Plans {
		if i >= catalogSize || len(wps) == 0 {
			continue
		}
		fp := &nav.FlightPlan{}
		if i < len(sc.Comments) {
			fp.Comment = sc.Comments[i]
		}
		for _, s := range wps {
			fp.Waypoints = append(fp.Waypoints, nav.ResolveWaypoint(u.DB, s))
		}
		u.catalog[i] = fp
	}
	return nil
}

// saveCatalog writes the catalog when a path was set. Called with the
// lock held.
func (u *Unit) saveCatalog() {
	if u.catalogPath == "" {
		return
	}
	sc := savedCatalog{Plans: make([][]nav.SharedWaypoint, catalogSize), Comments: make([]string, catalogSize)}
	for i, fp := range u.catalog {
		if fp != nil {
			sc.Plans[i] = nav.ShareWaypoints(fp.Waypoints)
			sc.Comments[i] = fp.Comment
		}
	}
	if err := nav.WriteJSON(u.catalogPath, sc); err != nil {
		u.addAlert("Unable to save flight plans")
	}
}

// slots makes sure the catalog has its slots. Called with the lock held.
func (u *Unit) slots() {
	if len(u.catalog) != catalogSize {
		c := make([]*nav.FlightPlan, catalogSize)
		copy(c, u.catalog)
		u.catalog = c
	}
}

// storeActive stores the active flight plan in the first empty slot (the
// active flight plan page's menu, "Store Flight Plan", PG 5.6).
func (u *Unit) storeActive() {
	u.slots()
	fp := u.Nav.Plan()
	if fp == nil || len(fp.Waypoints) == 0 {
		return
	}
	for i, s := range u.catalog {
		if s == nil {
			c := fp.WithoutProcedures().WithoutUserLegs()
			u.catalog[i] = c
			u.saveCatalog()
			u.addAlert("Flight plan stored in catalog " + strconv.Itoa(i+1))
			return
		}
	}
	u.addAlert("Flight plan catalog is full")
}

// catalogAction runs a catalog command on the plan under the catalog
// page's cursor: activate, invert (and activate), copy or delete (PG
// 5.6), each after a confirmation.
func (u *Unit) catalogAction(what string) {
	u.slots()
	w := u.pgw[grpFPL][1]
	if w == nil {
		w = &window{kind: winPage}
		u.pgw[grpFPL][1] = w
	}
	i := w.row
	if i < 0 || i >= catalogSize || u.catalog[i] == nil {
		return
	}
	fp := u.catalog[i]
	n := strconv.Itoa(i + 1)
	switch what {
	case "activate":
		u.confirm("", []string{"Activate flight plan " + n + "?"}, func() {
			u.Nav.ActivatePlan(fp.Clone())
		})
	case "invert":
		u.confirm("", []string{"Invert and activate flight plan " + n + "?"}, func() {
			c := fp.Clone()
			c.Invert()
			u.Nav.ActivatePlan(c)
		})
	case "copy":
		for j, s := range u.catalog {
			if s == nil {
				u.catalog[j] = fp.Clone()
				u.saveCatalog()
				return
			}
		}
		u.addAlert("Flight plan catalog is full")
	case "delete":
		u.confirm("", []string{"Delete flight plan " + n + "?"}, func() {
			u.catalog[i] = nil
			u.saveCatalog()
		})
	}
}

// drawCatalog draws the flight plan catalog page (PG 5.6, Figure 5-58).
func (u *Unit) drawCatalog(c *gfx.Canvas, w *window, r image.Rectangle) image.Rectangle {
	u.slots()
	info := image.Rect(r.Min.X+6, r.Min.Y+30, r.Min.X+420, r.Max.Y-50)
	box(c, info, "FLIGHT PLAN LIST")
	x, y := info.Min.X+10, info.Min.Y+26
	lh := gfx.LineH(fBody) + 4
	n := max(1, (info.Max.Y-y-60)/lh)
	if w.row < w.top {
		w.top = w.row
	}
	if w.row >= w.top+n {
		w.top = w.row - n + 1
	}
	used := 0
	for _, fp := range u.catalog {
		if fp != nil {
			used++
		}
	}
	for i := w.top; i < catalogSize && i < w.top+n; i++ {
		s := "____________"
		if fp := u.catalog[i]; fp != nil {
			s = fp.Name()
		}
		c.TextR(x+24, y, strconv.Itoa(i+1), efis.White, fBody)
		field(c, x+40, y, trunc(s, 30), efis.Cyan, fBody, w.cursor && i == w.row)
		y += lh
	}
	c.Text(x, info.Max.Y-gfx.LineH(fSmall)-8, strconv.Itoa(used)+" USED   "+strconv.Itoa(catalogSize-used)+" EMPTY", efis.White, fSmall)
	return info
}
