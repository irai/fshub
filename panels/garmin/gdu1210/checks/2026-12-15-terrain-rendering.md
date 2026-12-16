# Check record: terrain rendering (2026-12-15)

Terrain looked like blocks. The maps filled 8-pixel squares with one
colour each, the relative terrain edges were stair steps, and synthetic
vision (SVT) was 8-pixel blocks with no relief. Every unit now draws
terrain through one shared renderer, `gns/terrain/relief`:

- **Maps** (`relief.Map`): heights on a grid 3 to 6 pixels apart, mixed
  at every screen pixel. Colour band edges are anti-aliased. The ground
  is lit from the top left of the screen (hill shading): full strength
  on topographic maps, light on relative terrain. At long range each grid
  point is the mean of four heights, so the shading does not speckle.
- **Terrain displays** draw conservatively: each grid point takes the
  highest of the points round it, and at long range the highest of its
  four heights, so a peak is never smoothed below the aircraft. The GTN
  and GNS still use the database's highest terrain per cell
  (`terrain.DB.MaxNear`) at wide ranges.
- **SVT** (`relief.View`): each screen column is a bearing. Terrain is
  looked up near to far and the rows up to each height are filled. A
  nearer hill hides the ground behind it, high ground stands above the
  horizon, ridge lines are smooth, slopes are lit, and distant terrain
  fades. Far terrain is read from a height pyramid (coarser, averaged
  grids further out), which keeps far columns from streaking.
- **Kept between frames** (`relief.Cache`, one per display): a map's
  terrain is kept as a layer and laid back on the screen until the map
  has moved half a pixel, turned 0.2°, the altitude has changed 20 ft
  (relative maps), or 2 seconds have passed (so newly loaded tiles show).
  SVT keeps its height pyramid while the aircraft is within 0.15 NM of
  where it was built, for up to 2 seconds. A kept map looks as a fresh one
  does, to within one level of a colour channel.

## Sources

- TXi Pilot's Guide, 190-01717-10 Rev. T: 4-13 (SVT), section 5 (map
  topographic shading), section 8 (relative terrain colours).
- GI 275 Pilot's Guide: Map (topographic shading) and Terrain pages.
- GTN 625/635/650 Pilot's Guide 10.4 and 500W Pilot's Guide pp. 43-50:
  relative terrain colours (red above or within 100 ft below, yellow 100
  to 1000 ft below).
- No new trainer observation. The colour bands and their thresholds are
  unchanged. Hill shading and the smooth drawing are our own look.

## Evidence

- `go build ./...`, `go vet ./...`, `go test ./...`.
- `go test ./gns/terrain/relief/`: band edges and anti-aliasing, a lone
  peak narrower than the grid still drawn in conservative mode, no data
  leaves the canvas, `In` limits the area, hill shading direction, and
  SVT drawing ground below the horizon and a ridge above it. The cache
  tests: a kept map matches `Map.Draw` and looks up no terrain; a map is
  drawn again after each change above and kept after smaller ones; two
  views in one place are kept apart; SVT's kept heights draw the same view
  as fresh ones.
- `TestTerrainScreens` (`panels/garmin/gdu1210/terrain_test.go`) draws the
  map at 2, 20 and 80 NM, the terrain page at 5 and 20 NM, the HSI map's
  relative terrain and SVT level, high and banked over a synthetic ridged
  terrain. Screens before and after looked at with `GDU_SCREENSHOTS`. GI
  275 map, terrain and HSI map pages, GTN terrain page (360° and arc, 10
  and 20 NM) and GNS TERRAIN page looked at the same way.
- Not run in the app with real terrain tiles.

## Frame time

`BenchmarkTerrain` (GDU 1210, 1280 x 800 at 1x, synthetic SRTM3 tiles,
i7-13700K), best of three runs. *Before* is the old block renderer.
*Fresh* draws everything each frame. *First* is a frame that draws a
map's terrain to keep. *Kept* is the aircraft still.
*Cruise* is 120 knots and 500 fpm, and *turn* a standard-rate turn, with
a frame every 200 ms:

| Screen | Before | Fresh | First | Kept | Cruise | Turn |
|---|---|---|---|---|---|---|
| Home page, SVT on | 8.1 ms | 10.9 ms | 12.2 ms | 7.9 ms | 8.2 ms | 8.5 ms |
| Home page, SVT off (HSI map TOPO) | 6.3 ms | 4.9 ms | 6.1 ms | 3.3 ms | 3.5 ms | 3.8 ms |
| Map page, 20 NM | 7.8 ms | 17.5 ms | 23.5 ms | 8.3 ms | 9.3 ms | 11.4 ms |
| Map page, 20 NM, SVT off | | 11.5 ms | 16.9 ms | 3.6 ms | 4.6 ms | 6.9 ms |
| Map page, 80 NM | 9.1 ms | 16.4 ms | 20.8 ms | 8.0 ms | 8.9 ms | 9.3 ms |
| Terrain page | 7.6 ms | 17.8 ms | 23.0 ms | 8.1 ms | 9.1 ms | 11.5 ms |
| Terrain page, SVT off | | 11.9 ms | 16.6 ms | 3.5 ms | 4.6 ms | 6.9 ms |

