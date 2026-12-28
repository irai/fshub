package unit

import (
	"image"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
)

// legPlan is a GTN 635 on the flight plan page with the plan of ids.
func legPlan(t *testing.T, ids ...string) *Unit {
	t.Helper()
	u := newGTN635(t)
	for _, id := range ids {
		u.Nav.InsertWaypoint(len(planIdents(u)), u.DB.Find(id, u.state.Pos)[0])
	}
	u.recompute()
	tapTile(u, 1, 1)
	u.scrollFPLTop()
	return u
}

// scrollFPLTop shows the flight plan's first row.
func (u *Unit) scrollFPLTop() {
	if p, ok := u.top().(*fplPage); ok {
		p.top = 0
	}
}

// row touches the ident key of row k of the flight plan.
func tapRow(u *Unit, k int) { u.Touch(fplRow.Min.X+80, fplRow.Min.Y+k*fplPitch+30) }

func tapR(u *Unit, r image.Rectangle) { u.Touch(centre(r)) }

func wantIdents(t *testing.T, u *Unit, want ...string) {
	t.Helper()
	if got := planIdents(u); !slices.Equal(got, want) {
		t.Fatalf("plan %v, want %v", got, want)
	}
}

// TestAlongTrack: the keypad with its Mode key makes the waypoint; the last
// waypoint only has Before, from 1 NM (PG 4.2.1.4, trainer).
func TestAlongTrack(t *testing.T) {
	u := legPlan(t, "YSBK", "YSCN")
	tapRow(u, 1)
	tapR(u, gwoAlongG)
	wantPage(t, u, "Along Track Offset")
	np := u.top().(*numPage)
	if s, _ := np.text(); !np.neg || np.mode.fn != nil || s != "1" {
		t.Fatalf("opens with %q, negative %v, mode live %v", s, np.neg, np.mode.fn != nil)
	}
	shot(t, u, "atk-open")
	typeNum(u, "05")
	if s, _ := np.text(); s != "005" {
		t.Fatalf("typing shows %q", s)
	}
	shot(t, u, "atk-typed")
	u.Press(KeyPush)
	wantPage(t, u, "Active Flight Plan")
	wantIdents(t, u, "YSBK", "YSCN -5", "YSCN")
	u.scrollFPLTop()
	shot(t, u, "atk-plan")

	// its options: no waypoint info, no offset of an offset
	tapRow(u, 1)
	shot(t, u, "atk-options")
	for _, r := range []image.Rectangle{gwoAlongG, gwoInfoG, gwoProcG} {
		page := u.Page()
		tapR(u, r)
		wantPage(t, u, page)
	}
	tapR(u, gwoRemoveG)
	wantPage(t, u, "Remove YSCN -5?")
	tapR(u, gtnConfirmOK)
	wantIdents(t, u, "YSBK", "YSCN")
}

// TestAlongTrackErrors: an offset past the leg and one that is there already
// are refused, each with its window (trainer).
func TestAlongTrackErrors(t *testing.T) {
	u := legPlan(t, "YSBK", "YSCN")
	enter := func(digits string) {
		u.scrollFPLTop()
		tapRow(u, len(planIdents(u))-1)
		tapR(u, gwoAlongG)
		typeNum(u, digits)
		u.Press(KeyPush)
	}
	enter("199")
	wantPage(t, u, "INVALID ENTRY")
	if p := u.top().(*noticePage); !strings.HasPrefix(p.text, "Value must be between 1 and ") {
		t.Fatalf("text %q", p.text)
	}
	shot(t, u, "atk-invalid")
	tapR(u, gtnConfirmOK)
	wantPage(t, u, "Along Track Offset") // the entry stays
	u.Touch(centre(slotBack))
	u.Press(KeyHome)
	tapTile(u, 1, 1)
	enter("5")
	enter("5")
	wantPage(t, u, "Could not create ATK WPT")
	shot(t, u, "atk-duplicate")
	tapR(u, gtnConfirmOK)
	if len(planIdents(u)) != 3 {
		t.Fatalf("plan %v", planIdents(u))
	}
}

