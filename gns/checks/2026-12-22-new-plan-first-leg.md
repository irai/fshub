# Check record: a new plan sits on its first leg (2026-12-22)

## Sources

- User report, X-Plane 12: a plan entered in flight was on the last leg
  entered, and the route was not on the GTN 635's or the GNS 530's map.
  "When I create a plan, it should sit on the first leg of the plan, not on
  the last leg entered."
- Seen through the gateway's MCP endpoint while the user flew: both
  navigators active to YBTH, the aircraft 12.5 NM past the start of that leg
  and 5.7 NM off it. The plan's other waypoints were not read.
- Cause: from 30 kt the shared engine (`gns/nav`) sequenced any leg whose
  end the aircraft was past, also legs it had never flown. A plan whose
  first waypoints were behind the aircraft ran to its last leg within
  seconds. The maps draw the active and upcoming legs only, so the rest of
  the route went.
- This is the user's requirement. The pilot's guides were not searched for
  what a unit does with a plan entered past its first leg.

## Evidence

- `go test ./gns/nav -run "TestNoSequencingOnTheGround|TestNewPlanStaysOnTheFirstLeg"`
  and `go test ./panels/all -run TestNewPlanOnTheFirstLeg`: fail without the
  change, pass with it.
- Screens of the units from the second test, looked at: the maps show the
  first leg in magenta and the later legs in white.
- Not yet checked in X-Plane.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| A plan entered with the aircraft already past its first legs stays on the first leg, entered parked or in the air | user report | `TestNewPlanStaysOnTheFirstLeg` |
| The same on the GNS 530, GTN 625, GTN 635, GNC 355 and G1000 PFD and MFD, whichever one it is entered on | user request | `TestNewPlanOnTheFirstLegOnEveryNavigator` |
| Each unit's map draws the first leg | user report | `TestNewPlanOnTheFirstLegOnEveryNavigator` |
| Activate Leg stays on a leg the aircraft is already past | as above | `TestNoSequencingOnTheGround` |
| A leg the aircraft has flown sequences at its end, or at the turn, as before; so does the leg after one that sequenced | existing behaviour | `TestNoSequencingOnTheGround`, existing `gns/nav` tests |
| The first waypoint entered on one unit is not a direct-to on its partners | the unit it is entered on | `TestNewPlanStaysOnTheFirstLeg` |

## Differs or not done

- A first leg that is behind the aircraft stays active, with a FROM flag,
  until the pilot flies it or uses Activate Leg or Direct-To.
- A leg that is wholly outside the map's range is not on the screen until
  the pilot zooms out or pans. The map does not zoom to the route.
