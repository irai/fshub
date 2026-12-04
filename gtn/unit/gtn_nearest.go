package unit

import (
	"image"
	"strings"

	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- GTN Nearest ARTCC, FSS, WX FREQ and Airspace (trainer layout) ----

// gtnFreqTitles are the GTN's titles of the nearest frequency lists.
var gtnFreqTitles = [...]string{"Nearest ARTCC", "Nearest FSS", "Nearest WX FREQ"}

// nfFreqKey is the frequency key of a nearest frequency row.
func nfFreqKey(rr image.Rectangle) image.Rectangle {
	return image.Rect(nrstDivX+5, rr.Min.Y+3, rr.Max.X-3, rr.Max.Y-3)
}

// drawGTN draws a nearest frequency list as the trainer's GTN does: the
// centre or station name (WX FREQ: the airport key), distance and bearing,
// and a frequency key that loads COM standby, or Multiple FREQ.
func (p *nearestFreqPage) drawGTN(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	disX := nrstRow.Min.X + nrstIdent + 56
	drawNearestTitle(c, r, iconFreq, p.title(), "DIS / BRG", "Frequency", disX)
	if !u.state.Valid {
		drawCaption(c, r, "No GPS Position", yellow, gfx.Body)
		return
	}
	p.update(u)
	if len(p.rows) == 0 {
		drawNone(c, r)
		return
	}
	p.top = clamp(p.top, 0, max(0, len(p.rows)-nrstRows))
	for i := 0; i < nrstRows && p.top+i < len(p.rows); i++ {
		row := p.rows[p.top+i]
		rr := nrstRow.Add(image.Pt(0, i*nrstPitch))
		c.FillRound(rr, 6, black)
		c.RoundRect(rr, 6, 1, keyRim)
		nr := image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+nrstIdent, rr.Max.Y)
		if p.kind == freqWX {
			drawKeyFace(c, nr, false)
			c.Text(nr.Min.X+7, nr.Min.Y+5, row.name, white, gfx.Ident)
			c.Text(nr.Min.X+7, nr.Min.Y+38, truncate(row.apt.Name, gfx.Label, nrstIdent-12), white, gfx.Label)
			drawIcon(c, iconAirport, image.Rect(nr.Max.X-26, nr.Min.Y+8, nr.Max.X-8, nr.Min.Y+26), false)
			apt := row.apt
			u.hit(nr, func() { u.push(u.wptInfoPage(apt)) })
		} else {
			c.Text(nr.Min.X+7, nr.Min.Y+8, truncate(row.name, gfx.Ident, nrstIdent-12), white, gfx.Ident)
			c.VLine(nr.Max.X, rr.Min.Y+6, rr.Max.Y-7, keyRim)
		}
		drawValueUnit(c, disX, rr.Min.Y+6, u.fmtDist(row.disNM), u.distU(), white, gfx.Ident, 1)
		drawValueUnit(c, disX+10, rr.Min.Y+34, u.fmtAngle(row.brg, magVar(u, row.apt)), "°", white, gfx.Ident, 1)
		drawBearingArrow(c, disX-34, rr.Min.Y+46, row.brg-u.state.TrackTrue, cyan)
		fr := nfFreqKey(rr)
		if len(row.freqs) > 1 {
			idx := p.top + i
			u.bigKey(c, fr, &softKey{label: "Multiple\nFREQ", fn: func() { p.pick = idx }})
			continue
		}
		f := row.freqs[0]
		drawKeyFace(c, fr, false)
		cx := fr.Min.X + fr.Dx()/2
		if p.kind == freqWX {
			// trainer: the frequency with its type under it, right
			c.TextC(cx, fr.Min.Y+6, navdb.FormatMHz(f.KHz()), white, gfx.Ident)
			c.TextR(fr.Max.X-6, fr.Max.Y-gfx.LineH(gfx.Body)-2, strings.ToUpper(f.Type), white, gfx.Body)
		} else {
			c.TextC(cx, fr.Min.Y+(fr.Dy()-gfx.LineH(gfx.Ident))/2, navdb.FormatMHz(f.KHz()), white, gfx.Ident)
		}
		k := f.KHz()
		u.hit(fr, func() { u.setStby(k) })
	}
	if p.pick >= 0 && p.pick < len(p.rows) {
		p.drawPickGTN(u, c, r, p.rows[p.pick])
	}
}

// drawPickGTN is the Multiple FREQ window: "<name> Frequencies" with the
// facility's frequencies, each a key that loads COM standby (the trainer's
// frequency windows). Back closes it.
func (p *nearestFreqPage) drawPickGTN(u *Unit, c *gfx.Canvas, r image.Rectangle, row freqRow) {
	c.Shade(r, shadeBehind)
	u.block(r)
	wr := image.Rect(r.Min.X+40, r.Min.Y+4, r.Max.X-40, r.Max.Y-4)
	c.FillRound(wr, 8, black)
	c.RoundRect(wr, 8, 1, keyRim)
	c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+4, row.name+" Frequencies", white, gfx.Body)
	for i, f := range row.freqs {
		if i == 3 {
			break
		}
		rr := image.Rect(wr.Min.X+8, wr.Min.Y+26+i*70, wr.Max.X-8, wr.Min.Y+92+i*70)
		c.RoundRect(rr, 5, 1, keyRim)
		name := strings.TrimSpace(f.Desc)
		if name == "" {
			name = f.Type
		}
		c.Text(rr.Min.X+8, rr.Min.Y+(rr.Dy()-gfx.LineH(gfx.Ident))/2, truncate(titleCase(name), gfx.Ident, rr.Dx()-130), white, gfx.Ident)
		kr := image.Rect(rr.Max.X-110, rr.Min.Y+4, rr.Max.X-4, rr.Max.Y-4)
		drawKeyFace(c, kr, false)
		k := f.KHz()
		c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+(kr.Dy()-gfx.LineH(gfx.Ident))/2, navdb.FormatMHz(k), white, gfx.Ident)
		u.hit(kr, func() { u.setStby(k); p.pick = -1 })
	}
}

// airspaceBadge is the short class text in a nearest airspace row's
// symbol ("CL D").
func airspaceBadge(k airspace.Class) string {
	switch k {
	case airspace.ClassA, airspace.ClassB, airspace.ClassC, airspace.ClassD, airspace.ClassE:
		return "CL " + strings.TrimPrefix(k.String(), "Class ")
	case airspace.ClassRestricted:
		return "R"
	case airspace.ClassProhibited:
		return "P"
	case airspace.ClassDanger:
		return "D"
	case airspace.ClassMOA:
		return "MOA"
	}
	s := k.String()
	if len(s) > 4 {
		s = s[:4]
	}
	return s
}
