# Check record: runway points and the glidepath (2026-12-30)

Applies to the GNS and the GTN family, and to everything that reads the GPS
glidepath, wherever a navigator's procedures come from a simulator's
facility records (MSFS today, and the gateway's cache of them).

## Sources

- The gateway's cache of the MSFS 2024 database on the development machine,
  read on 2026-12-30: 18,070 approaches, 9,597 of them with the missed
  approach point at a runway of the airport.
- Public approach geometry: the vertical path crosses the landing threshold
  at the crossing height (`2026-11-29-glidepath-scale.md`).
- Trainer: not run.

## What was wrong

MSFS gives the position of every runway fix as the centre of the runway. The
engine builds the glidepath through that fix, so the path met the ground half
a runway too far on. At the threshold it was about 160 ft too high on a
6000 ft runway. The missed approach point was half a runway late too.

The rest of the record says the position is the fault, not the path:

| In the MSFS data | Typical (median) |
|---|---|
| Runway fix to the end of the runway | 4275 ft |
| Last leg as drawn to the runway fix, less its coded distance (793 legs) | +3858 ft |
| Last leg as drawn to the runway's end, less its coded distance (793 legs) | -39 ft |
| Altitude at the missed approach point, above the airport | 52 ft |

## What changed

A runway fix within a quarter of the runway's length of its centre is moved
to the runway's end, in `gns/simnav`, where any simulator's records become
procedures. The navigators (`gns/nav`) did not change, and no code asks which
simulator the data came from. A fix given at a threshold stays where it is.

## Evidence

- `go test ./gns/simnav`. `TestGlidepathMeetsTheThreshold` fails without
  the change.
- Every approach of the cache converted: 9,597 runway fixes at the centre
  before, none after. The distance to the fix then agrees with the coded one
  to 39 ft (median).
- Not flown in MSFS or X-Plane.

| Behaviour | Source | Test |
|---|---|---|
| The glidepath crosses the threshold at the coded height | geometry, above | `TestGlidepathMeetsTheThreshold` |
| A runway fix at the centre of the runway is moved to its end | cache, above | `TestGlidepathMeetsTheThreshold`, `TestRunwayFixAtTheCentre` |
| A runway fix at a threshold, displaced or not, is left alone | design | `TestGlidepathMeetsTheThreshold`, `TestRunwayFixAtTheCentre` |
| The simulator's own record is not changed | design | `TestGlidepathMeetsTheThreshold` |

## Differs or not done

- Displaced thresholds: the MSFS records hold the runway's centre and length
  only, so the fix goes to the end of the pavement. The glidepath is then
  about 5 ft low for each 100 ft of displacement. Whether MSFS can give the
  displacement was not checked.
- X-Plane's CIFP files take their own path (`gns/navdb`), which gives runway
  positions as published. They were not checked here.
