package sysui

import (
	"fmt"
	"image"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/cockpit"
)

// Band is a full-width part of the Data page: one kind of data, with a
// switch for it and for each of its sources.
type Band struct {
	ID          string // of its switch
	Title, Note string
	On          bool
	State       string // how it is doing, after the note
	Bad         bool   // State says something is wrong
	Off         string // what is lost while it is off
	Sources     []BandSource
	None        string            // said with no source to show
	Users       []string          // the panels that use it
	Credits     []string          // copyright and credits, a line each
	Items       []cockpit.Setting // settings of its own, after the sources
}

// BandSource is one source of a Band's data.
type BandSource struct {
	ID    string // of its switch
	Title string
	Where string // what it gives, and where it is
	State string
	Bad   bool
	On    bool
	// Button is something to do about the source, "" for nothing. A press
	// sets ButtonID.
	Button, ButtonID string
}

// Sizes of a band.
const (
	bandHeadH   = 50
	bandLabelW  = 104 // the column with "Sources", "Used by"...
	bandSourceH = 48
	bandChipH   = 26
	bandCredits = 3 // credit lines shown before "Show all"
)

// drawBand draws a band between left and right from y, and returns where it
// ends.
func (s *Screen) drawBand(c *gfx.Canvas, left, right, y int, b *Band) int {
	x0, x1 := left+24, right-24
	on := s.shownAs(b.ID, onOff(b.On)) == "1"

	head := image.Rect(left, y, right, y+bandHeadH)
	c.Fill(head, colCard)
	c.Fill(image.Rect(left, y, right, y+1), colLine)
	id := "set:" + b.ID
	r := drawToggle(c, x1, head, on, false) - 12
	state := b.State
	if on != b.On {
		state = "" // the host has not said yet
	}
	s.add(c, id, image.Rect(r, head.Min.Y, x1+6, head.Max.Y), func() { s.change(b.ID, onOff(!on)) })
	name := colText
	if !on {
		name = colMuted
	}
	mid(c, x0, head, b.Title, name, gfx.UITitle)
	nx := x0 + gfx.TextW(b.Title, gfx.UITitle) + 14
	note := clip(b.Note, gfx.UISmall, r-nx-gfx.TextW(state, gfx.UISmall)-24)
	mid(c, nx, head, note, colMuted, gfx.UISmall)
	drawState(c, nx+gfx.TextW(note, gfx.UISmall), r, head, state, b.Bad)
	y = head.Max.Y + 14

	bx := x0 + bandLabelW
	label := func(t string, dy int) { c.Text(x0, y+dy, t, colMuted, gfx.UISmall) }
	if !on && b.Off != "" {
		label("While off", 0)
		for _, l := range wrap(b.Off, gfx.UISmall, x1-bx) {
			c.Text(bx, y, l, colText, gfx.UISmall)
			y += noteLineH
		}
		y += 12
	}

	label("Sources", 14)
	if len(b.Sources) == 0 {
		y = para(c, bx, y+14, x1, b.None) + 14
	} else {
		c.FillRound(image.Rect(bx, y, x1, y+len(b.Sources)*bandSourceH), 8, colCard)
		for i, src := range b.Sources {
			row := image.Rect(bx, y, x1, y+bandSourceH)
			if i > 0 {
				c.Fill(image.Rect(bx+14, y, x1-14, y+1), colLine)
			}
			s.drawBandSource(c, row, src, on)
			y = row.Max.Y
		}
		y += 14
	}

	if on && len(b.Items) > 0 {
		label("Settings", 9)
		y = s.drawItems(c, bx, x1, y, b.Items) + 14
	}

	label("Used by", 5)
	if len(b.Users) == 0 {
		c.Text(bx, y+5, "No panel that is on", colMuted, gfx.UISmall)
		y += bandChipH
	} else {
		x := bx
		for _, u := range b.Users {
			w := gfx.TextW(u, gfx.UISmall) + 20
			if x > bx && x+w > x1 {
				x, y = bx, y+bandChipH+6
			}
			chip := image.Rect(x, y, x+w, y+bandChipH)
			c.FillRound(chip, 6, colRaised)
			mid(c, x+10, chip, u, name, gfx.UISmall)
			x += w + 6
		}
		y += bandChipH
	}
	y += 14

	if len(b.Credits) > 0 {
		label("Copyright", 0)
		list, more := b.Credits, 0
		if n := len(list); n > bandCredits+1 && !s.set.credits[b.ID] {
			list, more = list[:bandCredits], n
		}
		for _, l := range list {
			y = para(c, bx, y, x1, l)
		}
		if more > 0 {
			t := fmt.Sprintf("Show all %d credits", more)
			s.link(c, "credits:"+b.ID, bx+gfx.TextW(t, gfx.UISmall), image.Rect(bx, y, x1, y+24), t, func() {
				if s.set.credits == nil {
					s.set.credits = map[string]bool{}
				}
				s.set.credits[b.ID] = true
			})
			y += 24
		}
	}
	return y + 18
}

// drawBandSource draws a source in r. With the band off its switch keeps its
// place, dimmed: it says what the source will be when the band is on again.
func (s *Screen) drawBandSource(c *gfx.Canvas, r image.Rectangle, src BandSource, bandOn bool) {
	id := "set:" + src.ID
	if s.press == id {
		c.FillRound(r, 8, colRaised)
	}
	on := s.shownAs(src.ID, onOff(src.On)) == "1"
	x0, x1 := r.Min.X+14, r.Max.X-14
	right := drawToggle(c, x1, r, on, !bandOn) - 12
	state := src.State
	if on != src.On {
		state = "" // the host has not said yet
	}
	if src.Button != "" {
		// after the row's own, so that a press on it is not the switch
		bid := "set:" + src.ID + ":" + src.ButtonID
		defer func(x int) {
			s.button(c, bid, x, r.Min.Y+(r.Dy()-30)/2, src.Button, false, func() { s.change(src.ButtonID, "1") })
		}(right)
		right -= gfx.TextW(src.Button, gfx.UIText) + 28 + 16
	}
	col := colText
	if !on || !bandOn {
		col = colMuted
	}
	line := r
	if src.Where != "" {
		line = image.Rect(r.Min.X, r.Min.Y+3, r.Max.X, r.Min.Y+27)
	}
	drawNameState(c, x0, right, line, src.Title, col, state, src.Bad)
	if src.Where != "" {
		c.Text(x0, r.Min.Y+26, clip(src.Where, gfx.UISmall, right-x0), colMuted, gfx.UISmall)
	}
	s.add(c, id, r, func() { s.change(src.ID, onOff(!on)) })
}
