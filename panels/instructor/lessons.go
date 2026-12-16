package instructor

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/instructor/coach"
	"github.com/irai/fshub/panels/ui"
)

// drawLessons draws what can be flown: the flight plan, and the lessons.
func (p *Panel) drawLessons(c *gfx.Canvas) {
	v := &p.m.v
	const bottom = 645
	p.scrolled(c, "lessons", image.Rect(left, bodyTop, right, bottom), func(c *gfx.Canvas, y int) int {
		// "Fly your plan"
		r := image.Rect(left, y, right, y+92)
		card(c, r)
		flying := v.Run != nil && v.Flight != nil
		if flying {
			c.RoundRect(r, 8, 1, ui.Bus)
		}
		btn := image.Rect(r.Max.X-127, r.Min.Y+24, r.Max.X-17, r.Min.Y+68)
		x := btn.Min.X - 16
		switch {
		case flying:
			p.btn(c, "stop", btn, "Stop", ui.Plain, p.stop)
			x = ui.Right(c, x, btn, "Flying", ui.OK, gfx.UIText) - 16
		case v.Plan.Ready:
			t := "Start"
			if v.Plan.Stopped {
				t = "Fly it again"
			}
			p.btn(c, "fly-plan", btn, t, ui.Primary, p.flyPlan)
		default:
			p.btn(c, "fly-plan", btn, "Start", ui.Off, nil)
		}
		w := x - r.Min.X - 17
		c.Text(r.Min.X+17, r.Min.Y+14, "Fly your plan", ui.Text, gfx.UITitle)
		route := "No flight plan yet. Load one in a navigator."
		if v.Plan.Ready {
			route = v.Plan.Route
		}
		c.Text(r.Min.X+17, r.Min.Y+38, ui.Clip(route, gfx.UIText, w), ui.Soft, gfx.UIText)
		c.Text(r.Min.X+17, r.Min.Y+61, ui.Clip("From the navigator. Starts by itself when a plan is loaded, and follows it leg by leg.", gfx.UISmall, w), ui.Muted, gfx.UISmall)
		y = r.Max.Y + 18

		c.Text(left, y, "Scripted lessons", ui.Muted, gfx.UISmall)
		y += 28
		for _, l := range v.Lessons {
			y = p.drawLesson(c, y, l) + 10
		}
		for _, n := range v.Notes {
			y = para(c, left, y+4, right-left-12, n, ui.Fault, gfx.UISmall)
		}
		return y
	})
	br := image.Rect(right-183, bottom+12, right, bodyEnd)
	dir := p.coach.Dir()
	st := ui.Plain
	if dir == "" {
		st = ui.Off
	}
	p.btn(c, "folder", br, "Open the lessons folder", st, p.openFolder)
	ui.Mid(c, left, br, ui.Clip("Put lesson files in the lessons folder. They appear here by themselves, or with what is wrong in them.", gfx.UISmall, br.Min.X-left-16), ui.Muted, gfx.UISmall)
}

// drawLesson draws one lesson and returns where it ends.
func (p *Panel) drawLesson(c *gfx.Canvas, y int, l coach.LessonView) int {
	run := p.m.v.Run
	flying := run != nil && p.m.v.Flight == nil && run.ID == l.ID
	const chipH = 36
	x0 := left + 16
	// the parts wrap, so their rows give the height
	type chip struct {
		r  image.Rectangle
		pt coach.PartView
	}
	var chips []chip
	cx, cy := x0+gfx.TextW("Start at", gfx.UISmall)+10, y+68
	for _, pt := range l.Parts {
		w := gfx.TextW(pt.Title, gfx.UISmall) + 26
		if cx+w > right-16 && len(chips) > 0 {
			cx, cy = x0+gfx.TextW("Start at", gfx.UISmall)+10, cy+chipH+6
		}
		chips = append(chips, chip{image.Rect(cx, cy, min(cx+w, right-16), cy+chipH), pt})
		cx += w + 8
	}
	r := image.Rect(left, y, right, cy+chipH+14)
	card(c, r)
	if flying {
		c.RoundRect(r, 8, 1, ui.Bus)
	}
	btn := image.Rect(r.Max.X-126, r.Min.Y+14, r.Max.X-16, r.Min.Y+58)
	x := btn.Min.X - 30
	if flying {
		p.btn(c, "stop:"+l.ID, btn, "Stop", ui.Plain, p.stop)
		x = ui.Right(c, btn.Min.X-16, btn, "Flying", ui.OK, gfx.UIText) - 16
	} else {
		p.btn(c, "start:"+l.ID, btn, "Start", ui.Primary, func() { p.startLesson(l) })
		if !l.User && p.coach.Dir() != "" {
			x = p.link(c, "copy:"+l.ID, x, btn, "Save a copy", func() { p.saveCopy(l.ID) }) - 16
		}
	}
	c.Text(x0, r.Min.Y+14, ui.Clip(l.Title, gfx.UITitle, x-x0), ui.Text, gfx.UITitle)
	sum := strings.TrimSuffix(l.Summary, ".")
	if sum != "" {
		sum += ". "
	}
	if l.User {
		sum += "Your lesson, from the lessons folder."
	} else {
		sum += "Built in."
	}
	c.Text(x0, r.Min.Y+40, ui.Clip(sum, gfx.UISmall, x-x0), ui.Muted, gfx.UISmall)
	if len(chips) > 0 {
		ui.Mid(c, x0, chips[0].r, "Start at", ui.Muted, gfx.UISmall)
	}
	for i, ch := range chips {
		id := "part:" + l.ID + ":" + ch.pt.ID
		on := p.part[l.ID] == ch.pt.ID || i == 0 && p.part[l.ID] == ""
		bg, edge := ui.Raised, ui.Edge
		if on {
			bg, edge = ui.RowUsed, ui.Bus
		}
		if p.screen.press == id {
			bg = ui.Pressed
		}
		c.FillRound(ch.r, 6, bg)
		c.RoundRect(ch.r, 6, 1, edge)
		ui.Centre(c, ch.r, ui.Clip(ch.pt.Title, gfx.UISmall, ch.r.Dx()-12), ui.Text, gfx.UISmall)
		p.add(c, id, ch.r, func() { p.part[l.ID] = ch.pt.ID })
	}
	return r.Max.Y
}

func (p *Panel) startLesson(l coach.LessonView) {
	if err := p.coach.Start(l.ID, p.part[l.ID]); err != nil {
		p.say(true, sentence(err.Error()))
		return
	}
	p.open(tabFly)
}

func (p *Panel) saveCopy(id string) {
	name, err := p.coach.SaveCopy(id)
	if err != nil {
		p.say(true, sentence(err.Error()))
		return
	}
	p.say(false, "Saved as "+filepath.Base(name)+" in the lessons folder. Change it there.")
	p.mAt = p.mAt.Add(-refreshEvery)
}

// openFolder shows the lessons folder on this host's desktop.
func (p *Panel) openFolder() {
	dir := p.coach.Dir()
	p.do("", func(context.Context, bus.Port) (string, error) {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", err
		}
		return showFolder(dir)
	})
}

// showFolder opens dir in the desktop's file manager. Without a desktop it
// says where the folder is.
var showFolder = func(dir string) (string, error) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer.exe", dir)
	case "darwin":
		cmd = exec.Command("open", dir)
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return fmt.Sprintf("The lessons folder is %s", dir), nil
		}
		cmd = exec.Command("xdg-open", dir)
	}
	if err := cmd.Start(); err != nil {
		return "", errors.New("the lessons folder is " + dir)
	}
	go cmd.Wait()
	return "", nil
}
