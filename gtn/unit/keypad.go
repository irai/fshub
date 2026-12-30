package unit

import (
	"image"
	"strings"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- waypoint identifier keypad ----

// keypadPage enters a waypoint identifier with the on-screen keys (QWERTY
// or digits) or the knobs: the large knob moves the cursor, the small knob
// steps the character, a push is Enter (trainer hint "Wpt Ident / Psh
// Enter"). The best match is shown beside the entry; Enter takes it.
type keypadPage struct {
	text    []byte
	pos     int // cursor, 0..len(text)
	digits  bool
	typed   bool // something entered: Back becomes Cancel
	set     int  // GNC 355 keyset: A-M, N-Z or 123 (gncKeySets)
	swipe   dragScroll
	initial *navdb.Waypoint
	enter   func(w *navdb.Waypoint)

	// text mode (scheduled message text): free text of up to maxLen
	// characters, no waypoint matching
	textEnter func(string)
	maxLen    int
	heading   string // text mode title and caption; "" Message
}

const identMax = 6

func newKeypad(initial *navdb.Waypoint, enter func(w *navdb.Waypoint)) *keypadPage {
	return &keypadPage{initial: initial, enter: enter}
}

// newTextKeypad enters free text, starting from current.
func newTextKeypad(current string, maxLen int, enter func(string)) *keypadPage {
	return &keypadPage{text: []byte(current), pos: len(current), textEnter: enter, maxLen: maxLen}
}

func (p *keypadPage) limit() int {
	if p.textEnter != nil {
		return p.maxLen
	}
	return identMax
}

func (p *keypadPage) title() string {
	if p.textEnter != nil {
		if p.heading != "" {
			return p.heading
		}
		return "Message"
	}
	return "Waypoint Identifier"
}

func (p *keypadPage) wide() bool { return true }

func (p *keypadPage) keys(u *Unit) frameKeys {
	if p.textEnter != nil {
		fk := frameKeys{hint: "Text Entry / Psh Enter"}
		if p.typed {
			fk.back = &softKey{label: "Cancel", icon: iconCancel, fn: u.back}
		}
		return fk
	}
	fk := frameKeys{
		menu: &softKey{label: "Find", icon: iconFind, disabled: true},
		hint: "Wpt Ident",
	}
	if u.model == GNC355 {
		// trainer: Back stays Back, and the hint is there from the start
		fk.hint = "WPT Ident / Push Enter"
		return fk
	}
	if p.typed {
		fk.back = &softKey{label: "Cancel", icon: iconCancel, fn: u.back}
		fk.hint = "Wpt Ident / Psh Enter"
	}
	return fk
}

// match is the waypoint the entry names: an exact ident (nearest of
// duplicates), else the first in order starting with the entry. A partial
// airport (from the simulator's world list) is fetched in the background
// and shows its name once the answer is in, as the trainer shows the best
// match's name beside the entry.
func (p *keypadPage) match(u *Unit) *navdb.Waypoint {
	if p.textEnter != nil {
		return nil
	}
	s := strings.TrimSpace(string(p.text))
	if s == "" {
		return p.initial
	}
	if ws := u.DB.Find(s, u.Nav.LookupRef()); len(ws) > 0 {
		return u.DB.CompleteKnown(ws[0], u.Procs)
	}
	return u.DB.CompleteKnown(u.DB.SpellNearest(s, u.Nav.LookupRef()), u.Procs)
}

// mayFetch reports whether Enter can look the entry up in the simulator's
// navigation database (an airport the database lacks, such as YBTH on the
// demo data), so Enter stays available without a local match.
func (p *keypadPage) mayFetch(u *Unit) bool {
	return p.textEnter == nil && u.Procs != nil && navdb.FetchableIdent(string(p.text))
}

func (p *keypadPage) typeChar(ch byte) {
	p.typed = true
	if p.pos < len(p.text) {
		p.text[p.pos] = ch
	} else if len(p.text) < p.limit() {
		p.text = append(p.text, ch)
	} else {
		return
	}
	p.pos = min(p.pos+1, p.limit())
	// a character typed into the middle ends the entry there (spell'n'find)
	if p.pos < len(p.text) && p.textEnter == nil {
		p.text = p.text[:p.pos]
	}
}

func (p *keypadPage) backspace() {
	p.typed = true
	if p.pos > 0 {
		p.text = append(p.text[:p.pos-1], p.text[p.pos:]...)
		p.pos--
	}
}

func (p *keypadPage) accept(u *Unit) {
	if p.textEnter != nil {
		if s := strings.TrimSpace(string(p.text)); s != "" {
			u.back()
			p.textEnter(s)
		}
		return
	}
	w := u.DB.Complete(p.match(u), u.Procs) // a partial airport: its name and runways
	if w == nil {
		// an airport the database lacks but the simulator knows (YBTH on
		// the demo data): fetched only on Enter, never while typing
		if ws := u.DB.FindOrFetch(string(p.text), u.Nav.LookupRef(), u.Procs); len(ws) > 0 {
			w = ws[0]
		}
	}
	if w == nil {
		return
	}
	u.back()
	p.enter(w)
}

const identChars = " ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

func (p *keypadPage) knob(u *Unit, k Knob, n int) {
	p.typed = true
	if k == Large {
		p.pos = clamp(p.pos+n, 0, min(len(p.text), p.limit()-1))
		return
	}
	// small knob: step the character under the cursor, starting from "A"
	cur := byte(' ')
	if p.pos < len(p.text) {
		cur = p.text[p.pos]
	}
	i := strings.IndexByte(identChars, cur)
	if i < 0 {
		i = 0
	}
	i = ((i+n)%len(identChars) + len(identChars)) % len(identChars)
	ch := identChars[i]
	if p.pos < len(p.text) {
		p.text[p.pos] = ch
	} else {
		p.text = append(p.text, ch)
	}
	if p.textEnter == nil {
		p.text = p.text[:p.pos+1]
	}
}

func (p *keypadPage) push(u *Unit) { p.accept(u) }

// kpGeometry is the keypad layout (trainer, scaled).
type kpGeometry struct {
	entry, bksp, match, abc, num image.Rectangle
	ys                           [3]int // key row tops
	keyH                         int
}

var kpGTN = kpGeometry{
	entry: image.Rect(76, 7, 234, 44),
	bksp:  image.Rect(239, 7, 305, 69),
	match: image.Rect(311, 5, 460, 72),
	abc:   image.Rect(466, 5, 530, 70),
	num:   image.Rect(533, 5, 597, 70),
	ys:    [3]int{78, 129, 180},
	keyH:  46,
}

// kpGeom is the GTN keypad layout; the GNC 355 has its own (gnc_keypad.go).
func (u *Unit) kpGeom() *kpGeometry { return &kpGTN }

const kpPitch, kpKeyW = 53, 49

func (p *keypadPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	if u.model == GNC355 {
		p.drawGNC(u, c, r)
		return
	}
	c.Fill(r, black)
	if p.textEnter != nil {
		p.drawText(u, c)
	} else {
		p.drawIdent(u, c)
	}
	p.drawKeys(u, c, p.match(u))
}

// drawText shows free text: the entry with a cursor bar, and the whole
// message in the box beside it.
func (p *keypadPage) drawText(u *Unit, c *gfx.Canvas) {
	kpEntry, kpMatch := u.kpGeom().entry, u.kpGeom().match
	c.FillRound(kpEntry, 3, entryBg)
	s := string(p.text)
	head := s[:p.pos]
	// keep the cursor in view: show the end of the text before it
	for gfx.TextW(head, gfx.Body) > kpEntry.Dx()-14 {
		head = head[1:]
	}
	tx := kpEntry.Min.X + 4
	ty := kpEntry.Min.Y + (kpEntry.Dy()-gfx.LineH(gfx.Body))/2
	c.Text(tx, ty, head, cyan, gfx.Body)
	cx := tx + gfx.TextW(head, gfx.Body)
	c.Fill(image.Rect(cx, ty+2, cx+2, ty+gfx.LineH(gfx.Body)-1), cyan)
	c.Text(cx+3, ty, truncate(s[p.pos:], gfx.Body, kpEntry.Max.X-cx-6), cyan, gfx.Body)
	c.Text(kpEntry.Min.X+2, kpEntry.Max.Y+3, p.title(), white, gfx.Label)
	drawKeyFace(c, kpMatch, false)
	lines := wrapText(s, gfx.Body, kpMatch.Dx()-12)
	for i, l := range lines {
		if i == 3 {
			break
		}
		c.Text(kpMatch.Min.X+6, kpMatch.Min.Y+4+i*gfx.LineH(gfx.Body), l, white, gfx.Body)
	}
}

// wrapText splits s into lines of at most w pixels, at spaces.
func wrapText(s string, size, w int) []string {
	var out []string
	line := ""
	for _, word := range strings.Fields(s) {
		if line != "" && gfx.TextW(line+" "+word, size) > w {
			out = append(out, line)
			line = word
			continue
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	if line != "" {
		out = append(out, line)
	}
	return out
}

func (p *keypadPage) drawIdent(u *Unit, c *gfx.Canvas) {
	// entry with cursor
	kpEntry, kpMatch := u.kpGeom().entry, u.kpGeom().match
	c.FillRound(kpEntry, 3, entryBg)
	tx := kpEntry.Min.X + 4
	ty := kpEntry.Min.Y + (kpEntry.Dy()-gfx.LineH(gfx.Ident))/2
	shown := string(p.text)
	for i := 0; i <= len(shown) && i < identMax; i++ {
		ch := "_"
		if i < len(shown) {
			ch = shown[i : i+1]
		}
		w := gfx.TextW("W", gfx.Ident)
		if i == p.pos {
			c.Fill(image.Rect(tx-1, ty+2, tx+w-1, ty+gfx.LineH(gfx.Ident)-1), cyan)
			c.Text(tx, ty, ch, black, gfx.Ident)
		} else {
			c.Text(tx, ty, ch, cyan, gfx.Ident)
		}
		tx += w
	}
	m := p.match(u)
	sub := "Waypoint Identifier"
	if p.typed && m != nil {
		sub = m.Name
	}
	c.Text(kpEntry.Min.X+2, kpEntry.Max.Y+3, truncate(sub, gfx.Label, kpEntry.Dx()), white, gfx.Label)

	// best match: touch to take it
	drawKeyFace(c, kpMatch, false)
	if m != nil {
		c.Text(kpMatch.Min.X+8, kpMatch.Min.Y+6, m.Ident, white, gfx.Ident)
		c.Text(kpMatch.Min.X+8, kpMatch.Min.Y+34, truncate(m.Name, gfx.Body, kpMatch.Dx()-14), white, gfx.Body)
		drawIcon(c, kindIcon(m.Kind), image.Rect(kpMatch.Max.X-26, kpMatch.Min.Y+8, kpMatch.Max.X-8, kpMatch.Min.Y+26), false)
		u.hit(kpMatch, func() { u.back(); p.enter(u.DB.Complete(m, u.Procs)) })
	}
}

// drawKeys draws BKSP, ABC/123, the character keys, Space and Enter.
func (p *keypadPage) drawKeys(u *Unit, c *gfx.Canvas, m *navdb.Waypoint) {
	key := func(kr image.Rectangle, s string, size int, disabled bool, fn func()) {
		drawKeyFace(c, kr, false)
		col := white
		if disabled {
			col = dim
		}
		drawCaption(c, kr, s, col, size)
		if !disabled {
			u.hit(kr, fn)
		}
	}
	g := u.kpGeom()
	kpKeyH := g.keyH
	key(g.bksp, "BKSP\n<-", gfx.Body, false, p.backspace)
	key(g.abc, "ABC", gfx.Ident, !p.digits, func() { p.digits = false })
	key(g.num, "123", gfx.Ident, p.digits, func() { p.digits = true })

	rows, x0 := keyRows(u.setup.abcKeys)
	if p.digits {
		rows = []string{"123", "456", "789"}
		x0 = []int{227, 227, 227}
	}
	ys := g.ys
	for ri, row := range rows {
		for i := 0; i < len(row); i++ {
			kr := image.Rect(x0[ri]+i*kpPitch, ys[ri], x0[ri]+i*kpPitch+kpKeyW, ys[ri]+kpKeyH)
			ch := row[i]
			key(kr, row[i:i+1], gfx.Value, false, func() { p.typeChar(ch) })
		}
	}
	if p.digits {
		key(image.Rect(227+3*kpPitch, ys[1], 227+3*kpPitch+kpKeyW, ys[1]+kpKeyH), "0", gfx.Value, false, func() { p.typeChar('0') })
	}
	key(image.Rect(68, ys[2], 136, ys[2]+kpKeyH), "Space", gfx.Body, false, func() { p.typeChar(' ') })
	noEnter := !p.typed || m == nil && !p.mayFetch(u)
	if p.textEnter != nil {
		noEnter = strings.TrimSpace(string(p.text)) == ""
	}
	key(image.Rect(513, ys[2], 597, ys[2]+kpKeyH), "Enter", gfx.Ident, noEnter, func() { p.accept(u) })
}

// keyRows are the letter rows and their left edges: QWERTY (trainer
// default) or ABC (System - Setup Keyboard).
func keyRows(abc bool) ([]string, []int) {
	if abc {
		return []string{"ABCDEFGHIJ", "KLMNOPQRS", "TUVWXYZ"}, []int{68, 86, 140}
	}
	return []string{"QWERTYUIOP", "ASDFGHJKL", "ZXCVBNM"}, []int{68, 86, 140}
}

// truncate shortens s to fit w pixels.
func truncate(s string, size, w int) string {
	for len(s) > 0 && gfx.TextW(s, size) > w {
		s = s[:len(s)-1]
	}
	return s
}

func kindIcon(k navdb.Kind) icon {
	switch k {
	case navdb.Airport:
		return iconAirport
	case navdb.VOR:
		return iconVOR
	case navdb.NDB:
		return iconNDB
	case navdb.Intersection:
		return iconInt
	}
	return iconUser
}