A map's terrain costs about 8 ms drawn fresh, 13 ms drawn to keep, and
about 1 ms a frame kept, turned or moved. The kept layer reaches beyond
the map: as far as the map can show turned 8° about the aircraft and
moved 3 pixels. Each frame lays it back moved by whole pixels, or, once
the map has turned more than 0.2°, turned and moved by mixing the four
pixels round each point. It is drawn again after 2 seconds (a
standard-rate turn is 6°), or when the map has turned or moved further.
A turned frame is a little softer than a fresh one, and a moved one can
be up to half a pixel out, as before (`TestCacheTurned`). SVT costs about
4.7 ms a frame: it changes with every attitude change, so only its
heights are kept. Its pixels are packed in 32-bit words and mixed two
channels a multiply, each height is stored with its slopes, and a
sample's row comes from a polynomial arctangent (within 0.001°); the
screens it draws are within two levels of the earlier code's, and it
costs two thirds of what it did (7 ms). The rest of the screen costs about 3.5 ms. Rounded and
gradient fills (`gfx.FillRoundGrad`, `FillPoly`) are painted a row at a
time, with the same pixels as before, which took about 3 ms off every
frame.

A window bigger than the display draws it at 2x (about 28 ms for the
home page with SVT) and shrinks it to the window. The shrink took about
100 ms a changed frame with `x/image/draw`'s BiLinear filter at
2560 x 1600 to 1920 x 1200. `display.Blit` now does the same filter in
integer arithmetic, a pixel at a time, within two levels of BiLinear's
result (`TestScaleMatchesBiLinear`, `BenchmarkBlit`). A shrink to between
half and the whole size mixes four pixels each way, and each source row
is mixed along once into a ring of four rows, mixed down while they are
in the cache: 14 ms, the same pixels as mixing all the rows first
(`TestScaleFastSame`).

At 2x a frame was dear in places that cost little at 1x:

- Text. Each string's glyphs were laid out and filled into a mask every
  frame, a fifth of a 2x frame. `gfx` now keeps the masks of the last few
  thousand strings drawn, by size and scale.
- Rounded outlines (`RoundRect`) tested every pixel of the box, 3 ms a
  frame. They are now painted as row spans, the same pixels
  (`TestSpanFills`).
- A kept map layer is copied a run of opaque pixels at a time, and the
  SVT and a turned layer work out once a row which of its pixels they
  reach.

GDU 1210 frames drawn at 2x (`GDU_SCALE=2`), before and after:

| Screen | Kept, before | Kept, after | Cruise, before | Cruise, after | Turn, before | Turn, after |
|---|---|---|---|---|---|---|
| Home page, SVT on | 20.3 ms | 14.1 ms | 22.0 ms | 14.5 ms | | 16.4 ms |
| Map page, 20 NM | 20.6 ms | 16.1 ms | 23.1 ms | 18.4 ms | 28.7 ms | 27.0 ms |
| Map page, SVT off | 11.5 ms | 6.7 ms | 13.8 ms | 9.1 ms | 19.4 ms | 17.2 ms |
| Terrain page, SVT off | 13.0 ms | 6.5 ms | 14.4 ms | 8.8 ms | | 18.8 ms |

A turning map at 2x still costs about 10 ms more than a kept one: the
turned layer is mixed four pixels to one at every physical pixel.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| Relative terrain: red above or within 100 ft below, yellow within 1000 ft below | PG section 8; GTN PG 10.4; 500W PG p. 43 | `TestRelativeBands`, `TestTerrainPage` (gns, gtn) |
| Map topographic shading, water as the map background | PG section 5 | `TestTerrainScreens` |
| SVT ground shaded by height, faded with distance | PG 4-13 | `TestSVT`, `TestView` |
| A peak is not lost on a terrain display | PG section 8 | `TestConservativePeak`, `TestTerrainPage` |
| GI 275, GTN and GNS use the same renderer | GI 275 README, this record | their terrain tests |

## What differs or is not done

- Hill shading is our own addition, not taken from the guide or the
  trainer. The GNS 530 has none: its screen has flat primary colours
  (`gns/checks/2026-11-22-look-and-feel.md`).
- On terrain displays a colour edge can sit up to one grid cell (3 to 6
  pixels) further out than the exact edge, on the safe side.
- SVT draws terrain to 25 NM; beyond it the haze runs to the horizon.
  SVT does not colour terrain red or yellow (TAWS colours on SVT).
- Every 2 seconds a map's terrain is drawn again over the bigger layer,
  about 5 ms more than a fresh frame.
- SVT is drawn every frame (about 4.7 ms here); on a slower computer,
  such as a Raspberry Pi, it may limit the frame rate.
