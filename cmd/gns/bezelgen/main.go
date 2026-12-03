// Command bezelgen draws the browser bezel artwork for the GNS panel: the panel,
// each key, the range rocker and the two dual concentric knobs, as SVG
// files, plus layout.json describing where they go and what each click
// area does. The artwork is our own (no manufacturer logos or bitmaps); the
// arrangement follows the 530W's published key layout.
//
//	go run ./cmd/gns/bezelgen            # writes panels/garmin/gns530/static/
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// Bezel design size in CSS pixels; the screen is shown at 2x (640x468).
const (
	bezelW, bezelH   = 880, 600
	screenX, screenY = 120, 46
	screenW, screenH = 640, 468
)

// Control is one positioned image or click area in layout.json.
type Control struct {
	ID    string `json:"id"`
	Img   string `json:"img,omitempty"` // image file, empty for invisible hotspots
	X     int    `json:"x"`
	Y     int    `json:"y"`
	W     int    `json:"w"`
	H     int    `json:"h"`
	Key   string `json:"key,omitempty"`   // unit key name (KeyXxx.String())
	Knob  string `json:"knob,omitempty"`  // LeftOuter, LeftInner, RightOuter, RightInner
	N     int    `json:"n,omitempty"`     // knob clicks
	Wheel string `json:"wheel,omitempty"` // "Left"/"Right": mouse wheel turns this knob
	Title string `json:"title,omitempty"`
}

// Layout is the whole bezel description.
type Layout struct {
	W, H     int
	Screen   [4]int
	Controls []Control
}

var outDir = filepath.Join("panels", "garmin", "gns530", "static")

func write(name, svg string) {
	if err := os.WriteFile(filepath.Join(outDir, name), []byte(svg), 0o644); err != nil {
		log.Fatal(err)
	}
}

const font = `font-family="Arial, Helvetica, sans-serif" font-weight="bold"`

// defs shared by key images: a vertical gradient and a soft bevel.
func keyDefs(id string) string {
	return fmt.Sprintf(`<defs>
<linearGradient id="%[1]s-g" x1="0" y1="0" x2="0" y2="1">
<stop offset="0" stop-color="#6b6f76"/><stop offset="0.45" stop-color="#4a4e55"/><stop offset="1" stop-color="#2e3136"/></linearGradient>
<linearGradient id="%[1]s-e" x1="0" y1="0" x2="0" y2="1">
<stop offset="0" stop-color="#9aa0a8"/><stop offset="1" stop-color="#1c1e22"/></linearGradient>
</defs>`, id)
}