// TestAlongTrackMode: between two legs Mode is live and starts at 0 NM.
func TestAlongTrackMode(t *testing.T) {
	u := legPlan(t, "YSBK", "YSCN", "YWOL")
	tapRow(u, 1)
	tapR(u, gwoAlongG)
	np := u.top().(*numPage)
	if s, _ := np.text(); s != "0" || np.neg {
		t.Fatalf("opens with %q, before %v", s, np.neg)
	}
	tapR(u, npGTN.top) // Mode: Before
	shot(t, u, "atk-mode")
	typeNum(u, "4")
	u.Press(KeyPush)
	wantIdents(t, u, "YSBK", "YSCN -4", "YSCN", "YWOL")
	u.scrollFPLTop()
	tapRow(u, 2)
	tapR(u, gwoAlongG)
	if !u.top().(*numPage).neg {
		t.Fatal("Mode is not remembered")
	}
	tapR(u, npGTN.top) // After
	typeNum(u, "3")
	u.Press(KeyPush)
	wantIdents(t, u, "YSBK", "YSCN -4", "YSCN", "YSCN +3", "YWOL")
}

// addHold puts a hold at the waypoint in row k by the page.
func addHold(t *testing.T, u *Unit, k int) {
	t.Helper()
	tapRow(u, k)
	tapR(u, gwoHoldG)
	wantPage(t, u, "Hold At Waypoint")
	tapR(u, rightKeys)
}

// TestHoldAtWaypointPage: the defaults, each key, and Load Hold (PG 4.2.3,
// trainer).
func TestHoldAtWaypointPage(t *testing.T) {
	u := legPlan(t, "YSBK", "YSCN")
	fakeClock(u, time.Date(2026, 12, 29, 21, 40, 20, 0, time.UTC))
	tapRow(u, 1)
	shot(t, u, "hold-options-before")
	tapR(u, gwoHoldG)
	wantPage(t, u, "Hold At Waypoint")
	p := u.top().(*holdPage)
	ws := u.Nav.Plan().Waypoints
	if want := geo.Bearing(ws[0].Pos, ws[1].Pos); math.Abs(geo.Norm180(p.course-want)) > 0.5 {
		t.Fatalf("course %.1f, want the arrival's %.1f", p.course, want)
	}
	if p.outbound || p.left || p.byDist || p.legTime != time.Minute || p.efc.Format("15:04") != "22:10" {
		t.Fatalf("defaults %+v", p)
	}
	shot(t, u, "hold-page")
	tapR(u, holdGTN.keys[2])
	tapR(u, holdGTN.keys[1])
	if !p.left || !p.outbound {
		t.Fatal("Turn and Direction do not toggle")
	}
	tapR(u, holdGTN.keys[1])
	tapR(u, holdGTN.keys[0])
	wantPage(t, u, "Course Angle")
	if u.hintShown() != "Angle Entry / Psh Enter" {
		t.Fatalf("hint %q", u.hintShown())
	}
	typeNum(u, "060")
	u.Press(KeyPush)
	if got := u.fmtAngle(p.course, magVar(u, ws[1])); got != "060" {
		t.Fatalf("course shows %q", got)
	}
	tapR(u, holdGTN.keys[4])
	wantPage(t, u, "Leg Time (MM:SS)")
	typeNum(u, "0130")
	u.Press(KeyPush)
	if p.legTime != 90*time.Second {
		t.Fatalf("leg time %v", p.legTime)
	}
	tapR(u, holdGTN.keys[5])
	wantPage(t, u, "Expect Further Clearance")
	shot(t, u, "hold-efc")
	typeNum(u, "2561")
	u.Press(KeyPush)
	wantPage(t, u, "INVALID ENTRY")
	tapR(u, gtnConfirmOK)
	typeNum(u, "") // the entry stays
	u.Touch(centre(slotBack))
	if u.Page() != "Hold At Waypoint" {
		u.back()
	}
	tapR(u, holdGTN.keys[3])
	tapR(u, holdGTN.keys[4])
	wantPage(t, u, "Leg Distance")
	typeNum(u, "5")
	tapR(u, image.Rect(100, 20, 120, 50)) // the decimal point
	typeNum(u, "5")
	shot(t, u, "hold-distance")
	u.Press(KeyPush)
	if p.legNM != 5.5 {
		t.Fatalf("leg distance %v", p.legNM)
	}
	tapR(u, holdGTN.preview)
	wantPage(t, u, "Hold Preview")
	shot(t, u, "hold-preview")
	tapR(u, rightKeys) // Load Hold
	wantPage(t, u, "Active Flight Plan")
	wantIdents(t, u, "YSBK", "YSCN", "YSCN")
	h := u.Nav.Plan().Leg(u.Nav.Plan().Waypoints[2]).UserHold()
	if h.DistNM != 5.5 || !h.Left || h.EFC.Format("15:04") != "22:10" {
		t.Fatalf("hold %+v", h)
	}
	u.scrollFPLTop()
	shot(t, u, "hold-plan")

	// the waypoint now has Edit Hold, with the values set
	tapRow(u, 1)
	shot(t, u, "hold-options-after")
	page := u.Page()
	tapR(u, gwoAfterG)
	wantPage(t, u, page) // Insert After is grey
	tapR(u, gwoHoldG)
	if p := u.top().(*holdPage); !p.byDist || p.legNM != 5.5 || !p.left {
		t.Fatalf("Edit Hold shows %+v", p)
	}
}

