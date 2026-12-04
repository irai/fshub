# Check record: terrain drawing cost (2026-12-05)

The display used about 5% of a 24-thread machine in a desktop window. One
frame with terrain took about 60 ms, and the window draws up to 15 frames
a second. Synthetic vision (SVT) took 50 ms of that: about 88,000 terrain
lookups a frame, each placed with `geo.Destination` (about 0.5 µs) and
read with the terrain database's lock held.

Terrain samples are now placed on a flat chart around the aircraft
(`geo.Local`) and read with a per-frame `terrain.DB.Sampler`. The
terrain is drawn the same way; only the sample positions move, by at
most 0.1 NM for SVT and a quarter of a map cell on the maps.

## Sources

- TXi Pilot's Guide, 190-01717-10 Rev. T: 4-13 (SVT), section 5 (map
  topographic shading), section 8 (relative terrain).
- No new trainer observation. Behaviour is not meant to change.

## Evidence

- `go build ./...`, `go vet ./gns/... ./panels/...`, `go test ./...`.
- `go test ./gns/geo/ -run Local`: every point of the flat chart is within
  its tolerance of `geo.Destination`, from the equator to within a degree
  of a pole and across the antimeridian.
- `go test ./gns/terrain/ -run Sampler`: the sampler gives the same
  answers as `Elevation`, across tiles, outside them and on a broken tile.
- Benchmarks of `render` with a synthetic terrain (i7-13700K, 1x scale):

  | Screen | Before | After |
  |---|---|---|
  | Home page, SVT on | 60 ms | 12.8 ms |
  | Map page, SVT on | 63 ms | 13.1 ms |
  | Full PFD, SVT on | 108 ms | 16.6 ms |
  | Home page, SVT off | 11.2 ms | 10.6 ms |

  `geo.Local.Destination` 11.5 ns against `geo.Destination` 525 ns;
  `Sampler` 8.4 ns a lookup against `Elevation` 39 ns.
- Home, map, terrain, full PFD and HSI relative-terrain screens drawn
  before and after with the same terrain, compared pixel by pixel. Under
  1% of pixels differ on all but the map page (4.6%), in scattered single
  8-pixel cells: a height near a colour step lands on the other side. No
  shift or other visible change.
- Not run in the app with real terrain tiles.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| SVT shading of the ground by height, faded with distance | PG 4-13 | `TestSVT`, pixel compare |
| Map topographic shading | PG section 5 | `TestPages`, pixel compare |
| Relative terrain colours (red, yellow, black) | PG section 8 | pixel compare |
| GI 275 maps and terrain page use the same code | GI 275 README | `go test ./panels/garmin/gi275/` |

## What differs

- Sample positions are within 0.1 NM (SVT) or a quarter of a cell (maps)
  of the exact ones. Further out, where the flat chart would be off by
  more, samples are placed exactly as before, so wide map ranges cost as
  much as before.
- Within a degree of a pole every sample is placed exactly.
- A map with no scale (`PxPerNM` 0) now draws no terrain instead of
  sampling at an infinite distance.
- Not done: the window still draws a full frame 15 times a second when
  nothing moves, and hashes it with FNV (`display.hashImage`).