// key draws a rounded bezel key with a label (and optional icon path).
func key(id string, w, h int, label string, icon string) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">`, w, h, w, h)
	b.WriteString(keyDefs(id))
	fmt.Fprintf(&b, `<rect x="0.5" y="0.5" width="%d" height="%d" rx="8" fill="url(#%s-e)"/>`, w-1, h-1, id)
	fmt.Fprintf(&b, `<rect x="2.5" y="2.5" width="%d" height="%d" rx="6.5" fill="url(#%s-g)" stroke="#1a1c1f" stroke-width="1"/>`, w-5, h-5, id)
	fmt.Fprintf(&b, `<rect x="5" y="4" width="%d" height="%d" rx="5" fill="#ffffff" opacity="0.07"/>`, w-10, h/2-4)
	if icon != "" {
		b.WriteString(icon)
	}
	if label != "" {
		size := 13
		if len(label) > 4 {
			size = 12
		}
		fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="middle" %s font-size="%d" fill="#eef0f2">%s</text>`, w/2, h/2+size/2-1, font, size, label)
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// flipIcon is the up/down "flip-flop" arrow pair drawn beside a label.
func flipIcon(x, y int) string {
	return fmt.Sprintf(`<g fill="#eef0f2" transform="translate(%d %d)">
<path d="M0 6 L4 0 L8 6 Z"/><rect x="3" y="5" width="2" height="5"/>
<path d="M10 8 L14 14 L18 8 Z"/><rect x="13" y="4" width="2" height="5"/></g>`, x, y)
}

// directIcon is a "D" with an arrow through it.
func directIcon(w, h int) string {
	cx, cy := w/2, h/2
	return fmt.Sprintf(`<g fill="none" stroke="#eef0f2" stroke-width="2.4" stroke-linecap="round">
<path d="M%d %d v14 h4 a7 7 0 0 0 0 -14 z"/>
<path d="M%d %d h22"/></g>
<path d="M%d %d l-7 -5 v10 z" fill="#eef0f2"/>`, cx-10, cy-7, cx-14, cy, cx+15, cy)
}

// rocker draws one half of the RNG rocker (up or down).
func rocker(id string, w, h int, up bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">`, w, h, w, h)
	b.WriteString(keyDefs(id))
	rx := `rx="8"`
	fmt.Fprintf(&b, `<rect x="0.5" y="0.5" width="%d" height="%d" %s fill="url(#%s-e)"/>`, w-1, h-1, rx, id)
	fmt.Fprintf(&b, `<rect x="2.5" y="2.5" width="%d" height="%d" rx="6.5" fill="url(#%s-g)" stroke="#1a1c1f"/>`, w-5, h-5, id)
	cx := w / 2
	if up {
		fmt.Fprintf(&b, `<path d="M%d %d l9 11 h-18 z" fill="#eef0f2"/>`, cx, 8)
		fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="middle" %s font-size="11" fill="#eef0f2">RNG</text>`, cx, h-6, font)
	} else {
		fmt.Fprintf(&b, `<path d="M%d %d l9 -11 h-18 z" fill="#eef0f2"/>`, cx, h-8)
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// knob draws a dual concentric knob with curved arrows for each ring and the
// push label on the inner knob. size is the square image size.
func knob(id string, size int, push string) string {
	c := float64(size) / 2
	ro, ri := c-6, c*0.55
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">`, size, size, size, size)
	fmt.Fprintf(&b, `<defs>
<radialGradient id="%[1]s-o" cx="0.4" cy="0.35" r="0.75"><stop offset="0" stop-color="#4c5056"/><stop offset="1" stop-color="#15171a"/></radialGradient>
<radialGradient id="%[1]s-i" cx="0.4" cy="0.35" r="0.8"><stop offset="0" stop-color="#5b6067"/><stop offset="1" stop-color="#1d1f23"/></radialGradient>
</defs>`, id)
	// outer ring with knurling
	fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="url(#%s-o)" stroke="#0b0c0e" stroke-width="2"/>`, c, c, ro, id)
	for i := 0; i < 48; i++ {
		a := float64(i) * 2 * math.Pi / 48
		x1, y1 := c+(ro-1)*math.Cos(a), c+(ro-1)*math.Sin(a)
		x2, y2 := c+(ro-7)*math.Cos(a), c+(ro-7)*math.Sin(a)
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#2a2d31" stroke-width="2"/>`, x1, y1, x2, y2)
	}
	// green index ring between knobs (as on many avionics knobs)
	fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="none" stroke="#3f8f5a" stroke-width="2" opacity="0.8"/>`, c, c, ri+4)
	// inner knob
	fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="%.1f" fill="url(#%s-i)" stroke="#0b0c0e" stroke-width="2"/>`, c, c, ri, id)
	for i := 0; i < 32; i++ {
		a := float64(i) * 2 * math.Pi / 32
		x1, y1 := c+(ri-1)*math.Cos(a), c+(ri-1)*math.Sin(a)
		x2, y2 := c+(ri-5)*math.Cos(a), c+(ri-5)*math.Sin(a)
		fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="#33363b" stroke-width="1.5"/>`, x1, y1, x2, y2)
	}
	// curved arrows: outer pair on the outer ring, inner pair on the inner knob
	arc := func(r, a0, a1 float64, head bool) string {
		x0, y0 := c+r*math.Cos(a0), c+r*math.Sin(a0)
		x1, y1 := c+r*math.Cos(a1), c+r*math.Sin(a1)
		sweep := 0
		if a1 > a0 {
			sweep = 1
		}
		s := fmt.Sprintf(`<path d="M%.1f %.1f A%.1f %.1f 0 0 %d %.1f %.1f" fill="none" stroke="#f2f4f6" stroke-width="3" stroke-linecap="round"/>`, x0, y0, r, r, sweep, x1, y1)
		if head {
			// arrow head at the end: tip along the direction of travel,
			// base across the ring (radial)
			tx, ty := -math.Sin(a1), math.Cos(a1) // tangent for increasing angle
			if a1 < a0 {
				tx, ty = -tx, -ty
			}
			hx, hy := x1+7*tx, y1+7*ty
			p1x, p1y := x1+5*math.Cos(a1), y1+5*math.Sin(a1)
			p2x, p2y := x1-5*math.Cos(a1), y1-5*math.Sin(a1)
			s += fmt.Sprintf(`<path d="M%.1f %.1f L%.1f %.1f L%.1f %.1f Z" fill="#f2f4f6"/>`, p1x, p1y, hx, hy, p2x, p2y)
		}
		return s
	}
	deg := math.Pi / 180
	ra := ro - 13
	b.WriteString(arc(ra, -100*deg, -140*deg, true)) // outer counter-clockwise (left)
	b.WriteString(arc(ra, -80*deg, -40*deg, true))   // outer clockwise (right)
	ria := ri - 9
	b.WriteString(arc(ria, -100*deg, -150*deg, true)) // inner counter-clockwise
	b.WriteString(arc(ria, -80*deg, -30*deg, true))   // inner clockwise
	// push label
	lines := strings.Split(push, "\n")
	for i, l := range lines {
		fmt.Fprintf(&b, `<text x="%.1f" y="%.1f" text-anchor="middle" %s font-size="11" fill="#eef0f2">%s</text>`, c, c+6+float64(i)*12, font, l)
	}
	b.WriteString(`</svg>`)
	return b.String()
}

// pwr draws the small power/volume knob (decorative).
func pwr(size int) string {
	c := float64(size) / 2
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">
<defs><radialGradient id="p" cx="0.4" cy="0.35" r="0.8"><stop offset="0" stop-color="#5b6067"/><stop offset="1" stop-color="#1d1f23"/></radialGradient></defs>
<circle cx="%.1f" cy="%.1f" r="%.1f" fill="url(#p)" stroke="#0b0c0e" stroke-width="2"/>
<circle cx="%.1f" cy="%.1f" r="%.1f" fill="none" stroke="#2f3237" stroke-width="3" stroke-dasharray="2 3"/>
</svg>`, size, size, size, size, c, c, c-2, c, c, c-5)
}

