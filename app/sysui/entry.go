package sysui

import (
	"image"
	"strings"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/cockpit"
)

// A setting that is typed (cockpit.KindEntry). Its button opens a field with
// keys under it, for a host with a touch screen only. A keyboard types into
// it too.

const (
	entryMax  = 8  // characters
	entryKeyH = 34 // a key, with its gap below
	entryTopH = 40 // the field's line
)

// entryRows are the on-screen keys. "<" deletes the last character.
var entryRows = []string{"ABCDEFGHIJKLM", "NOPQRSTUVWXYZ", "0123456789<"}

// entryH is the height an open entry adds to its setting.
var entryH = entryTopH + len(entryRows)*entryKeyH + 8

func (s *Screen) openEntry(id string) { s.set.entry, s.set.typed = id, "" }

// typeEntry types a key's name into the open entry and reports whether it
// took it.
func (s *Screen) typeEntry(name string) bool {
	switch {
	case name == "Escape":
		s.openEntry("")
	case name == "Enter":
		s.setEntry()
	case name == "Backspace" || name == "<":
		if n := len(s.set.typed); n > 0 {
			s.set.typed = s.set.typed[:n-1]
		}
	case len(name) == 1 && (name[0] >= 'A' && name[0] <= 'Z' || name[0] >= '0' && name[0] <= '9'):
		if len(s.set.typed) < entryMax {
			s.set.typed += name
		}
	default:
		return false
	}
	s.dirty = true
	return true
}

// setEntry sets the setting to what was typed. Nothing typed changes nothing:
// Clear is a button of its own.
func (s *Screen) setEntry() {
	if s.set.typed != "" {
		s.change(s.set.entry, s.set.typed)
		// the host shows the value its own way ("YSBK Bankstown")
		delete(s.set.pending, s.set.entry)
		s.openEntry("")
	}
}

// drawEntry draws the open entry of a setting in r.
func (s *Screen) drawEntry(c *gfx.Canvas, r image.Rectangle, it cockpit.Setting) {
	id := "set:" + it.ID
	x := s.button(c, id+":set", r.Max.X, r.Min.Y, "Set", true, s.setEntry) - 8
	x = s.button(c, id+":cancel", x, r.Min.Y, "Cancel", false, func() { s.openEntry("") }) - 8
	if it.On {
		x = s.button(c, id+":clear", x, r.Min.Y, "Clear", false, func() { s.openEntry(""); s.change(it.ID, ""); delete(s.set.pending, it.ID) }) - 8
	}
	box := image.Rect(r.Min.X, r.Min.Y, max(r.Min.X+100, min(x, r.Min.X+200)), r.Min.Y+30)
	c.FillRound(box, 6, colGround)
	c.RoundRect(box, 6, 1, colText)
	mid(c, box.Min.X+10, box, s.set.typed, colText, gfx.UIText)
	cx := box.Min.X + 11 + gfx.TextW(s.set.typed, gfx.UIText)
	c.Fill(image.Rect(cx, box.Min.Y+7, cx+1, box.Max.Y-7), colText)

	pitch := r.Dx() / len(entryRows[0])
	for i, row := range entryRows {
		y := r.Min.Y + entryTopH + i*entryKeyH
		for j, ch := range strings.Split(row, "") {
			k := image.Rect(r.Min.X+j*pitch, y, r.Min.X+(j+1)*pitch-4, y+entryKeyH-4)
			label := ch
			if ch == "<" {
				label = "Delete"
				k.Max.X += 2 * pitch
			}
			kid := id + ":key:" + ch
			bg := colRow
			if s.press == kid {
				bg = colPressed
			}
			c.FillRound(k, 6, bg)
			c.RoundRect(k, 6, 1, colEdge)
			mid(c, k.Min.X+(k.Dx()-gfx.TextW(label, gfx.UIText))/2, k, label, colText, gfx.UIText)
			s.add(c, kid, k, func() { s.typeEntry(ch) })
		}
	}
}
