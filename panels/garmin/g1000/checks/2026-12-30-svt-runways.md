# Check record: runways in synthetic vision and on the maps (2026-12-30)

Applies to the G1000 PFD and the GDU 1210, which share synthetic vision
(`panels/garmin/efis`), and to the moving maps of the G1000 MFD, the GDU 1210
and the GI 275, which share `efis.MapView`.

## Sources

- G1000 pilot's guide, section 8, Synthetic Vision Technology, Runways: white
  within 45° of the heading, grey beyond, the approach runway outlined. TXi
  pilot's guide 4-13.
- The gateway's airport records (the MSFS 2024 database on the development
  machine) for Sydney (YSSY).
- Trainer: not run.

## What was wrong

Every runway was drawn through the airport's reference point along the heading
of its name. At Sydney 16L/34R and 16R/34L, a mile apart, were on top of
each other, and neither was at its place on the shore. The runway was drawn at
the airport's elevation over terrain with bumps in it. It went from the
picture when any corner was beside or behind the aircraft.

## What changed

- The runways lie between the thresholds of the gateway's airport records, or
  of this host's procedure file. The Demo Aircraft window uses the same code
  (`strips.go`). Until the record is there, a runway is placed by its name.
- The ground under them is level (`level.go`). This is for the picture only:
  the terrain alerts and the maps read the terrain as it is.
- The part of a runway ahead stays in the picture over the runway.
- The moving maps, which had the same fault, draw their runways between the
  same thresholds.

| Behaviour | Source | Test |
|---|---|---|
| Parallel runways side by side, at their thresholds | records, above | `TestSVTRunways`, `TestParallelRunways` (both displays and the three maps, the records from another host) |
| The approach runway outlined, and only that one of two parallel ones | PG 8 | `TestSVTRunways` |
| The runway ahead shows while over it | design | `TestSVTRunways` |
| Level ground under the runways | user's request for the Demo Aircraft window | `TestRunwaysAreFlat` |

## Evidence

- The tests above, and pictures of both displays and the three maps
  2 NM south of Sydney.
- `BenchmarkLevel`: 7.2 ms a frame with the level ground and without it.
- Not flown in MSFS or X-Plane, and not tried on a Raspberry Pi.

## Differs or not done

- The airport page of the GDU 1210 is a sketch: it draws all the runways
  through its middle.
- No runway numbers are drawn on the runways.
- A hill does not hide a runway behind it.
- A displaced threshold is not known: the runway is drawn over the whole
  pavement.