// bezel draws the panel background with the screen opening and labels.
func bezel() string {
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d">`, bezelW, bezelH, bezelW, bezelH)
	b.WriteString(`<defs>
<linearGradient id="bz" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#3b3e43"/><stop offset="0.5" stop-color="#2b2d31"/><stop offset="1" stop-color="#1f2124"/></linearGradient>
<linearGradient id="rim" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#6d7178"/><stop offset="1" stop-color="#121315"/></linearGradient>
</defs>`)
	fmt.Fprintf(&b, `<rect x="1" y="1" width="%d" height="%d" rx="18" fill="url(#rim)"/>`, bezelW-2, bezelH-2)
	fmt.Fprintf(&b, `<rect x="5" y="5" width="%d" height="%d" rx="15" fill="url(#bz)"/>`, bezelW-10, bezelH-10)
	// corner screws
	for _, p := range [][2]int{{18, 18}, {bezelW - 18, 18}, {18, bezelH - 18}, {bezelW - 18, bezelH - 18}} {
		fmt.Fprintf(&b, `<circle cx="%d" cy="%d" r="5" fill="#1a1b1e" stroke="#55595f"/><path d="M%d %d h6" stroke="#55595f" stroke-width="1.5"/>`, p[0], p[1], p[0]-3, p[1])
	}
	// screen recess
	fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" rx="6" fill="#0a0a0b" stroke="#050506" stroke-width="3"/>`,
		screenX-10, screenY-10, screenW+20, screenH+20)
	fmt.Fprintf(&b, `<rect x="%d" y="%d" width="%d" height="%d" fill="#000"/>`, screenX, screenY, screenW, screenH)
	// panel lettering (generic, no manufacturer marks)
	fmt.Fprintf(&b, `<text x="%d" y="30" %s font-size="13" fill="#c9ccd1" letter-spacing="2">NAV / COM / GPS</text>`, screenX, font)
	fmt.Fprintf(&b, `<text x="%d" y="30" text-anchor="end" %s font-size="12" fill="#9da1a8">530-STYLE TRAINER</text>`, screenX+screenW, font)
	fmt.Fprintf(&b, `<text x="60" y="%d" text-anchor="middle" %s font-size="11" fill="#c9ccd1">COM/VLOC</text>`, 452, font)
	fmt.Fprintf(&b, `<text x="%d" y="%d" text-anchor="middle" %s font-size="11" fill="#c9ccd1">GPS</text>`, bezelW-60, 452, font)
	fmt.Fprintf(&b, `<text x="60" y="38" text-anchor="middle" %s font-size="9" fill="#7fc79a">PWR</text>`, font)
	b.WriteString(`</svg>`)
	return b.String()
}