// TestHoldOptions: a hold's row opens Hold Options (trainer).
func TestHoldOptions(t *testing.T) {
	u := legPlan(t, "YSBK", "YSCN", "YWOL")
	addHold(t, u, 1)
	u.scrollFPLTop()
	tapRow(u, 2)
	wantPage(t, u, "Hold Options")
	shot(t, u, "hold-rowoptions")
	tapR(u, hoExit) // not holding: grey
	wantPage(t, u, "Hold Options")
	tapR(u, hoActivate)
	wantPage(t, u, "Activate Leg?")
	shot(t, u, "hold-activate")
	tapR(u, gtnConfirmOK)
	if u.Nav.ActiveIndex() != 2 {
		t.Fatalf("active %d, want the hold", u.Nav.ActiveIndex())
	}
	u.scrollFPLTop()
	shot(t, u, "hold-active-plan")
	tapRow(u, 2)
	tapR(u, hoRemove)
	wantPage(t, u, "Remove Holding Pattern?")
	shot(t, u, "hold-remove")
	tapR(u, gtnConfirmOK)
	wantIdents(t, u, "YSBK", "YSCN", "YWOL")
}

// flySteer flies the unit's steering for secs seconds, or until done.
func flySteer(u *Unit, clk *time.Time, secs int, done func() bool) bool {
	s := u.state
	s.GSKt, s.AltFt = 150, 3000
	for range secs {
		if done != nil && done() {
			return true
		}
		*clk = clk.Add(time.Second)
		sol := u.sol
		want := sol.SteerMag + s.MagVar - geo.Norm180(math.Max(-45, math.Min(45, sol.SteerXTKNM*60)))
		s.TrackTrue = geo.Norm360(s.TrackTrue + math.Max(-3, math.Min(3, geo.Norm180(want-s.TrackTrue))))
		s.Pos = geo.Destination(s.Pos, s.TrackTrue, s.GSKt/3600)
		s.Time = *clk
		u.Update(s)
	}
	return done != nil && done()
}

// TestHoldFlown: the strip, the annunciator, the UNSUSP key and the EFC
// message in a hold (trainer; PG 6.13).
func TestHoldFlown(t *testing.T) {
	u := legPlan(t, "YSBK", "YSCN", "YWOL")
	clk := fakeClock(u, time.Now().UTC())
	addHold(t, u, 1)
	u.Press(KeyHome)
	tapTile(u, 1, 0)
	flySteer(u, clk, 5, nil)
	shot(t, u, "hold-strip-inbound")
	if !flySteer(u, clk, 900, func() bool { return u.Nav.InHold() }) {
		t.Fatal("never in the hold")
	}
	flySteer(u, clk, 100, nil)
	if u.sol.OBSAnnun != "SUSP" || u.obsLabel() != "UNSUSP" {
		t.Fatalf("annunciator %q, key %q", u.sol.OBSAnnun, u.obsLabel())
	}
	shot(t, u, "hold-dnav")
	u.Press(KeyHome)
	tapTile(u, 0, 0)
	shot(t, u, "hold-map")
	if u.msgs = nil; !flySteer(u, clk, 2400, func() bool {
		return slices.Contains(u.msgs, "HOLD EXPIRED - Holding EFC time has expired.")
	}) {
		t.Fatal("no HOLD EXPIRED message")
	}
	n := len(u.msgs)
	flySteer(u, clk, 30, nil)
	if len(u.msgs) != n {
		t.Fatalf("the message repeats: %v", u.msgs)
	}
	u.Touch(centre(mapSuspKey)) // UNSUSP
	if u.obsLabel() != "SUSP" {
		t.Fatalf("after UNSUSP the key reads %q", u.obsLabel())
	}
	shot(t, u, "hold-map-leaving")
	if !flySteer(u, clk, 600, func() bool { return u.Nav.ActiveIndex() == 3 }) {
		t.Fatal("did not go on after the hold")
	}
}

