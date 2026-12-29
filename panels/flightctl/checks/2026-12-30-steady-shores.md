# Check record: steady shores in the terrain view (2026-12-30)

Applies to the Demo Aircraft window and to synthetic vision on the G1000 PFD
and the GDU 1210: they share `gns/terrain/relief.View`.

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
- The moving maps draw their water their own way and were not changed.
