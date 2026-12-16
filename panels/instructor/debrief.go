package instructor

import (
	"fmt"
	"image"
	"math"
	"path/filepath"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/instructor/coach"
	"github.com/irai/fshub/panels/ui"
)

// drawDebrief draws how the lesson was flown.
func (p *Panel) drawDebrief(c *gfx.Canvas) {
	d := p.m.v.Debrief
	if d == nil {
		r := image.Rect(left, bodyTop, right, bodyEnd)
		card(c, r)
		c.Text(r.Min.X+28, r.Min.Y+150, "Nothing flown yet", ui.Text, gfx.UIHead)
		c.Text(r.Min.X+28, r.Min.Y+194, "Fly your plan or a lesson, and its debrief appears here.", ui.Soft, gfx.UIText)
		return
	}
	p.drawScore(c, image.Rect(left, bodyTop, 376, bodyEnd), d)
	p.drawGraph(c, image.Rect(388, bodyTop, right, bodyEnd), d)
}

// span is a duration for a table: "4:20".
func span(sec float64) string { return clock(sec) }

// words is a duration in words: "24 min 10 s".
func words(sec float64) string {
	s := int(math.Round(sec))
	switch {
	case s < 60:
		return fmt.Sprintf("%d s", s)
	case s%60 == 0:
		return fmt.Sprintf("%d min", s/60)
	}
	return fmt.Sprintf("%d min %d s", s/60, s%60)
}

// partScore is a part of the lesson in the debrief's table.
type partScore struct {
	name          string
	sec, out      float64
	alt, trk, pth float64
	checked       bool
}

// byPart sums the steps of each part, in the order flown.
func byPart(d *coach.Debrief) []partScore {
	var out []partScore
	for _, s := range d.Steps {
		i := 0
		for i < len(out) && out[i].name != s.Part {
			i++
		}
		if i == len(out) {
			out = append(out, partScore{name: s.Part})
		}
		o := &out[i]
		o.sec += s.Seconds
		if !s.Checked {
			continue
		}
		o.checked = true
		o.out += s.OutSeconds
		o.alt, o.trk, o.pth = math.Max(o.alt, s.MaxAltFt), math.Max(o.trk, s.MaxTrackNM), math.Max(o.pth, s.MaxPathFt)
	}
	return out
}

// worst is the largest deviations of a part, in words.
func (s partScore) worst() []string {
	var w []string
	if s.pth > 0 {
		w = append(w, fmt.Sprintf("%.0f ft off path", s.pth))
	}
	if s.alt > 0 {
		w = append(w, fmt.Sprintf("%.0f ft off level", s.alt))
	}
	if s.trk > 0 {
		w = append(w, fmt.Sprintf("%.1f NM off track", s.trk))
	}
	if len(w) == 0 {
		w = []string{"–"}
	}
	return w
}

func (p *Panel) drawScore(c *gfx.Canvas, r image.Rectangle, d *coach.Debrief) {
	card(c, r)
	x0, x1 := r.Min.X+16, r.Max.X-16
	y := r.Min.Y + 16
	if d.Seconds > 0 {
		col := ui.OK
		if d.Score < 90 {
			col = ui.Fault
		}
		if d.Score < 70 {
			col = ui.Urgent
		}
		c.Text(x0, y, fmt.Sprintf("%d%%", d.Score), col, gfx.UIHuge)
		c.Text(x0, y+56, "within limits, of "+words(d.Seconds)+" checked", ui.Muted, gfx.UIText)
	} else {
		c.Text(x0, y+6, "Not scored", ui.Text, gfx.UIHead)
		c.Text(x0, y+56, "Nothing was checked yet.", ui.Muted, gfx.UIText)
	}
	y += 86
	by := r.Max.Y - 60
	p.scrolled(c, "score", image.Rect(x0, y, r.Max.X-4, by-10), func(c *gfx.Canvas, y int) int {
		if d.Seconds > 0 {
			y = para(c, x0, y, x1-x0, d.Summary, ui.Text, gfx.UIText) + 12
		}
		cols := [4]int{x0, x0 + 110, x0 + 168, x0 + 228}
		for i, t := range []string{"Part", "Time", "Outside", "Worst"} {
			c.Text(cols[i], y, t, ui.Muted, gfx.UISmall)
		}
		y += 24
		for _, s := range byPart(d) {
			w := s.worst()
			h := max(36, len(w)*18+16)
			row := image.Rect(x0, y, x1, y+h)
			c.Fill(image.Rect(x0, y, x1, y+1), ui.Line)
			ui.Mid(c, cols[0], row, ui.Clip(s.name, gfx.UISmall, 102), ui.Text, gfx.UISmall)
			ui.Mid(c, cols[1], row, span(s.sec), ui.Text, gfx.UISmall)
			t, col := "None", color(ui.Text)
			switch {
			case !s.checked:
				t, col = "–", ui.Muted
			case s.out > 0:
				t, col = span(s.out), ui.Fault
			}
			ui.Mid(c, cols[2], row, t, col, gfx.UISmall)
			ty := y + (h-18*len(w))/2
			for _, l := range w {
				c.Text(cols[3], ty, ui.Clip(l, gfx.UISmall, x1-cols[3]), ui.Text, gfx.UISmall)
				ty += 18
			}
			y += h
		}
		return y
	})
	st := ui.Plain
	if p.debriefs == "" {
		st = ui.Off
	}
	p.btn(c, "save-debrief", image.Rect(x0, by, x0+156, by+44), "Save the debrief", st, func() {
		name, err := p.coach.SaveDebrief(p.debriefs)
		if err != nil {
			p.say(true, sentence(err.Error()))
			return
		}
		p.say(false, "Saved: "+filepath.Join(filepath.Base(p.debriefs), filepath.Base(name))+" in fshub's folder.")
	})
	t := "Fly it again"
	if p.coach.ApproachPlate() != nil {
		t = "Fly the approach again"
	}
	p.btn(c, "again", image.Rect(x0+164, by, x1, by+44), t, ui.Primary, func() { p.again(d.LessonID) })
}

// again sets the lesson up to be flown again: with an approach, on the
// Position page before its final approach fix; else the lesson from its
// start.
func (p *Panel) again(lesson string) {
	if ap := p.coach.ApproachPlate(); ap != nil && p.env != nil && p.env.DB != nil && p.m.canMove {
		if ws := p.env.DB.Find(ap.Airport, p.m.a.pos); len(ws) > 0 {
			p.placeAt(ws[0])
			p.usePreset(beforeFAF)
			p.open(tabPosition)
			p.say(false, "Move the aircraft, then fly the approach from here.")
			return
		}
	}
	if err := p.coach.Start(lesson, p.part[lesson]); err == nil {
		p.open(tabFly)
		return
	}
	p.flyPlan()
}
