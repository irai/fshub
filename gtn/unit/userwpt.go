package unit

import (
	"fmt"
	"image"
	"strings"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// ---- user waypoints (guide 7.7, 7.8) ----
//
// Created from the map (touch open map, then Create Wpt) at the cursor; named
// USR000, USR001... until renamed. They are kept with the flight plan
// catalog file and appear in Waypoint Info > User WPT and Nearest > User
// WPT; the User WPT page can delete them.

// drawnWpt is a waypoint symbol drawn on the map, for touches.
type drawnWpt struct {
	w  *navdb.Waypoint
	pt image.Point
}

// nextUserName is the first free "USRnnn", from USR000 (PG 7.8).
func (u *Unit) nextUserName() string { return nav.NextUserIdent(u.DB, 0) }

// addUserWpt adds a user waypoint to the database and the saved file.
func (u *Unit) addUserWpt(name string, pos geo.LatLon) *navdb.Waypoint {
	w := u.userWpts.Add(u.DB, name, pos)
	u.nearestAt = u.nearestAt.AddDate(-1, 0, 0) // refresh the nearest lists
	u.saveCatalog()
	return w
}

// deleteUserWpt removes a user waypoint; one in the active plan is refused
// with a message (PG 7.7.4).
func (u *Unit) deleteUserWpt(w *navdb.Waypoint) bool {
	if err := u.userWpts.Delete(u.DB, w, u.Nav.Plan()); err != nil {
		u.msgs = append(u.msgs, "Waypoint in use: "+w.Ident)
		return false
	}
	delete(u.wptSel, navdb.User)
	u.nearestAt = u.nearestAt.AddDate(-1, 0, 0)
	u.saveCatalog()
	return true
}

// ---- Create User Waypoint ----

type userWptPage struct {
	name string
	pos  geo.LatLon
}

func newUserWptPage(u *Unit, pos geo.LatLon) *userWptPage {
	return &userWptPage{name: u.nextUserName(), pos: pos}
}

func (p *userWptPage) title() string { return "Create User Waypoint" }

func (p *userWptPage) keys(u *Unit) frameKeys {
	return frameKeys{
		back: &softKey{label: "Cancel", icon: iconCancel, fn: u.back},
		right: []*softKey{{label: "Create", fn: func() {
			if u.userWpts.Len() >= nav.MaxUserWaypoints {
				u.msgs = append(u.msgs, "User waypoint memory full")
				return
			}
			if ws := u.DB.FindKind(p.name, navdb.User, geo.LatLon{}); len(ws) > 0 {
				u.msgs = append(u.msgs, "User waypoint "+p.name+" already exists")
				return
			}
			w := u.addUserWpt(p.name, p.pos)
			u.back()
			u.push(u.wptInfoPage(w))
		}}},
	}
}

func (p *userWptPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconUser, "Create User Waypoint")
	u.valueKey(c, image.Rect(r.Min.X+20, r.Min.Y+40, r.Min.X+200, r.Min.Y+104), "Name", p.name, "", true, func() {
		u.push(newTextKeypad(p.name, identMax, func(s string) {
			p.name = strings.ToUpper(strings.ReplaceAll(s, " ", ""))
		}))
	})
	x := r.Min.X + 300
	c.TextC(x, r.Min.Y+44, "Position", label, gfx.Body)
	c.TextC(x, r.Min.Y+68, geo.FormatLat(p.pos.Lat), white, gfx.Ident)
	c.TextC(x, r.Min.Y+94, geo.FormatLon(p.pos.Lon), white, gfx.Ident)
	if u.state.Valid {
		d := geo.Distance(u.state.Pos, p.pos)
		brg := geo.Bearing(u.state.Pos, p.pos) - u.state.MagVar
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+140, fmt.Sprintf("%s%s %s %s from present position", u.fmtAngle(brg+u.state.MagVar, u.state.MagVar), u.angleU(), u.fmtDist(d), u.distU()), label, gfx.Body)
	}
}
