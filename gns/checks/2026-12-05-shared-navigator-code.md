# Check record: code shared by the GNS and GTN units (2026-12-05)

The GNS 530W unit (`gns/unit`) and the GTN unit (`gtn/unit`) were written
separately on the shared `gns/...` packages and repeated many blocks. This
record lists what moved into the shared packages, and where the two copies
had drifted apart, which behaviour was kept and why. The GTN record of the
same date points here.

## Sources

- GTN 625/635/650 Pilot's Guide (190-01004-03), the sections cited below.
- GNS 530W Pilot's Guide (190-00357-30), the sections cited below.
- No new trainer runs. Behaviour that was observed on a trainer before is
  kept as it was.

## Evidence

- `go build ./...`, `go vet ./...`, `go test ./...`.
- The tests named in the table.

## What moved

| Behaviour | Source | Test |
|---|---|---|
| Stored waypoints (plans and user waypoints) are kept by ident, kind and position, and found again by ident and kind within 1 NM, else made a user waypoint (`nav.SharedWaypoint`, `nav.ResolveWaypoint`). Both catalog file layouts are unchanged | ours | nav `TestUserWaypoints`, `TestResolveWaypointMissing`; gns/unit `TestUserWaypoints`; gtn/unit `TestMapTouchInfoAndUserWaypoint` |
| User waypoints are made, listed, stored and deleted by `nav.UserWaypoints`; `navdb.NewUserWaypoint` makes every user waypoint (no magnetic variation of its own) | ours | `TestUserWaypoints` |
| The first free name: the GTN starts at USR000, the GNS at USR001, each as before | GTN PG 7.8; GNS as before | `TestUserWaypoints` |
| The catalog file is written by `nav.WriteJSON` (makes its folder first) | ours | `TestWriteJSON` |
| Bearings, distances and times are formatted by `geo.FormatBearing`, `FormatNM` and `FormatDuration`; the GNS adds its degree sign, "nm" and "1k" | GNS trainer; GTN trainer | `TestFormatBearingNMDuration` |
| Frequencies are rounded to kHz by `navdb.KHz`; the GTN formats them with `navdb.FormatMHz` (two decimals unless the third is needed) | GTN trainer | `TestFrequencyKHz` |
| Forward-looking terrain alerts: a warning when terrain within 30 s is within 100 ft of the aircraft, a caution when terrain within 60 s is inside the flight phase clearance, none below 30 kt or within 2 NM of an airport below 300 ft (`terrain.ForwardAlert`) | GNS PG "Minimum Terrain Clearance Values" | `TestForwardAlert` |
| Clearance by flight phase: 700 ft en route and oceanic, 350 ft terminal and departure, 150 ft approach (`nav.TerrainClearance`) | GNS PG "Minimum Terrain Clearance Values" | `TestTerrainClearance` |
| Map, traffic and nav engine local frames place points by `geo.Offset` (exact distance and bearing from the centre) and find them again by `geo.FromOffset`; vectors use `geo.Polar`. The traffic page's off-scale symbols and motion vectors are drawn from the same offsets | ours | `TestOffset`; the map, hold and turn tests |
| The PROC pages' airport (`nav.Engine.ProcAirport`): a loaded procedure's airport, else the departure airport or the destination, else the nearest airport | GTN trainer (YSBK departures, YSCN approaches going direct to YSCN) | `TestProcAirport` |
| EFB routes: what is offered (`efbroute.Received`) and the answer to Sync Route From Avionics (`efbroute.Requested`). EFB sync is fshub's own, not a Garmin feature | ours | `TestReceivedAndRequested`; unit `TestEFBSync` |
| Airspace messages (`airspace.Notifier`): a condition is announced when it is new or more urgent than the last one announced for that airspace; an airspace that leaves the alert list can alert again; an alarm that is off, or the approach quiet zone, silences a condition but it is still remembered | GNS PG (messages, AUX Setup 1) | `TestNotifier`; gns/unit `TestAirspaceAlertsDefaultOff` |
| Airspace boundaries are walked by `gfx.Outline`, which skips segments that cannot be seen; each unit keeps its own colours and dashes | ours | `TestOutline` |
| Vertical calculator (`nav.VCalc`): target altitude MSL or above the waypoint, before or after it, vertical speed required, time until the profile starts. The GNS VNAV page and the GNC VCALC use it; the GNC applies Above WPT to airports only, as before | GNC PG 4-3; GNS PG VNAV page | `TestVCalc`; gns/unit and gtn/unit VNAV and VCALC tests |
| Path angle maths (`nav.PathNM`, `PathVS`, `PathAngle`, `FlyTime`) for the GTN VNAV profile; plan lengths by `nav.FlightPlan.Distance` | ours | `TestPathMaths`, `TestPlanDistance` |
| Terrain page colour bands: red within 100 ft below or above, yellow within 1000 ft below (`terrain.RelativeTo`); each unit keeps its own colours | both guides' terrain legends | `TestRelativeTo` |
| Nearest lists (`navdb.Nearby`): the 25 nearest of each kind within 200 NM, searched again after a second or half a mile; the pilot's nearest airport criteria filter the airports | GNS PG NRST pages; GTN PG Nearest | `TestNearby`; gns/unit `TestUserWaypoints` |
| The solution is worked out again after each pilot action by one helper (`recompute`) in each unit | ours | the existing unit tests |