// TestDirectToHold: the Direct-To page's Hold key (PG 5.8, trainer).
func TestDirectToHold(t *testing.T) {
	u := legPlan(t, "YSBK", "YSCN")
	u.Press(KeyDirect)
	p := u.top().(*directPage)
	p.choose(u.Nav.Plan().Waypoints[1])
	tapR(u, u.dtGeom().side[1])
	wantPage(t, u, "Hold At Waypoint")
	tapR(u, rightKeys)
	wantPage(t, u, "Direct To")
	if p.hold == nil {
		t.Fatal("Load Hold did not return a hold")
	}
	shot(t, u, "hold-direct")
	tapR(u, rightKeys)
	wantIdents(t, u, "YSBK", "YSCN", "YSCN")
	if u.Nav.DirectTarget() == nil {
		t.Fatal("no direct-to")
	}
	u.Press(KeyHome)
	tapTile(u, 1, 0)
	shot(t, u, "hold-direct-strip")
	// off the plan, the plan stays as it is
	u.Press(KeyDirect)
	u.top().(*directPage).choose(u.DB.Find("YWOL", u.state.Pos)[0])
	tapR(u, u.dtGeom().side[1])
	tapR(u, rightKeys)
	tapR(u, rightKeys)
	wantIdents(t, u, "YSBK", "YSCN", "YSCN")
	if u.Nav.DirectHold() == nil {
		t.Fatal("no hold after the direct-to off the plan")
	}
}

// TestCatalogUserLegs: a stored plan keeps its ATK waypoints and holds, in
// the file too (trainer: Store).
func TestCatalogUserLegs(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.json")
	u := legPlan(t, "YSBK", "YSCN")
	if err := u.LoadCatalog(path); err != nil {
		t.Fatal(err)
	}
	if err := u.Nav.AddATK(1, -5); err != nil {
		t.Fatal(err)
	}
	u.Nav.SetHold(2, nav.UserHold{Course: 90, Left: true, DistNM: 6})
	u.storePlan(u.Nav.Plan())
	v := newGTN635(t)
	if err := v.LoadCatalog(path); err != nil {
		t.Fatal(err)
	}
	if len(v.catalog) != 1 {
		t.Fatalf("%d plans", len(v.catalog))
	}
	fp := v.catalog[0]
	if len(fp.Waypoints) != 4 || fp.ATK(fp.Waypoints[1]) == nil || fp.HoldAt(2) != 3 {
		t.Fatalf("stored plan has %d waypoints", len(fp.Waypoints))
	}
	if h := fp.Leg(fp.Waypoints[3]).UserHold(); h.DistNM != 6 || !h.Left {
		t.Fatalf("stored hold %+v", h)
	}
}

// TestGNCHold: the GNC 355 has holds, by the waypoint options and Direct-To,
// but no Along Track (its guide, 3-43 and 3-54).
func TestGNCHold(t *testing.T) {
	u := newGNC(t)
	gncPlan(t, u, "YSBK", "YSCN")
	touchIn(u, gncFPLRow(1))
	shot(t, u, "gnc-hold-options")
	touchIn(u, gwoHold)
	wantPage(t, u, "Hold At Waypoint")
	shot(t, u, "gnc-hold-page")
	touchIn(u, holdGNC.keys[4])
	typeNum(u, "0200")
	shot(t, u, "gnc-hold-time")
	u.Press(KeyPush)
	wantPage(t, u, "Hold At Waypoint")
	touchIn(u, holdGNC.preview)
	shot(t, u, "gnc-hold-preview")
	touchIn(u, gncGeom.comKey) // Load Hold
	wantPage(t, u, "Active Flight Plan")
	wantIdents(t, u, "YSBK", "YSCN", "YSCN")
	if h := u.Nav.Plan().Leg(u.Nav.Plan().Waypoints[2]).UserHold(); h.Time != 2*time.Minute {
		t.Fatalf("hold %+v", h)
	}
	shot(t, u, "gnc-hold-plan")
	touchIn(u, gncFPLRow(2))
	shot(t, u, "gnc-hold-rowoptions")
	touchIn(u, gwoRemove)
	shot(t, u, "gnc-hold-removed")
}