func main() {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		log.Fatal(err)
	}
	L := Layout{W: bezelW, H: bezelH, Screen: [4]int{screenX, screenY, screenW, screenH}}
	add := func(c Control) { L.Controls = append(L.Controls, c) }

	write("bezel.svg", bezel())
	write("pwr.svg", pwr(40))
	add(Control{ID: "pwr", Img: "pwr.svg", X: 40, Y: 44, W: 40, H: 40, Title: "power / volume"})

	// left column: COM and VLOC flip-flop keys
	kw, kh := 76, 38
	write("key_comflip.svg", key("comflip", kw, kh, "", flipIcon(10, 12)+fmt.Sprintf(`<text x="%d" y="24" %s font-size="13" fill="#eef0f2">COM</text>`, 33, font)))
	write("key_vlocflip.svg", key("vlocflip", kw, kh, "", flipIcon(6, 12)+fmt.Sprintf(`<text x="%d" y="24" %s font-size="13" fill="#eef0f2">VLOC</text>`, 28, font)))
	add(Control{ID: "comflip", Img: "key_comflip.svg", X: 22, Y: 120, W: kw, H: kh, Key: "COMFLIP", Title: "COM flip-flop (hold: 121.500)"})
	add(Control{ID: "vlocflip", Img: "key_vlocflip.svg", X: 22, Y: 220, W: kw, H: kh, Key: "VLOCFLIP", Title: "VLOC flip-flop"})

	// right column: RNG rocker, D->, MENU, CLR, ENT
	rx := bezelW - 22 - kw
	write("rng_up.svg", rocker("rngup", kw, 36, true))
	write("rng_down.svg", rocker("rngdn", kw, 30, false))
	add(Control{ID: "rngup", Img: "rng_up.svg", X: rx, Y: 60, W: kw, H: 36, Key: "RNGUP", Title: "range: zoom out"})
	add(Control{ID: "rngdown", Img: "rng_down.svg", X: rx, Y: 96, W: kw, H: 30, Key: "RNGDOWN", Title: "range: zoom in"})
	write("key_direct.svg", key("direct", kw, kh, "", directIcon(kw, kh)))
	add(Control{ID: "direct", Img: "key_direct.svg", X: rx, Y: 150, W: kw, H: kh, Key: "DIRECT", Title: "Direct-To"})
	for i, k := range []string{"MENU", "CLR", "ENT"} {
		id := strings.ToLower(k)
		write("key_"+id+".svg", key(id, kw, kh, k, ""))
		title := k
		if k == "CLR" {
			title = "CLR (hold: Default NAV page)"
		}
		add(Control{ID: id, Img: "key_" + id + ".svg", X: rx, Y: 200 + i*50, W: kw, H: kh, Key: k, Title: title})
	}

	// bottom row under the screen
	bw, bh := 80, 34
	keys := []string{"CDI", "OBS", "MSG", "FPL", "VNAV", "PROC"}
	gap := 14
	x0 := screenX + (screenW-(len(keys)*bw+(len(keys)-1)*gap))/2
	for i, k := range keys {
		id := strings.ToLower(k)
		write("key_"+id+".svg", key(id, bw, bh, k, ""))
		add(Control{ID: id, Img: "key_" + id + ".svg", X: x0 + i*(bw+gap), Y: screenY + screenH + 22, W: bw, H: bh, Key: k, Title: k})
	}

	// dual concentric knobs with arrow click areas
	ks := 112
	write("knob_left.svg", knob("kl", ks, "PUSH\nC/V"))
	write("knob_right.svg", knob("kr", ks, "PUSH\nCRSR"))
	knobAt := func(side string, cx, cy int, img, push, pushTitle string) {
		x, y := cx-ks/2, cy-ks/2
		add(Control{ID: "knob" + side, Img: img, X: x, Y: y, W: ks, H: ks, Wheel: side, Title: "mouse wheel: outer knob, Shift+wheel: inner knob"})
		// hot spots over the drawn arrows (outer pair high on the ring, inner pair on the knob)
		add(Control{ID: side + "-outer-ccw", X: x + 10, Y: y + 6, W: 34, H: 26, Knob: side + "Outer", N: -1, Title: "large knob counter-clockwise"})
		add(Control{ID: side + "-outer-cw", X: x + ks - 44, Y: y + 6, W: 34, H: 26, Knob: side + "Outer", N: 1, Title: "large knob clockwise"})
		add(Control{ID: side + "-inner-ccw", X: x + 30, Y: y + 32, W: 24, H: 22, Knob: side + "Inner", N: -1, Title: "small knob counter-clockwise"})
		add(Control{ID: side + "-inner-cw", X: x + ks - 54, Y: y + 32, W: 24, H: 22, Knob: side + "Inner", N: 1, Title: "small knob clockwise"})
		add(Control{ID: side + "-push", X: x + 36, Y: y + 58, W: ks - 72, H: 30, Key: push, Title: pushTitle})
	}
	knobAt("Left", 60, bezelH-82, "knob_left.svg", "LEFTPUSH", "push: COM / VLOC tuning")
	knobAt("Right", bezelW-60, bezelH-82, "knob_right.svg", "RIGHTPUSH", "push: cursor")

	b, _ := json.MarshalIndent(L, "", "  ")
	if err := os.WriteFile(filepath.Join(outDir, "layout.json"), b, 0o644); err != nil {
		log.Fatal(err)
	}
	fmt.Printf("wrote %d controls to %s\n", len(L.Controls), outDir)
}
