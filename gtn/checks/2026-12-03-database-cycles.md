# Check record: database cycles and validity lines (2026-12-03)

The start-up screen and the database info pages now show the navigation
database's AIRAC cycle and its dates the way the GTN does, so pilots learn
to check them. This applies to the GTN 625, GTN 635 and GNC 355
(`gtn/unit`).

## Sources

- GTN 625/635/650 Pilot's Guide 190-01004-03 Rev. P: 1.4.1 (the start-up
  list gives "valid operating dates, cycle number, and database type";
  "Databases that are not current will be shown in amber"), 8.7.3 (on
  System Status the Effective date is amber before it takes effect and the
  Expires date amber once expired; "unknown" when there is no data), 15.1.3,
  18.2.1 (navigation data has a 28-day cycle).
- GTN 6.72 trainer, GTN 635, database cycle 2409. Start-up list: the
  Navigation line reads the cycle, a comma, "Expired" and the date, as
  "2409, Expired 03-OCT-24". Basemap, Terrain give a version only;
  OBST/HOT and SafeTaxi a cycle and an Expired date. System - Active
  Database Info: a "Navigation Database" heading, then "Region:" and
  "Cycle:" on one row, "Effective:" and "Expires:" on the next, dates as
  "05-SEP-24". The trainer draws the expired dates in white.
- AIRAC dates: public. 2401 took effect on 25 Jan 2024, and a cycle lasts
  28 days. The trainer's 2409 (05-SEP-24 to 03-OCT-24) matches.

## Where the cycle comes from

`navdb.Version` holds the region and cycle of the loaded navigation data.
X-Plane's `earth_fix.dat` states its cycle in its header ("data cycle
2406"), and loading it records the cycle (`LoadXPlaneFixes`), with region
"X-Plane". Data whose files state no cycle (the simulator's own database,
the open data, the demo data) is taken as current: the shown cycle is the
one in effect today, with region "Simulator". The simulators update their
data every cycle, and SimConnect gives no cycle number.

## Evidence

- `go test ./gns/navdb -run Cycle`: cycle dates against published ones
  (2401, 2406, 2409, 2413, 2501, 2313, the 14th cycle of 2020, 0711,
  2612), `CycleAt` at the edges, the header of an `earth_fix.dat`.
- `go test ./gtn/unit -run 'TestDBValidity|TestGTNStartup|TestGNCStatusPages'`,
  with `GTN_SCREENSHOTS` set, and the PNGs looked at.

| Behaviour | Source | Test |
|---|---|---|
| Start-up Navigation line "2409, Expires 03-OCT-24" while current | Trainer; PG 1.4.1 | TestDBValidity |
| "2409, Expired 03-OCT-24" after expiry, amber | Trainer (wording); PG 1.4.1 (amber) | TestDBValidity |
| "2409, Effective 05-SEP-24" before it takes effect, amber | PG 1.4.1, 8.7.3 | TestDBValidity |
| "unknown" with no cycle | PG 8.7.3 | TestDBValidity |
| Start-up lines Navigation, Basemap, OBST/HOT, SafeTaxi, Terrain in that order; the three fshub lacks say "Not Available" | Trainer (lines); fshub (wording) | TestDBValidity (screenshot) |
| Active Database Info: Region / Cycle, Effective / Expires rows | Trainer; PG 15.1.3 | TestDBValidity (screenshot) |
| Effective amber before, Expires amber after | PG 8.7.3 | TestDBValidity |
| GNC 355 Active Databases window: region, cycle, dates | PG 2-66 | TestGNCStatusPages |
| Cycle from the X-Plane header; else the current cycle | fshub | TestXPlaneFixesCycle |

## Differs or not done

- The trainer draws expired dates in white; fshub follows the guide and
  draws them amber.
- fshub has no basemap, obstacle or SafeTaxi data. The start-up list keeps
  their lines in the trainer's order (Navigation, Basemap, OBST/HOT,
  SafeTaxi, Terrain) and says "Not Available" on each. The guide's word for
  missing SafeTaxi data is "unknown" (PG 8.7.3). The Active Database Info
  page leaves them out. Terrain gives where its tiles come from, not a version. Procedures
  and airspace are part of the navigation database, as on the GTN.
- Region names the source ("X-Plane", "Simulator"), not a Garmin coverage
  code such as "WW-ADB2".
- With MSFS the cycle is the one in effect today, not one the simulator
  states. With X-Plane fixes and MSFS procedures, the cycle shown is
  X-Plane's.
- No database update prompt and no Standby databases.
