# Check record: Waypoint Info (2026-11-23)

**Sources:**

- GTN 625/635/650 Pilot's Guide (190-01004-03 Rev P), section 7.
- The GTN 6.72 trainer (GTN 625, demo mode), parked at YSBK and going
  direct to YSCN. Observed: the Waypoint Info page, the YSCN Airport page
  and its Information, Procedures, Runways, Frequencies and Preview windows,
  the CB VOR page and the SB2WM intersection page.

**Evidence:**

- `go test ./gtn/...`, including `wptinfo_test.go`.
- A run of `go run ./cmd/gtn` in a browser: Home > Waypoint Info > Airport
  > Runways, then dragging the map and pressing Direct-To.

## Matches the trainer / guide

| Behaviour | Source | Test |
|---|---|---|
| Waypoint Info page: Airport, INT, VOR, VRP / NDB, User WPT, Create WPT, Import WPTs | trainer | `TestWaypointInfoAirport` |
| Waypoint page header: identifier key (touch to change it with the keypad), symbol, type and name; DIS, and BRG with a relative arrow | trainer, PG 7.1 | `TestWaypointInfoAirport` |
| The Airport page opens on the direct-to airport, else the nearest; each type remembers the last waypoint viewed | trainer (YSCN) | `TestWaypointInfoAirport`, `TestWaypointInfoProcedures` |
| Airport keys: Info, PROC, Runways, FREQ / Preview, WX Data, NOTAMs, VRPs | trainer | `TestWaypointInfoAirport` |
| Each key opens a window over the page. Back closes it, and the keys under it do not respond | trainer | `TestWaypointInfoAirport` |
| Information window: identifier, type, name, city and region, elevation, latitude and longitude | trainer, PG 7.2.1 | screenshots |
| Procedures window: the airport's procedures, approaches first, each labelled with its kind. Touching one opens its PROC page with it chosen | trainer, PG 7.2.3 | `TestWaypointInfoProcedures` |
| Runways window: Runway key, size, surface and lighting beside a map of the airport, with In/Out | trainer, PG 7.2.4 | `TestWaypointInfoAirport` |
| Frequencies window: name and frequency rows, Up/Down, two decimals unless a third is needed ("125.10") | trainer, PG 7.2.5 | screenshots |
| Preview: a north-up map around the waypoint, In/Out, drag to pan | trainer, PG 7.2.2 | `TestWaypointInfoAirport` |
| VOR and NDB pages: location and region, station declination, Preview key, frequency, latitude and longitude, nearest airport with distance and bearing | trainer (CB), PG 7.4/7.6 | `TestWaypointInfoNavaids` |
| Intersection page: region, Preview, latitude and longitude, nearest VOR with distance and radial | trainer (SB2WM), PG 7.3 | `TestWaypointInfoNavaids` |
| Pressing Direct-To on a waypoint page offers that waypoint | GTN behaviour (not observed on the trainer) | `TestWaypointInfoAirport` |

Fixed along the way: touches inside the Flight Plan, Map and Default NAV
menu windows used to reach the keys underneath. All pop-up windows now
absorb them.

## Differs or not available

- **Airport type:** we show Airport, Heliport, Seaplane Base or Closed (from
  OurAirports). The trainer shows "Public" or "Private", which the open data
  doesn't have.
- **Information window:** no fuel or time zone (not in the open data).
- **Runways map:** shows the airport symbol and nearby waypoints only. The
  open data has no runway coordinates, so runways are not drawn. No traffic
  pattern side and no PCL frequency.
- **Frequencies:** no "More Information..." and no RX marks. The 625 has no
  COM radio, so touching a frequency does nothing.
- **VOR class:** not shown (not in the open data). Not available: WX Data,
  NOTAMs, VRPs, Create WPT, Import WPTs and VRP pages, and editing or
  deleting user waypoints.
- **Default VOR and intersection:** the nearest. The trainer opened on CB
  (120 NM) for the VOR, which looks like a remembered choice. Its intersection
  was the nearest.
