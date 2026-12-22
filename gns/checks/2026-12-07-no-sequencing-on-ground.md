# Check record: no waypoint sequencing on the ground (2026-12-07)

## Sources

- User report, X-Plane 12, aircraft parked at YSBK with a GNS 530, a
  GTN 635 and a GTN 625 on GPS 1. Entering RAKSO, ESGID, YBTH made the last
  leg (ESGID to YBTH) active. Activate Leg RAKSO to ESGID on the GTN 635
  showed ESGID to YBTH again within 300 ms (seen through the gateway's MCP
  endpoint).
- Cause: with no turn to anticipate (always so when stopped), the shared
  engine (`gns/nav`) sequenced as soon as the aircraft was past the TO
  waypoint along the leg, at any ground speed. Parked at YSBK the aircraft
  is past RAKSO and ESGID along their legs, so every leg but the last was
  skipped.
- The pilot's guides give no ground speed for automatic sequencing. 30 kt
  is an fshub choice: the engine already uses it as too slow for turn
  anticipation, turn alerts and procedure sequencing.

## Evidence

- `go test ./gns/nav -run TestNoSequencingOnTheGround`: fails before the
  fix (active leg 3, the last), passes after.
- `go test ./...`: passes.
- Not yet checked in X-Plane after the fix.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| Below 30 kt the plan does not sequence by itself: a plan entered while parked keeps its first leg active | user report | `TestNoSequencingOnTheGround` |
| Activate Leg stays while stopped or taxiing, also when the aircraft is past that leg | user report | `TestNoSequencingOnTheGround` |
| Above 30 kt a leg the aircraft has flown sequences as before (changed 2026-12-22, see below) | existing behaviour | `TestNoSequencingOnTheGround`, existing `gns/nav` tests |
| The same for DME arc legs | as straight legs | — |

All four navigators (GNS 530, GTN 625, GTN 635, GNC 355) use this engine,
so the change applies to all of them.

## Differs or not done

- The 30 kt figure is not from Garmin. A real unit may use another figure,
  or an air/ground signal, which fshub does not have in `nav.State`.
- Superseded on 2026-12-22: this record said that after takeoff the plan
  sequences past legs the aircraft is already past, from 30 kt on. It no
  longer does; see `2026-12-22-new-plan-first-leg.md`.