## Where the copies differed

| Behaviour | Kept | Why |
|---|---|---|
| Deleting a user waypoint that is in the active flight plan | Refused with "Waypoint in use: X" on both units | The GTN guide says so (PG 7.7.4). The GNS copy deleted it from the database and left the plan holding a waypoint nothing could find. The 530W guide text for this case was not checked; the refusal is the safe choice. Test: nav and gns/unit `TestUserWaypoints` |
| Terrain clearance in oceanic mode | 700 ft on both | Only the GNS listed OCN. Oceanic is en route flying; the engine does not enter OCN yet, so nothing changes in flight. Test: `TestTerrainClearance` |
| Distance to the nearest airport for the terrain alert inhibit | Measured from the present position on both | The GTN used the distance stored with the nearest list, which is refreshed only every few seconds. Test: `TestTerrainAircraft` |
| PROC airport with no plan and no direct-to, for arrivals and approaches | The nearest airport on both | The GNS showed no airport, while its departures already offered the nearest. The GTN offered the nearest for all three, so the pilot always has a list to pick from. Not checked on the 530W trainer. Test: `TestProcAirport` |
| PROC airport when both an arrival and an approach are loaded | The airport of the procedure kind being opened first | The GNS always took the approach's. They differ only for an arrival and approach at different airports. Test: `TestProcAirport` |
| Airspace messages within 30 NM of the airport of a loaded approach | None on both (`airspace.ApproachQuietNM`, `nav.FlightPlan.NearApproachAirport`) | The GNS guide's message list says they are disabled there. The GTN had no quiet zone. The GTN guide text for this case was not checked. Tests: gns/unit `TestAirspaceMessagesQuietNearApproachAirport`, gtn/unit `TestAirspaceQuietNearApproachAirport` |
| When an airspace message repeats | Only when the condition is more urgent than the most urgent one announced for that airspace, on both | The GTN compared with the current condition, so an aircraft moving between ahead and within 2 NM of a boundary was told each time. Test: `TestNotifier` |
| A user waypoint's name | GTN "User Waypoint", GNS blank, as before (`UserWaypoints.Name`). A stored plan waypoint that can no longer be found is now named "User Waypoint" on both | The GNS WPT page shows a name under the ident; its own user waypoints keep none. The lost-waypoint case was already "User Waypoint" in crossfill (`nav.Resolve`) |

## Not done

- The GTN's airspace message quiet zone is taken from the GNS guide; the GTN guide
  was not checked for it.
- The 530W's PROC airport with no flight plan is not checked on its trainer.
- Whether the 530W refuses or warns when deleting an in-use user waypoint
  is not checked against its guide or the trainer.
- The shared core struct both units would embed (plan sharing, direct-to,
  OBS, link settings) is not done. Both units keep their state in unexported,
  lock-guarded fields; a shared struct in another package would need those
  exported. It needs its own change, checked with screenshots.
- The GNC 355 and GTN page twins inside `gtn/unit` (RAIM page, flight plan
  menu actions) are not merged. That also needs screenshot checks.
