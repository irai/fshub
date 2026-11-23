# Check record: System Setup, XPDR, Terrain, Airspace, Catalog (2026-11-23)

**Sources:**

- GTN 625/635/650 Pilot's Guide (190-01004-03 Rev P), sections 6, 10 and
  15, and the Cockpit Reference Guide ("Transponder", "Map", "Terrain",
  "Flight Plan Menu", "Flight Plan Catalog").
- The GTN 6.72 trainer (GTN 625 with transponder, demo mode). Observed: the
  System page and Setup (CDI, Date / Time, Nearest Airport), the XPDR page
  and its mode list, and the Terrain page and Terrain Menu.
- The trainer was minimized before the flight plan catalog could be looked
  at, so the catalog follows the CRG only.

**Evidence:**

- `go test ./gtn/...`, including `system_test.go`, `xpdr_test.go`,
  `terrain_test.go` and `catalog_test.go`.
- A run of `go run ./cmd/gtn` with the OurAirports data, 86 SRTM tiles and
  the sample OpenAir file. The Terrain page at 50 NM showed the Blue
  Mountains in yellow and red behind the aircraft (3500 ft); at 5 NM it was
  correctly blank over the Sydney basin. The Map showed the airspace
  boundaries, and the XPDR page opened from the window.

## System

| Behaviour | Source | Test |
|---|---|---|
| System page tiles: System Status, GPS Status, External LRUs, Setup / Alerts, User Fields, Units, Audio / Backlight, Connext Setup | trainer | `TestSystemSetup` |
| Setup: CDI, Date / Time and Nearest Airport keys; Crossfill (greyed); Keyboard QWERTY or ABC | trainer | `TestSystemSetup` |
| CDI Scale: Auto, 2.00, 1.00 or 0.30 NM (adds the 2.0 NM choice to `gns/nav`; the GNS is unchanged) | PG 15.4.1 | `TestSystemSetup` |
| Date / Time: date and time, Local Offset (±hh:mm on the keypad), Time Format (Local 24 hour, Local 12 hour, UTC). Times on other pages follow it (ETA field, Trip Planning, departure time); the default is LCL +00:00, as on the trainer | trainer, PG 15.4.2 | `TestSystemSetup` |
| Nearest Airport: Runway Surface (Any, Hard Only, Hard / Soft, Water; trainer default Hard / Soft), Minimum Runway Length, Include User Airports. Applied to the nearest airport list | trainer, PG 15.4.3 | `TestNearestAirportCriteria` |
| User Fields: choose the two data fields in the right column | PG 15 | `TestUserFields` |
| The simulator output setting moved to External LRUs (the simulator stands in for the external equipment) | ours | rendered |

## XPDR

| Behaviour | Source | Test |
|---|---|---|
| Touching the XPDR window opens the XPDR page: the code highlighted, Backspace, octal keys 0–7, VFR, Mode, with IDENT in place of the window and Enter. The hint is "XPDR Code / Psh Enter" | trainer | `TestXPDR` |
| Mode list "Select Transponder Mode": Standby, On, Altitude Reporting | trainer | `TestXPDR` |
| IDENT greyed in standby | trainer | `TestXPDR` |
| The code, mode and IDENT go to the simulator (fshub's existing transponder controls); the window then shows what the simulator reports | ours | `TestXPDR` (callbacks) |

## Terrain

| Behaviour | Source | Test |
|---|---|---|
| Terrain page: the "Terrain" tag, orientation, GSL altitude, north arrow, two range rings (the range and half), In/Out, mode box | trainer | `TestTerrainPage` |
| Relative terrain: red within 100 ft below the aircraft or above, yellow 100–1000 ft below, nothing lower | PG 10.4 | `TestTerrainPage` |
| Terrain Menu: View 360° or Arc, Flight Plan layer, Legend, Inhibit | trainer | `TestTerrainPage` |
| Look-ahead alerts: a warning within 30 s, a caution within 60 s by flight phase clearance, a TERRAIN annunciation (red or yellow) and a message; none while inhibited | ours (simplified) | `TestTerrainPage` |
| Map Menu "Terrain" overlay | CRG "Map" | `TestMapTerrainOverlay` |

## Airspace

| Behaviour | Source | Test |
|---|---|---|
| Map boundaries (Map Menu "Airspace"), up to a 100 NM range | CRG "Map" | `TestAirspace` |
| Nearest Airspace: name, class, frequency, status (inside, ahead, within 2 NM), ceiling and floor | PG (Nearest) | `TestAirspace` |
| A message when a new airspace condition starts | ours | `TestAirspace` |

## Flight plan catalog

| Behaviour | Source | Test |
|---|---|---|
| Flight Plan Menu: Store, Catalog, Invert, Delete | CRG | `TestFlightPlanCatalog` |
| Store keeps the en route waypoints, without procedures (CRG note) | CRG | `TestFlightPlanCatalog` |
| Catalog: stored plans with waypoint count and length. Route Options are Activate, Invert & Activate, Preview, Copy, Delete. Activating shows the Active Flight Plan | CRG | `TestFlightPlanCatalog` |
| Saved to `<config>/fshub/gtn-flightplans.json` (`-plans`) and read back at start | ours | `TestFlightPlanCatalog` |

## Differs or not available

- **Terrain:** not TAWS. There are no obstacles, no Test TAWS, no pop-up
  alerts with voice, and no premature descent alerting. Orientation is TRK
  UP (the trainer had a heading source: HDG UP).
- **System tiles not available:** System Status, GPS Status, Alerts, Units,
  Audio, Backlight and Connext Setup. ILS CDI Capture isn't offered either
  (the 625 has no NAV receiver).
- **Catalog:** no Edit, and no plan names beyond "FIRST / LAST". The
  catalog's look was not compared with the trainer.
- **Map clutter:** with the full OurAirports data, the Map is crowded with
  small airports and heliports around Sydney. Map Setup ranges by airport
  size are still to do.
