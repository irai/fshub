package unit

import (
	"image"
	"image/color"

	"github.com/irai/fshub/gns/gfx"
)

// ---- Home page ----

// tile is a key on the Home page (or a page of tiles such as Nearest).
type tile struct {
	label string
	icon  icon
	open  func(u *Unit) page // nil: function not in this version
	off   bool               // greyed out and ignores touches (trainer: equipment not installed)
}

// Home page tiles of the GTN 625 in the trainer's order, four per row.
var homeTiles = []tile{
	{"Map", iconMap, func(*Unit) page { return &mapPage{} }, false},
	{"Traffic", iconTraffic, func(*Unit) page { return &trafficPage{sel: -1} }, false},
	{"Terrain", iconTerrain, func(*Unit) page { return &terrainPage{} }, false},
	{"Weather", iconWeather, func(*Unit) page { return weatherMenu() }, false},
	{"Default\nNAV", iconDNav, func(*Unit) page { return &dnavPage{} }, false},
	{"Flight\nPlan", iconFPL, func(*Unit) page { return newFPLPage() }, false},
	{"PROC", iconProc, func(*Unit) page { return &procMainPage{} }, false},
	{"Nearest", iconNearest, func(*Unit) page { return &nearestMenu{} }, false},
	{"Waypoint\nInfo", iconWptInfo, func(u *Unit) page { return &wptMenu{} }, false},
	{"Services", iconServices, func(*Unit) page { return servicesMenu() }, false},
	{"Utilities", iconUtilities, func(*Unit) page { return &utilMenu{} }, false},
	{"System", iconSystem, func(*Unit) page { return &sysMenu{} }, false},
}

// Tile grid, measured from the trainer: four columns, two rows visible.
var (
	tileX = [4]int{75, 176, 278, 380}
	tileY = [2]int{31, 143}
)

const tileW, tileH = 87, 95

// tilePage is a scrolling grid of tiles: the Home page and the Nearest menu.
type tilePage struct {
	row  int // first visible row
	drag int // accumulated vertical drag
}

func (p *tilePage) rows(n int) int { return (n + 3) / 4 }

func (p *tilePage) scroll(n, tiles int) {
	p.row = clamp(p.row+n, 0, max(0, p.rows(tiles)-2))
}

func (p *tilePage) drawTiles(u *Unit, c *gfx.Canvas, r image.Rectangle, tiles []tile) {
	for vr := 0; vr < 2; vr++ {
		for col := 0; col < 4; col++ {
			i := (p.row+vr)*4 + col
			if i >= len(tiles) {
				continue
			}
			t := tiles[i]
			tr := image.Rect(tileX[col], tileY[vr], tileX[col]+tileW, tileY[vr]+tileH)
			drawKeyFace(c, tr, false)
			lines := len(splitLines(t.label))
			lh := gfx.LineH(gfx.Body)
			iconBottom := tr.Max.Y - 5 - lh*lines
			col := colorT(white)
			if t.off {
				col = dim
			}
			drawIcon(c, t.icon, image.Rect(tr.Min.X+12, tr.Min.Y+6, tr.Max.X-12, iconBottom-2), t.off)
			drawCaption(c, image.Rect(tr.Min.X, iconBottom, tr.Max.X, tr.Max.Y-4), t.label, col, gfx.Body)
			if t.off {
				continue
			}
			if t.open != nil {
				open := t.open
				u.hit(tr, func() { u.push(open(u)) })
			} else {
				label := t.label
				u.hit(tr, func() { u.push(&unavailablePage{name: label}) })
			}
		}
	}
	// scroll bar
	if n := p.rows(len(tiles)); n > 2 {
		track := image.Rect(r.Max.X-6, tileY[0], r.Max.X-4, tileY[1]+tileH)
		c.Fill(track, color.RGBA{60, 70, 80, 255})
		h := track.Dy() * 2 / n
		y := track.Min.Y + (track.Dy()-h)*p.row/(n-2)
		c.Fill(image.Rect(track.Min.X, y, track.Max.X, y+h), label)
	}
}

func (p *tilePage) upDown(u *Unit, tiles int) []*softKey {
	return []*softKey{
		{label: "Up", icon: iconUp, disabled: p.row == 0, fn: func() { p.scroll(-1, tiles) }},
		{label: "Down", icon: iconDown, disabled: p.row >= p.rows(tiles)-2, fn: func() { p.scroll(1, tiles) }},
	}
}

func (p *tilePage) dragTiles(dy, tiles int) {
	p.drag += dy
	for p.drag <= -tileH/2 {
		p.drag += tileH / 2
		p.scroll(1, tiles)
	}
	for p.drag >= tileH/2 {
		p.drag -= tileH / 2
		p.scroll(-1, tiles)
	}
}

type homePage struct{ tilePage }

func (p *homePage) title() string { return "Home" }

func (p *homePage) keys(u *Unit) frameKeys {
	return frameKeys{noBack: true, right: p.upDown(u, len(homeTiles))}
}

func (p *homePage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconHome, "Home")
	p.drawTiles(u, c, r, homeTiles)
}

func (p *homePage) knob(u *Unit, k Knob, n int)    { p.scroll(n, len(homeTiles)) }
func (p *homePage) drag(u *Unit, x, y, dx, dy int) { p.dragTiles(dy, len(homeTiles)) }

// ---- pages not in this version ----

type unavailablePage struct{ name string }

func (p *unavailablePage) title() string        { return p.name }
func (p *unavailablePage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *unavailablePage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	name := ""
	for _, l := range splitLines(p.name) {
		if name != "" {
			name += " "
		}
		name += l
	}
	drawTitle(c, r, iconNone, name)
	drawCaption(c, image.Rect(r.Min.X, r.Min.Y+40, r.Max.X, r.Max.Y-40), "Not available in this version", label, gfx.Body)
}

// ---- messages ----

type msgPage struct{}

func (p *msgPage) title() string        { return "Messages" }
func (p *msgPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *msgPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	drawTitle(c, r, iconMsg, "Messages")
	y := r.Min.Y + 30
	if len(u.msgs) == 0 {
		c.TextC(r.Min.X+r.Dx()/2, y+20, "No messages", label, gfx.Body)
		return
	}
	for i := len(u.msgs) - 1; i >= 0 && y < r.Max.Y-gfx.LineH(gfx.Body); i-- {
		c.Text(r.Min.X+10, y, u.msgs[i], white, gfx.Body)
		y += gfx.LineH(gfx.Body) + 6
	}
}
