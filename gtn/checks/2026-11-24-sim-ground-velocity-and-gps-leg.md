# Check record: simulator ground speed, track and GPS leg (2026-11-24)

Applies to the GTN and the GNS in the `fshub` app (shared `panels/sim` and
`panels/navbus` code).

## Sources

- Report from a live MSFS 2024 flight (PA28-236 Dakota, sim GNS 530 with a
  plan NOLEM → KADOM): the sim showed GS 122 kt and TRK 288° steady; our GTN
  and GNS showed both jumping, and DTK and DIS dashed.
- Pilot's guides: DTK and DIS show dashes when there is no active leg (GTN
  625 PG, Default Navigation data fields; 530W PG, NAV page data fields).
  That matched our units, which had no flight plan.
- SimConnect probe against the running sim (throwaway program, nothing
  written):
  - `SystemState "FlightPlan"` returns an empty string on MSFS 2024.
    `"FlightLoaded"` returns `CustomFlight.FLT`, which has
    `NumberofWaypoints=0`; `CUSTOMFLIGHT.PLN` beside it was three days old
    (YSBK → YSBK). A plan entered in the sim GNS is not written to disk.
  - `GPS FLIGHT PLAN WP COUNT` 0, `GPS WP PREV ID` and `GPS WP NEXT ID`
    empty.
  - `GPS IS ACTIVE FLIGHT PLAN` 1, `GPS IS ACTIVE WAY POINT` 1,
    `GPS WP PREV VALID` 1, `GPS OVERRIDDEN` 1 (set by the sim's own
    avionics; fshub was not overriding).
  - `GPS WP PREV LAT/LON` −33.926, 150.763 and `GPS WP NEXT LAT/LON`
    −33.711, 150.300, DTK 286.8°, DIS 7.5 NM: the NOLEM → KADOM leg. A
    second probe after the sim sequenced gave PREV = KADOM's position and a
    new NEXT 30 NM on.

## Evidence

- `go test ./msfs -run TestVarsToGroundVelocity`: ground speed and true
  track decoded from `GROUND VELOCITY` and `VELOCITY WORLD X/Z`.
- `go test ./panels/sim -run TestTrackPrefersSimValues`: the sim panel
  publishes the simulator's GS and track, and falls back to position
  differencing only before the first value.
- `go test ./panels/all -run TestNavigatorsMirrorSimGPSLeg`: a GTN and a
  GNS on separate instances, fake sim on the gateway.
- `go test ./bus/labels`: `SIM_GPS_LEG` (0x0450) added to the registry lock
  and the golden corpus.
- Live probe of the new `msfs` code (`NewFS2020`, `GroundVelocity`,
  `GPSLeg`) as a second SimConnect client, 6 s in cruise: GS 121.3 → 121.9 kt
  rising smoothly, TRK 259.1°T constant (heading 248°M, about 12° east
  variation), leg valid with PREV and NEXT positions. By then the sim's FROM
  was a position that is not a fix (−33.605, 150.071), with the same TO: the
  sim GNS starts a leg from the aircraft position after a direct-to and
  still reports `GPS WP PREV VALID` 1. That FROM shows as user waypoint
  `SIMFR`, which is the leg the sim flies.
- Not yet run through the bus with the new build: the running fshub
  (the gateway) was the old build.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| GS and TRK steady, equal to the sim's | live report; sim flight model | TestTrackPrefersSimValues, TestVarsToGroundVelocity |
| Track below 2 kt keeps the last value | taxi jitter | TestVarsToGroundVelocity |
| No plan: DTK and DIS dashed | PG data fields | (existing unit behaviour) |
| Sim GPS leg shown as a two-waypoint plan, TO active | SimConnect probe | TestNavigatorsMirrorSimGPSLeg |
| Waypoints named from the database fix at the position | probe positions are the fixes' own | TestNavigatorsMirrorSimGPSLeg |
| Position with no fix → user waypoint `SIMTO` | — | TestNavigatorsMirrorSimGPSLeg |
| Follows the sim to the next leg | second probe | TestNavigatorsMirrorSimGPSLeg |
| Pilot's own plan is never replaced | fshub design | TestNavigatorsMirrorSimGPSLeg |
| Mirroring resumes after the pilot deletes the plan | fshub design | TestNavigatorsMirrorSimGPSLeg |
| Mirrored plan cleared when the sim plan goes | fshub design | TestNavigatorsMirrorSimGPSLeg |

## What differs or is not done

- Only the active leg is shown. Later waypoints and procedures need the EFB
  bridge (not installed here; it needs the MSFS 2024 SDK).
- Following the sim leg is an fshub addition. Neither the real GTN nor the
  530W reads another GPS's plan.
- X-Plane: GS and track now come from the flight model (`groundspeed`,
  `hpath`), but the X-Plane FMS leg is not mirrored.
- A sim leg with no FROM (`GPS WP PREV VALID` 0) is handled as a direct-to
  TO, but was not seen on the live sim: its direct-to kept PREV VALID set,
  with FROM at the aircraft position.
- Not yet checked live: the panel display of the mirrored leg, and the
  leg changing at a sim sequence with the new build.
