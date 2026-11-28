# Check record: FPL altitudes, VNAV, alerts, map touch, EFB (2026-11-23)

**Sources:**

- GTN 625/635/650 Pilot's Guide (190-01004-03 Rev P): 4.3.3 (en route
  VNAV, altitude constraints, VNAV options), 6.4/6.6 (waypoint messages,
  turn advisories, the MAP pop-up), 7.7/7.8 (user waypoints), and the CRG
  "Pan Mode".
- The trainer's Active Flight Plan with an approach loaded (SC2WA "iaf",
  5400 FT, DIS/ETA "____ NM / __:__ LCL") and its VNAV Profile page, seen
  earlier.

**Evidence:**

- `go test ./gtn/... ./gns/...`, including `vnav_test.go`,
  `alerts_test.go`, `userwpt_test.go` and `efb_test.go`.
- A run with the OurAirports data: a plan built on the screen, an altitude
  constraint set from the ALT column, and the VNAV Profile page showing the
  active constraint, VS target, VS required and time to TOD.

## Flight plan rows

| Behaviour | Source | Test |
|---|---|---|
| Columns ALT and DIS / ETA, as on the trainer (they replace DTK / DIS) | trainer | `TestFPLAltitudeColumn` |
| DIS / ETA: along the route from the aircraft, ETA in the Date/Time setup's zone; blank for passed waypoints | trainer | screenshots |
| Procedure fix tags "iaf", "faf", "map" beside the symbol | trainer ("iaf") | `TestProcedureConstraints` (rendered) |
| ALT: bar below for at or above, above for at or below, both for at, two values for between. Cyan when VNAV uses it, white for reference only. A pencil marks the pilot's own | PG fig. 4-47/4-48, table 4-1 | `TestFPLAltitudeColumn` |
| Touching ALT opens VNAV Options: Type (At, At or Above, At or Below), Altitude (keypad), Revert Constraint, Remove Constraint | PG table 4-2 | `TestFPLAltitudeColumn` |
| Arrival and approach altitudes up to the FAF are used for VNAV; departure altitudes and those past the FAF are reference only | PG 4.3.3.4 | `TestProcedureConstraints` |

## VNAV

| Behaviour | Source | Test |
|---|---|---|
| VNAV Profile page (Flight Plan menu > VNAV, Utilities > VNAV): active constraint, VNAV Enabled, VS Target, FPA (-3.00° default), VS Required, Time to TOD (then BOD), Vertical Deviation | trainer, PG fig. 4-46 | `TestVNAVProfile`, `TestFPLAltitudeColumn` |
| Profile: the descent path at the FPA through the next designated constraint; deviation above (+) or below the path | PG 4.3.3 | `TestVNAVProfile` |
| Invalid when a climb is needed, more than 6°, or more than 4000 fpm | PG 4.3.3.4 | `TestVNAVProfile` |
| VNAV re-enables on a Direct-To; off gives dashes | PG 4.3.3.3 | `TestVNAVProfile` |
| "Approaching top of descent" a minute before (Menu: messages on or off) | ours (the wording was not observed) | `TestVNAVTODMessage` |

## Waypoint alerts and the MAP

| Behaviour | Source | Test |
|---|---|---|
| Waypoint messages and turn advisories ("Left to 066° now", "Arriving at waypoint", hold entries) at the bottom of the screen, in place of the knob hint. The text comes from the shared nav engine | PG 6.4 steps 2–3 | `TestWaypointAlert` |
| At the MAP, a pop-up offers Remain Suspended or Activate GPS Missed Approach; keys under it don't respond | PG 6.6, fig. 6-21 | `TestMissedApproachPopup` |

## Map touch and user waypoints

| Behaviour | Source | Test |
|---|---|---|
| Touching the map enters pan mode with the cursor there; it snaps to a symbol within 12 px. The bar shows the ident, bearing and distance | CRG "Pan Mode" | `TestMapTouchInfoAndUserWaypoint` |
| With a symbol selected, the left key is Info (its Waypoint Info page); over open map it is Create Wpt | CRG "Pan Mode", "User Waypoints" | same |
| Create User Waypoint: name (USR000…, changeable), position, distance and bearing; Create shows its Waypoint Info | PG 7.8 | same |
| User waypoints are saved with the catalog file and read back; Delete on their Waypoint Info page (refused while in the active plan) | PG 7.7.4 | same |

## EFB sync (MSFS 2024)

| Behaviour | Source | Test |
|---|---|---|
| A route sent from the EFB pops up "EFB Flight Plan": Activate or Ignore; the unit's own plan coming back is ignored | as on the GNS | `TestEFBSync` |
| "Sync Route From Avionics" sends the active plan at once, with no pop-up (changed 2026-11-28, see gns/checks/2026-11-28-efb-sync-without-prompt.md) | as on the GNS | `TestEFBSync` |
| Flight Plan menu "Activate EFB FPL" while the bridge is connected | as on the GNS | `TestEFBSync` |
| The conversion moved from `gns/unit` into `gns/efbroute`, shared by both units; the GNS tests pass unchanged | refactor | `go test ./gns/...` |

## Differs or not done

- **Altitudes:** no predicted (white) altitudes at waypoints without a
  constraint, no Between entry by the pilot, no AGL or flight level entry,
  and no temperature compensation.
- **VNAV:** no output to the autopilot or a VDI. The simulator gets lateral
  guidance only.
- **Missed approach:** it can't be activated before the MAP from the
  approach banner (guide 6.6, figure 6-22).
- **Map:** no Next key to cycle close symbols, and no graphical flight plan
  editing.
- **EFB:** not tested against a running MSFS 2024 here; the handlers are the
  same ones cmd/gns uses.
