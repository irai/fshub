# Check record: steady shores in the terrain view and on the maps (2026-12-30)

Applies to the Demo Aircraft window and to synthetic vision on the G1000 PFD
and the GDU 1210, which share `gns/terrain/relief.View`, and to the
topographic maps of the G1000, the GDU 1210 and the GI 275, which share
`efis.MapView.Terrain` (see The maps, below).

## Sources

- The user's screenshot at 3500 ft west of Sydney: the edge of the water in
  steps, with white bars on it, changing as the aircraft flies.
- Trainer: not run.

## What was wrong

- The height grids were centred on the aircraft and built again every 2
  seconds or 0.15 NM, each time from other points of the earth.
- Water was told by the mean height. Beside the shore this is the mean of the
  land and the sea bed, so the shore moved with the depth and the distance.
- The shore was drawn at the nearest distance step, so it had steps.
- The lowest foot of land took the transparent colour of water, and the haze
  behind it showed: the white bars.

## What changed

- The grids' points are at fixed places on the earth.
- Each point says how much of it is land. The shore is where that is half, and
  its edge is worked out between the steps and drawn smooth.
- The sea is drawn level at 0 ft, and so are the ground lines over it. Land
  below sea level keeps its height when seen from near or below sea level.

| Behaviour | Source | Test |
|---|---|---|
| A shore stays at its place on the earth as the aircraft flies (within 2.2 rows; it was up to 6.5 out) | request | `TestShoreIsSteady` |
| Nothing behind the ground shows at the water's edge | request | `TestShoreIsSteady` |
| Grids built from another place hold the same ground | design | `TestGridsStayOnTheEarth` |
| The sea is level; land below sea level is not flooded from low down | design | `TestSurface` |

## Evidence

- 10 seconds at 120 kt towards Botany Bay with the real terrain, 300 frames.
  Pixels in the band with the water that change a lot from one frame to the
  next: 12.5 a frame and 379 at worst before; 1 at worst now. White pixels:
  36.6 a frame before, none now.
- `BenchmarkLevel`: 8.8 ms a frame, 7.3 ms before.
- Not tried on a Raspberry Pi.

## Differs or not done

- Water is ground at 0 ft or below. A lake above sea level is drawn as flat
  land: the terrain data does not say it is water.
- Land under half a metre is drawn as water.
- The terrain data's points are about 90 m apart: a narrow river or pier is
  not drawn.

## The maps

The topographic maps read the heights at points on the screen, which move over
the ground with the aircraft, so the shore wobbled at close range. The shore
now comes from points at fixed places on the earth (`relief/shore.go`,
`relief.Map.Sea`), read only where a map has land under 100 ft or water. The
terrain pages (red and yellow) draw no water and are as they were.

| Behaviour | Source | Test |
|---|---|---|
| The shore is within 2 px of its place as the map moves and turns | request | `TestMapShoreIsSteady` |

10 seconds at 120 kt over Botany Bay, real terrain. The band is how wide the
strip is, in pixels, whose points change between water and land; a steady
shore gives 1 to 1.5, as the map moves by parts of a pixel.

| Map (range top to bottom, about) | Band before | Band now | ms a frame before | now |
|---|---|---|---|---|
| G1000, 20 NM | 2.33 | 1.37 | 0.97 | 1.05 |
| G1000, 50 NM | 1.49 | 1.33 | 0.68 | 0.87 |
| GDU 1210, 14 NM | 4.20 | 1.63 | 0.45 | 0.60 |
| GDU 1210, 30 NM, turning | 1.58 | 1.01 | 1.75 | 1.88 |
| GI 275, 10 NM ring | 1.50 | 1.31 | 0.32 | 0.46 |
| GI 275, 20 NM ring, turning | 1.30 | 1.04 | 1.14 | 1.24 |
