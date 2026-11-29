# Check record: glidepath full scale (2026-11-29)

Applies to the GNS and the GTN family (shared `gns/nav` engine), and to
everything that reads `NAV_SOLUTION`'s glidepath: the GFC 600's GP mode
and the displays.

## Sources

- Garmin pilot's guide 190-03123-01 Rev B, "Glidepath - GPS Source":
  full-scale deflection (two dots) "is angular with upper and lower
  limits". The upper limit is ±492 ft (150 m). The lower limit is ±148 ft
  (45 m) for LNAV/VNAV, LNAV+V and LP+V, and ±49 ft (15 m) for LPV.
- EASA CM-AS-002 Issue 02, clarifications to AMC 20-27: the angular
  deviation has "a Full Scale Deviation (FSD) of ±0.25 x (glide path
  angle), as defined in RTCA DO-229D".
- RTCA DO-229D itself was not read (it is sold, not published); the two
  sources above quote it.
- Trainer: not run.

## What was wrong

The full scale was ±0.7° from the threshold, held between 40 and 150 ft.
It was fshub's own choice, and wrong in three ways: the angle, the upper
limit (150 ft where the real limit is 150 m), and one lower limit for
every level of service. Beyond 2 NM the scale was a third of the real
one, so the needle was three times as sensitive as on a certified unit.

## What changed

Full scale is now:

- a quarter of the glidepath angle either side of the path (±0.75° on a
  3° path), measured from where the path meets the ground: the threshold
  crossing height behind the threshold;
- never more than ±492 ft;
- never less than ±49 ft on an LPV, or ±148 ft on L/VNAV and LNAV+V.

| Before the threshold, 3° path | Before | LPV now | L/VNAV, LNAV+V now |
|---|---|---|---|
| 6 NM | 150 ft | 490 ft | 490 ft |
| 3 NM | 150 ft | 251 ft | 251 ft |
| 1 NM | 74 ft | 92 ft | 148 ft |
| 0.3 NM | 40 ft | 49 ft | 148 ft |

## Evidence

- `go test ./gns/nav -run Glidepath`.
- All packages pass, the GFC 600's GP tests among them
  (`panels/all/gfc600_apr_test.go` on the demo aircraft).
- Not flown in MSFS or X-Plane.

| Behaviour | Source | Test |
|---|---|---|
| Full scale is a quarter of the path angle, from where the path meets the ground | DO-229D as quoted by EASA | `TestGlidepath`, `TestGlidepathFullScale` |
| Never over 492 ft | Garmin PG | `TestGlidepathFullScale` |
| Never under 49 ft on an LPV | Garmin PG | `TestGlidepath`, `TestGlidepathFullScale` |
| Never under 148 ft on L/VNAV and LNAV+V | Garmin PG | `TestGlidepathFullScale` |
| A steeper path has a wider scale | follows from the angle | `TestGlidepathFullScale` |

## Differs or not done

- The path still goes through the MAP at its coded altitude. A real LPV
  takes its path from the approach's FAS data block (threshold, crossing
  height and glidepath angle to more digits), which fshub's data sources
  do not carry.
- The crossing height is 50 ft unless the threshold's elevation is known
  and the coded altitude is 20 to 100 ft above it. It moves the origin of
  the angle by a few hundred feet at most.
- LP+V is not a mode fshub has.
- The lateral scale of the final segment was not changed here. It is
  still the lesser of 0.3 NM and 2° to the FAF, then 2° down to 350 ft.
  A certified LPV takes its lateral full scale from the course width at
  the threshold in the FAS data block; that needs its own check.
- The GFC 600 captures the glidepath within a quarter of full scale. With
  the wider scale far out, it captures further from the path than before:
  within 123 ft at 6 NM where it was 37 ft. The guide gives no capture
  figure; this follows from the scale and has not been tuned.
- `panels/garmin/gfc600/checks/2026-11-28-approach-modes.md` still quotes
  the old scale, as the record of that day.
- No integrity monitoring: the service level never downgrades in flight.
