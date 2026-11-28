# Check record: turn onto the approach after a direct-to the IAF (2026-11-28)

Applies to the GNS and the GTN (shared `gns/nav` engine).

## Sources

- Report from a live MSFS flight: after a direct-to the IAF, the navigator
  did not turn onto the next approach leg until the fix, and the aircraft
  ended up 1.6 NM off course.
- 500W pilot's guide, FAQ "When does turn anticipation begin, and what bank
  angle is expected?": leg changes are flown as fly-by turns that start
  before the waypoint. Nothing in the guide makes a direct-to the IAF an
  exception.
- Pilot's guide, Direct-To: going direct to a waypoint of the active flight
  plan continues the plan after it.

## What was wrong

Two faults, either of which spoils the turn:

1. **Roll-out arc rebuilt from the wrong leg.** The waypoint sequences at
   the turn's bisector. For the second half of the turn the engine rebuilt
   the arc from the plan's previous waypoint (the airport, before the
   approach) instead of the direct-to origin the turn was entered from. At
   the bisector the cross-track jumped from 0.01 to 0.92 NM (90° turn,
   140 kt), and a coupled autopilot chased an arc that was not the one
   being flown.
2. **Direct-to the IAF left the plan on a partner.** Going direct to a
   waypoint continued the plan only if it was the plan's own waypoint
   value. A crossfilled direct-to is resolved before the partner builds
   the procedure, so on the partner the IAF was an off-plan waypoint: no
   next leg, no turn anticipation, and the turn started at the fix. The
   same happened when the IAF ident was typed on the Direct-To keypad
   instead of picked from the FPL list.

## Evidence

- `go test ./gns/nav -run TestDirectToIAFTurn`: direct-to WESTT (KXMP
  RNAV 36 fixture) with 60°, 90° and 120° turns onto the next leg, flown by
  a coupled test autopilot. The turn starts 0.5, 1.0 and 1.7 NM before the
  fix, the cross-track stays under 0.05 NM through the turn, and the
  aircraft rolls out on the leg. Before the fix the cross-track reached
  0.96 NM.
- `go test ./gns/nav -run TestSharedDirectToIAF`: the same direct-to sent
  to a partner by crossfill. The partner keeps the plan (active index 1)
  and turns early. Before the fix it was off the plan (active index -1).
- `gns/unit`, `gtn/unit`, `panels/navbus` and `panels/all` tests pass.
- Not yet flown live with the new build.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| Direct-to the IAF: fly-by turn onto the next leg, started before the fix | PG turn anticipation FAQ | TestDirectToIAFTurn |
| Guidance stays on the same arc after the bisector | PG turn anticipation (one arc per turn) | TestDirectToIAFTurn |
| Direct-to a plan waypoint continues the plan, also when the waypoint is found again by ident and position | PG Direct-To | TestSharedDirectToIAF |
| A partner flies the crossfilled direct-to the same way | fshub crossfill design | TestSharedDirectToIAF |

## What differs or is not done

- The 1.6 NM in the report was not reproduced as a number. The test
  autopilot turns at 3°/s; the sim aircraft and its autopilot turn more
  slowly, which makes either fault worse.
- Which of the two faults the live flight hit is not known (it depends on
  whether the coupled navigator was the one the direct-to was entered on).
  Both are fixed.
