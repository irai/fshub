package unit

import "testing"

func TestXPDR(t *testing.T) {
	u := newTestUnit(t)
	u.SetXPDR("1200", "STBY")
	var code, mode string
	idents := 0
	u.SetXPDRControl(XPDRControl{
		Code:  func(c string) { code = c },
		Mode:  func(m string) { mode = m },
		Ident: func() { idents++ },
	})
	u.Touch(centre(xpdrRect))
	if u.Page() != "XPDR" {
		t.Fatalf("touching the XPDR window opened %q", u.Page())
	}
	shot(t, u, "120-xpdr")
	// IDENT is unavailable in standby (trainer: greyed)
	u.Touch(centre(xpdrRect))
	if idents != 0 {
		t.Fatal("IDENT in standby")
	}
	for _, d := range []byte("4521") {
		u.Touch(xpKeyCentre(d).X, xpKeyCentre(d).Y)
	}
	u.Press(KeyPush) // Enter
	if code != "4521" || u.Page() == "XPDR" {
		t.Fatalf("code sent %q, page %q", code, u.Page())
	}

	u.Touch(centre(xpdrRect))
	u.Touch(centre(xpMode))
	if _, ok := u.top().(*listPage); !ok {
		t.Fatalf("Mode opened %q", u.Page())
	}
	shot(t, u, "121-xpdr-mode")
	u.Touch(centre(listRow.Add(imagePt(0, 2*listPitch)))) // Altitude Reporting
	if mode != "ALT" || u.xpdrMode != "ALT" {
		t.Fatalf("mode sent %q, shown %q", mode, u.xpdrMode)
	}
	u.Touch(centre(xpdrRect)) // IDENT, now available
	if idents != 1 {
		t.Fatal("IDENT not sent")
	}
	u.Touch(centre(xpVFR))
	if code != "1200" {
		t.Fatalf("VFR sent %q", code)
	}
	// octal only: 8 and 9 have no keys; the knob wraps 7 -> 0
	p := u.top().(*xpdrPage)
	p.digits, p.typed = []byte("7"), true
	p.knob(u, Small, 1)
	if string(p.digits) != "0" {
		t.Fatalf("knob after 7: %q", p.digits)
	}
}
