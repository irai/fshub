# Check record: procedure legs on the maps (2026-11-28)

## Sources

- G500/G600 TXi Pilot's Guide, 190-01717-10 Rev. T, section 5 (MFD map)
  and 4-2 (HSI map): the active leg of the flight plan is magenta, the
  other legs white, on approach and departure procedures as en route.
- Seen in fshub with the demo aircraft: GNS#1 flying the YBTH RNAV 35
  missed approach (MAPR, active leg "5700ft"). The MFD map and the HSI map
  showed the waypoint data (DTK 343°, 10.5 NM) but no route: the shared
  plan held only the en route waypoints, and the GDU has no procedure
  data to expand the procedure itself.

## Evidence

- `go test ./gns/nav` (TestSharedLegs), `./panels/garmin/gdu1210`
  (TestPlanProcedureLegs), `./panels/navbus`, and the crossfill and sim leg
  tests in `./panels/all`, run through `install\test.ps1`.
- The FPL page rendered by TestPlanProcedureLegs was looked at: the
  procedure legs are listed, the active one in magenta.

| Behaviour | Source | Test |
|---|---|---|
| Navigators send the plan's legs, procedures expanded, and the active leg in `fpl.view` | design | TestSharedLegs |
| Crossfill to partners leaves the legs out (they rebuild procedures) | design | TestSharedLegs, panels/all crossfill tests |
| MFD and HSI maps draw the active procedure leg magenta | PG 4-2, section 5 | TestPlanProcedureLegs |
| FPL page lists the procedure legs, active in magenta | PG section 5 | TestPlanProcedureLegs (looked at) |
| A navigator that sends no legs: en route waypoints only, as before | design | TestPlanProcedureLegs |

## Not done

- Legs are straight lines between leg end points. Turns, holds and arcs
  are not drawn as curves.
- Not yet looked at in the running app: fshub must be rebuilt and
  restarted for the navigators to send the legs.
