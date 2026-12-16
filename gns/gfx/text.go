package gfx

import (
	"image"
	"image/color"
	"image/draw"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/gomedium"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Text sizes. The trainer uses a bold proportional typeface with large
// frequency digits and tiny stacked unit suffixes; we use the open Go Bold
// font (BSD licence) at similar pixel sizes, drawn without anti-aliasing so
// the screen keeps the trainer's pure 8-colour look.
const (
	Tiny   = -2 // stacked unit suffixes ("n/m", "°/M")
	Small  = -1 // field labels ("DIS", "COM")
	Normal = 1  // body text, one line = CharH
	Large  = 2  // frequencies and Default NAV values
)

// Larger sizes for the 600 x 266 touchscreen navigator (gtn/unit), drawn in
// the lighter Go Medium face: the GTN uses a regular-weight sans serif.
const (
	Label = 3 // field labels ("DIS", "BRG"), annunciations
	Body  = 4 // key captions, names, page titles
	Ident = 5 // waypoint idents, list values
	Value = 6 // large data field values
)

// Bold sizes for the 1280 x 800 display unit (panels/garmin/gdu1210),
// drawn in Go Bold: the TXi's typeface is heavy, and a little larger than
// the GTN's at the same use.
const (
	BoldLabel = 7  // small labels, units
	BoldBody  = 8  // labels, field text
	BoldIdent = 9  // values
	BoldValue = 10 // the large readouts
)

// gtnSize reports the touchscreen sizes, which use their own face.
func gtnSize(size int) bool { return size >= Label && size <= Value }

// Small bold sizes for the 240 x 320 G5 screen (panels/garmin/g5), in Go
// Bold like the other Garmin flight displays, at about two thirds of their
// sizes.
const (
	BoldTiny   = 11 // units, the smallest labels
	BoldSmall  = 12 // labels, tape numbers
	BoldMedium = 13 // field values
	BoldLarge  = 14 // the airspeed, altitude and heading readouts
)

// Sizes for fshub's own screens (app/sysui, panels/instructor), in Go Regular and Go Medium:
// the app's text, not a unit's.
const (
	UISmall = 15 // notes and states
	UIText  = 16 // body text
	UIBold  = 17 // names
	UITitle = 18 // headings
	UIHead  = 19 // the one thing to look at: the next fix
	UIHuge  = 20 // a number read from across the cockpit
)

// uiSize reports the app's own sizes.
func uiSize(size int) bool { return size >= UISmall && size <= UIHuge }

// boldSize reports the display unit's bold sizes.
func boldSize(size int) bool {
	return size >= BoldLabel && size <= BoldValue || size >= BoldTiny && size <= BoldLarge
}

// smoothSize reports the sizes drawn anti-aliased at every scale: the
// touchscreen and display unit sizes. The GNS sizes keep hard pixels at
// scale 1, for the unit's pure colours.
func smoothSize(size int) bool { return gtnSize(size) || boldSize(size) || uiSize(size) }

// Line metrics of the Normal size (used for row spacing throughout).
const (
	CharW = 7  // average Normal advance, for rough column planning only
	CharH = 13 // Normal line height
)

type face struct {
	f      font.Face
	ascent int
	height int
}

var (
	facesOnce sync.Once
	ttf       *opentype.Font
	ttfMedium *opentype.Font  // touchscreen sizes
	ttfUI     *opentype.Font  // the app's own text
	sizePx    map[int]float64 // logical pixel size of each text size
	faces     map[int]face    // scale-1 faces, used for layout

	scaledMu    sync.Mutex
	scaledFaces = map[[2]int]face{} // (size, scale) -> face for rendering

	// faceMu serialises every use of a face's glyphs: opentype faces keep
	// internal buffers and are not safe for concurrent use, and panels draw
	// their screens on different goroutines. Lock order: scaledMu, then
	// faceMu.
	faceMu sync.Mutex
)

func mkFace(px float64) face { return mkFaceOf(ttf, px) }

func mkFaceOf(t *opentype.Font, px float64) face {
	f, err := opentype.NewFace(t, &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		panic("gfx: font: " + err.Error())
	}
	m := f.Metrics()
	return face{f: f, ascent: m.Ascent.Ceil(), height: (m.Ascent + m.Descent).Ceil()}
}

func loadFaces() {
	var err error
	if ttf, err = opentype.Parse(gobold.TTF); err != nil {
		panic("gfx: font: " + err.Error())
	}
	if ttfMedium, err = opentype.Parse(gomedium.TTF); err != nil {
		panic("gfx: font: " + err.Error())
	}
	if ttfUI, err = opentype.Parse(goregular.TTF); err != nil {
		panic("gfx: font: " + err.Error())
	}
	sizePx = map[int]float64{Tiny: 8, Small: 9, Normal: 12, Large: 12}
	// Large: the biggest size (in half pixels) at which any COM frequency
	// fits the 64 px COM window with a margin.
	widest := func(f face) int {
		w := 0
		for _, s := range []string{"000.000", "118.000", "136.975", "888.888", "121.500"} {
			if m := font.MeasureString(f.f, s).Ceil(); m > w {
				w = m
			}
		}
		return w
	}
	for px := 17.0; px >= 12; px -= 0.5 {
		if widest(mkFace(px)) <= 57 {
			sizePx[Large] = px
			break
		}
	}
	faces = map[int]face{}
	for k, px := range sizePx {
		faces[k] = mkFace(px)
	}
	for k, px := range map[int]float64{Label: 13, Body: 16, Ident: 21, Value: 29} {
		sizePx[k] = px
		faces[k] = mkFaceOf(ttfMedium, px)
	}
	for k, px := range map[int]float64{BoldLabel: 13, BoldBody: 16, BoldIdent: 22, BoldValue: 31,
		BoldTiny: 9, BoldSmall: 11, BoldMedium: 13, BoldLarge: 18} {
		sizePx[k] = px
		faces[k] = mkFaceOf(ttf, px)
	}
	for k, px := range uiPx {
		sizePx[k] = px
		faces[k] = mkFaceOf(fontOf(k), px)
	}
}

// uiPx are the app's own text sizes in pixels.
var uiPx = map[int]float64{UISmall: 12, UIText: 14, UIBold: 14, UITitle: 17, UIHead: 25, UIHuge: 42}

// fontOf is the typeface of a (normalised) size.
func fontOf(size int) *opentype.Font {
	if gtnSize(size) || size >= UIBold && size <= UIHuge {
		return ttfMedium
	}
	if uiSize(size) {
		return ttfUI
	}
	return ttf
}

func norm(size int) int {
	switch {
	case gtnSize(size), boldSize(size), uiSize(size):
		return size
	case size >= Large:
		return Large
	case size == Tiny || size == Small:
		return size
	}
	return Normal
}

// faceFor is the scale-1 face, used for all layout metrics.
func faceFor(size int) face {
	facesOnce.Do(loadFaces)
	return faces[norm(size)]
}

// faceAt is the face used to render at scale s: the same design size, s
// times larger, so glyph shapes come from the font rather than from
// enlarging pixels.
func faceAt(size, s int) face {
	if s <= 1 {
		return faceFor(size)
	}
	facesOnce.Do(loadFaces)
	k := [2]int{norm(size), s}
	scaledMu.Lock()
	defer scaledMu.Unlock()
	f, ok := scaledFaces[k]
	if !ok {
		// Hinting rounds advances per size, so a face s times larger is not
		// exactly s times wider. Shrink it until a sample string is no wider
		// than at scale 1 times s, keeping every layout identical.
		const sample = "0123456789.ABCDEFGHIJKLMNOPQRSTUVWXYZ /-°"
		faceMu.Lock()
		limit := float64(font.MeasureString(faces[k[0]].f, sample).Ceil() * s)
		faceMu.Unlock()
		px := sizePx[k[0]] * float64(s)
		t := fontOf(k[0])
		f = mkFaceOf(t, px)
		for i := 0; i < 20 && float64(font.MeasureString(f.f, sample).Ceil()) > limit; i++ {
			px *= 0.985
			f = mkFaceOf(t, px)
		}
		scaledFaces[k] = f
	}
	return f
}

// LineH is the height of one line of the given size.
func LineH(size int) int {
	if size == Normal || size == 0 {
		return CharH
	}
	return faceFor(size).height
}

// Ascent is the distance from the top of a line (the y passed to Text) to
// the baseline, so text of different sizes can share a baseline.
func Ascent(size int) int {
	a := faceFor(size).ascent
	if norm(size) == Normal {
		a += (CharH - faceFor(size).height) / 2
	}
	return a
}

// CapHeight is the height of a capital letter at the given size.
func CapHeight(size int) int { return capHeight(size) }

// capHeight is the height of a capital letter at the given size.
func capHeight(size int) int {
	f := faceFor(size)
	faceMu.Lock()
	b, _, ok := f.f.GlyphBounds('H')
	faceMu.Unlock()
	if !ok {
		return faceFor(size).ascent
	}
	return (-b.Min.Y).Ceil()
}

// TextW returns the pixel width of s at the given size.
func TextW(s string, size int) int {
	f := faceFor(size)
	faceMu.Lock()
	defer faceMu.Unlock()
	return font.MeasureString(f.f, s).Ceil()
}

// textKey names a string drawn at a size and scale.
type textKey struct {
	size, scale int
	str         string
}

// textCache keeps the glyph masks of strings drawn lately. A frame draws
// hundreds of strings, mostly the same as the frame before, and laying
// out and filling their glyphs again cost a fifth of a frame drawn at
// twice the size. The masks are kept in two generations: when the newer
// one is full it becomes the older, and the strings not drawn since are
// dropped. A kept mask is never changed, so it is used outside the lock.
var textCache struct {
	sync.Mutex
	cur, old map[textKey]*image.Alpha
}

// textCacheMax is how many strings a generation keeps.
const textCacheMax = 4096

// textMask returns the mask of s drawn with face f: its glyphs, opaque,
// with the baseline at f.ascent, on a box w wide and f.height+2*scale
// high.
func textMask(k textKey, f face, w int) *image.Alpha {
	textCache.Lock()
	m, ok := textCache.cur[k]
	if !ok {
		if m, ok = textCache.old[k]; ok {
			textCache.cur[k] = m
		}
	}
	textCache.Unlock()
	if ok {
		return m
	}
	h := f.height + 2*k.scale
	m = image.NewAlpha(image.Rect(0, 0, w, h))
	faceMu.Lock()
	d := font.Drawer{Dst: m, Src: image.Opaque, Face: f.f, Dot: fixed.P(0, f.ascent)}
	d.DrawString(k.str)
	faceMu.Unlock()
	textCache.Lock()
	if textCache.cur == nil || len(textCache.cur) >= textCacheMax {
		textCache.old, textCache.cur = textCache.cur, make(map[textKey]*image.Alpha, textCacheMax)
	}
	textCache.cur[k] = m
	textCache.Unlock()
	return m
}

// Text draws s with its top-left corner at (x,y).
func (c *Canvas) Text(x, y int, s string, col color.Color, size int) {
	if s == "" {
		return
	}
	// Normal text is vertically centred in its CharH line (logical layout).
	lf := faceFor(size)
	oy := 0
	if norm(size) == Normal {
		oy = (CharH - lf.height) / 2
	}
	S := c.S
	f := faceAt(size, S)
	// physical origin: top of the logical line, baseline at the scaled ascent
	px, py := x*S, (y+oy)*S+(lf.ascent*S-f.ascent)
	k := textKey{size: norm(size), scale: S, str: s}
	textCache.Lock()
	mask, ok := textCache.cur[k]
	textCache.Unlock()
	if !ok {
		faceMu.Lock()
		w := font.MeasureString(f.f, s).Ceil() + 2*S
		faceMu.Unlock()
		mask = textMask(k, f, w)
	}
	w, h := mask.Rect.Dx(), mask.Rect.Dy()

	clip := c.pclip()
	if S == 1 && !smoothSize(size) {
		// native size: crisp, no anti-aliasing, so the screen keeps the
		// trainer's pure colours; small sizes keep thinner strokes
		threshold := uint8(110)
		if size <= Small {
			threshold = 70
		}
		for ty := 0; ty < h; ty++ {
			for tx := 0; tx < w; tx++ {
				if mask.AlphaAt(tx, ty).A >= threshold && image.Pt(px+tx, py+ty).In(clip) {
					c.Img.Set(px+tx, py+ty, col)
				}
			}
		}
		return
	}
	// scaled, or a smooth size: anti-aliased glyph edges
	dst := image.Rect(px, py, px+w, py+h).Intersect(clip)
	if dst.Empty() {
		return
	}
	draw.DrawMask(c.Img, dst, image.NewUniform(col), image.Point{},
		mask, dst.Min.Sub(image.Pt(px, py)), draw.Over)
}

// TextInv draws s in black on a col background (cursor highlight).
func (c *Canvas) TextInv(x, y int, s string, col color.Color, size int) {
	c.TextOn(x, y, s, Black, col, size)
}

// TextOn draws s in fg on a bg box.
func (c *Canvas) TextOn(x, y int, s string, fg, bg color.Color, size int) {
	c.Fill(image.Rect(x-1, y, x+TextW(s, size)+1, y+LineH(size)), bg)
	c.Text(x, y, s, fg, size)
}

// TextR draws s right-aligned so it ends at x.
func (c *Canvas) TextR(x, y int, s string, col color.Color, size int) {
	c.Text(x-TextW(s, size), y, s, col, size)
}

// TextC draws s centred on x.
func (c *Canvas) TextC(x, y int, s string, col color.Color, size int) {
	c.Text(x-TextW(s, size)/2, y, s, col, size)
}

// ValueUnit draws a value followed by a two-letter stacked unit suffix, as
// the trainer shows "16.5ⁿₘ" or "233°ₘ". Returns the total width.
// align: 0 left at x, 1 centred on x, 2 right-aligned to x.
func (c *Canvas) ValueUnit(x, y int, value, top, bottom string, col color.Color, size, align int) int {
	uw := TextW(top, Tiny)
	if bw := TextW(bottom, Tiny); bw > uw {
		uw = bw
	}
	w := TextW(value, size) + 1 + uw
	switch align {
	case 1:
		x -= w / 2
	case 2:
		x -= w
	}
	c.Text(x, y, value, col, size)
	ux := x + TextW(value, size) + 1
	// two tiny lines stacked against the value's cap height
	f := faceFor(size)
	t := faceFor(Tiny)
	capTop := f.ascent - capHeight(size)
	c.Text(ux, y+capTop-(t.ascent-capHeight(Tiny)), top, col, Tiny)
	c.Text(ux, y+f.ascent-t.ascent+1, bottom, col, Tiny)
	return w
}
