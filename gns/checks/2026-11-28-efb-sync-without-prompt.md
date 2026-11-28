# Check record: EFB sync without a prompt (2026-11-28)

Applies to every fshub navigator (GNS 530, GTN 625, GTN 635, GNC 355)
through `gns/unit`, `gtn/unit` and `panels/navbus`. This is an fshub
feature, not Garmin behaviour: the real units have no EFB link.

## Sources

- The pilot asked for the plan to reach the simulator's avionics with as
  little work as possible.
- MSFS 2024 SDK 1.8.2: `MSFS_PlannedRoute.h` lets a WASM module read the EFB
  route, hear "Send Route To Avionics" and answer "Sync Route From
  Avionics". It has no call that loads a route into the avionics, and
  `MSFS_FlightPlan.h` only defines types. Developer forum threads report no
  documented EFB API for it either. So the two EFB buttons stay with the
  pilot.
- Live test of 2026-11-28 (gns/checks/2026-11-25-cdi-course-not-heading-bug.md):
  with the bridge, the two EFB buttons load fshub's plan into the Dakota's
  GNS and its autopilot flies it in NAV.
- Live check the same day: all four fshub navigators showed the same plan
  over the bus (crossfill shared by default, `panels/cockpit` Profile.Group).

## Evidence

- `go test ./gns/unit -run EFB`: `TestEFBOfferAndRequest` (the request is
  answered at once, no window), `TestEFBRequestNoPlan` (no plan, no answer).
- `go test ./gtn/unit -run EFBSync`: the request sends the plan at once, no
  pop-up.
- `go test ./panels/navbus -run EFB`: `TestEFBKey` (the key ignores the
  active leg, not the route, procedures or a direct-to), `TestEFBSyncCheck`
  (the stale message shows once per change after a sync).
- `go test ./panels/all` passes.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| "Sync Route From Avionics" is answered at once with the active plan | pilot's request | TestEFBOfferAndRequest, TestEFBSync |
| No plan: no answer, so the aircraft's avionics answer | bridge README | TestEFBRequestNoPlan |
| A plan that only mirrors the simulator's GPS leg is not sent | fshub design | (navbus ServeEFB) |
| After a sync, a plan change shows "Flight plan changed: sync the EFB" once | MSFS needs the EFB buttons for each change | TestEFBSyncCheck |
| The active leg moving along the route does not count as a change | fshub design | TestEFBKey |
| GNS: FPL MENU "Send FPL to EFB?" removed; "Activate EFB FPL?" stays | follows from the above | TestEFBOfferWhileBusy |

## What differs or is not done

- The pilot still presses the two EFB buttons. No supported way exists to
  press them for the pilot.
- If the aircraft's own avionics also answer the EFB's request, the EFB
  takes whichever answer it uses; fshub no longer waits for the pilot to
  choose.
- The stale message shows on the navigator that answered the request, not on
  every navigator.
- Not yet flown live with this build.
