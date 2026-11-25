# Check record: Nearest and Waypoint Info pages (2026-11-25)

The GTN Nearest pages were redone to match the trainer. Waypoint Info was
compared too and already matched, apart from data fshub lacks. The changes
apply to the GTN 625 and 635. The GNC 355 keeps its own NRST pages.

## Sources

- The GTN 6.72 trainer set to the GTN 635, at KSLE, driven by mouse input
  and captured with PrintWindow. Nothing was changed on it.
- *GTN 625/635/650 Pilot's Guide*, 190-01004-03 Rev. P, section 13
  (Nearest) and 7 (Waypoint Info).

What the trainer showed:

- **Nearest menu.** Ten tiles: Airport, INT, VOR, VRP, NDB, User WPT,
  Airspace, ARTCC, FSS, WX FREQ.
- **Lists.** Each list has its symbol and "Nearest ..." as the title,
  with column headings beside it. Three rows show at a time with Up and
  Down.
  - **Airport.** The identifier key (with name and symbol), distance and
    bearing with a bearing arrow, and APPR / RWY: the best approach (ILS,
    VFR...) over the longest runway in feet.
  - **Intersection.** A wider identifier key with the region under it
    ("NW USA"), and distance and bearing. No third column.
  - **VOR and NDB.** The frequency, centred in the "Frequency" column. NDBs
    show one decimal ("266.0").
  - **VRP and User Waypoint.** These were empty: "None within 200 NM".
  - **Airspace.** The name in a key with a dashed class symbol ("CL D"),
    and the Status ("Inside of airspace").
  - **ARTCC.** The centre's name, distance and bearing, and a "Multiple
    FREQ" key.
  - **FSS.** The station name, distance and bearing, and a frequency key.
  - **WX FREQ.** One row per weather frequency: the airport key, distance
    and bearing, and a frequency key with its type ("124.55 / ATIS").
- **Waypoint Info menu.** Airport, INT, VOR, VRP, NDB, User WPT, Create
  WPT, Import WPTs.
- **Airport page.** The identifier key with the name, "Public" and its
  symbol, then DIS and BRG. Below are Info, PROC, Runways, FREQ, Preview,
  WX Data, NOTAMs and VRPs (grey).
- **Airport windows.**
  - **Information:** name, city, region, elevation, fuel, time zone and
    position.
  - **Procedures:** the approach list.
  - **Runways:** the runway key, size, surface and traffic, a lighting
    frequency key, and the map.
  - **Frequencies:** a name with "More Information..." and a frequency key
    with RX.
  - **Preview, Weather (METAR) and NOTAMs** ("No NOTAMs available").

## Evidence

- `go test ./...`: all passing. New tests: `TestGTNNearestLists` (every
  list, and a WX FREQ key loading COM standby) and `TestBestApproach`.
- The `GTN_SCREENSHOTS` screens were compared with the trainer captures.
- Run in the app (`fshub -nosim -nohw -panel gtn635`, demo aircraft):
  Nearest and Nearest Airport.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| Ten Nearest tiles in the trainer's order | Trainer | TestGTNNearestLists |
| Airport list: DIS / BRG and APPR / RWY, best approach over the longest runway | Trainer | TestBestApproach, screenshots |
| Intersection list: no third column, wider key, region | Trainer | screenshots |
| VOR and NDB: "Frequency" column, centred, NDB one decimal | Trainer | screenshots |
| VRP: "None within 200 NM" | Trainer | TestGTNNearestLists |
| Airspace: class symbol and Status | Trainer | screenshots |
| ARTCC, FSS, WX FREQ lists with frequency keys loading COM standby, Multiple FREQ window | Trainer; PG 13 | TestGTNNearestLists |
| Waypoint Info menu and airport page keys | Trainer | TestWptInfo* (existing) |

## Differences and not done

- **APPR column.** It is blank for an airport the procedure data does not
  cover. Without a simulator or CIFP file that is every airport. It shows
  VFR only when the data lists the airport without approaches.
- **VRP.** fshub has no VRP data, so the VRP list is always empty.
- **Intersection region.** It is the ICAO region code ("YM"), not the
  trainer's region name ("NW USA").
- **Nearest Airspace.** It no longer shows the floor and ceiling, as the
  trainer does not.
- **Waypoint Info, from data fshub lacks:**
  - the airport's use ("Public"); fshub shows the waypoint type;
  - fuel and time zone in Information;
  - "More Information..." and RX on frequencies;
  - the runway's lighting frequency key and traffic pattern side;
  - WX Data and NOTAMs, which are grey.
- **Log warnings without a simulator.** fshub asks the simulator for each
  nearest airport's procedures. With none running, each airport logs one
  "simulator procedures" warning, then another every 30 seconds while the
  list stays open.
