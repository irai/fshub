package gdu1210

import (
	"image"
	"image/color"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// Alert annunciations on the PFD, at the lower left of the attitude
// display: TRAFFIC in black on yellow for a traffic advisory (PG section
// 7), TERRAIN in black on yellow for a terrain caution and in white on red
// for a warning (PG 8-22).
var (
	annTraffic = image.Rect(124, 296, 212, 322)
	annTerrain = image.Rect(124, 326, 212, 352)
)

func drawAnnunciations(c *gfx.Canvas, st state) {
	box := func(r image.Rectangle, text string, bg, fg color.Color) {
		c.Fill(r, bg)
		c.TextC((r.Min.X+r.Max.X)/2, r.Min.Y+(r.Dy()-gfx.LineH(efis.Body))/2, text, fg, efis.Body)
	}
	if st.tas > 0 {
		box(annTraffic, "TRAFFIC", efis.Yellow, efis.Black)
	}
	switch st.terrainLevel {
	case efis.TerrainCaution:
		box(annTerrain, "TERRAIN", efis.Yellow, efis.Black)
	case efis.TerrainWarning:
		box(annTerrain, "TERRAIN", efis.Red, efis.White)
	}
}
