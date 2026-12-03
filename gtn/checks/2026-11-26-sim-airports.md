# Check record: airports from the simulator (2026-11-26)

## Sources

- Trainer: the waypoint keypad shows the best match beside the entry, with
  its identifier and name, while the identifier is typed; Enter takes it
  (first-slice record, 2026-11-23).
- MSFS 2024 SDK: `SimConnect_RequestAllFacilities` (every airport in the
  world: ident, region, position) and `SimConnect_RequestFacilityData`
  (name, runways, procedures).
- Observed on MSFS 2024 (this machine): the world list has 84,521
  airports and is read in about 0.4 s; YBTH answers as "Bathurst", region
  YM, 3 runways; YORG as "Orange".

Fetching airports from the simulator is an fshub addition: the real unit
has its own database. What the pilot sees (best match, name, Enter) follows
the trainer.

## Evidence

- Tests: `TestKeypadPartialAirportName`, `TestFlightPlanSimAirport`
  (GTN 625 and 635, the on-screen Enter key), `TestPartialAirports`,
  `TestFindOrFetch`, `TestWaypointCache*`, `TestToRecvAirportList`,
  `TestGTN635SimAirport` and `TestRemoteWaypointCacheRefresh` (bus, two
  hosts).
- Live run, fshub app with MSFS 2024 and the demo data: on the GTN 635
  Direct-To keypad "YOR" completed to YORA (only in the simulator's list);
  YBTH entered as Bathurst, YM, 282°, 74.0 NM from YSBK; YORG as Orange,
  YM, 276°, 99.2 NM; YORG then appeared in the waypoint cache.
- Later change (2026-12-03): the per-host waypoint cache and its tests
  (`TestWaypointCache*`, `TestRemoteWaypointCacheRefresh`) were removed.
  The gateway's simulator database cache replaces it (`TestGatewayNavCache`,
  `panels/sim/navcache`). The behaviour in the table is unchanged.
- Reported by the user before this fix: YSHL showed in the match box with
  no name; YSRI, entered from the simulator, had FREQ greyed out.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| The best match beside the entry shows ident and name for any airport the simulator has, also one known only from its world list (name shown once the simulator answers, usually within a redraw) | trainer | `TestKeypadPartialAirportName` |
| Enter is available for an ident the database lacks, and takes the simulator's airport | trainer (Enter takes the entry) | `TestFlightPlanSimAirport` |
| Direct-To shows the entered airport's name, region, BRG and DIS | trainer | live run |
| Waypoint Info FREQ is available for an airport from the simulator: its radio frequencies (MSFS `FREQUENCY` records) with the open data's type codes, so the page labels them Tower, Ground, ATIS and so on. YSRI from MSFS 2024: APP 135.9, CTR 124.55, TWR 135.5, GND 121.65 and 128.25, ATIS 126.3 | trainer (FREQ key), SDK | `TestAirportWaypointFreqs` |

## Not done / differs

- Nearest lists and the map show airports known only from the world list
  without a name until one is entered or matched on the keypad.
- MSFS 2020 has no world list; X-Plane 12 and the demo aircraft have no
  facility data, so only the waypoint data's airports are offered there.
- Runway width and surface are not read from the simulator: such runways
  show as soft.
