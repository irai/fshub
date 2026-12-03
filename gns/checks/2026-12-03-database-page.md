# Check record: power-up database page (2026-12-03)

The GNS 530W power-up database page now shows the navigation database's
cycle and its dates, as the trainer's Database Confirmation page does.

## Sources

- 500W Pilot's Guide 190-00357-00 Rev B, "Powering up the 500W-series
  units": the Database Confirmation page shows "the valid operating dates,
  cycle number and database type", acknowledged with ENT.
- GNS 400W/500W trainer (G530SIM, 530W, database 0711), observed at power
  up on 2026-12-03. The self-test shows a splash page, then the land
  database, the terrain, obstacle (with Cycle, Effective, Expires) and
  airport terrain pages while it tests. Then comes the aviation database
  page: "Worldwide" and "Aviation Database" in white, the copyright in
  cyan, then "Cycle 0711", "Effective 25-OCT-07" and "Expires 22-NOV-07"
  (labels in cyan, dates in white), and OK? at the bottom right. Though
  0711 expired long ago, the page shows nothing else.
- AIRAC dates: public (gtn/checks/2026-12-03-database-cycles.md). They
  match the trainer's 0711 dates.

## Evidence

- `go test ./gns/unit -run TestPowerUpSequence` with `GNS_SCREENSHOTS`
  set; looked at `startup-database.png` (cycle 2406, 13-JUN-24 to
  11-JUL-24).

| Behaviour | Source | Test |
|---|---|---|
| "Worldwide" / "Aviation Database" heading | Trainer | TestPowerUpSequence (screenshot) |
| Cycle, Effective, Expires lines; dates as "25-OCT-07" | Trainer; PG | TestPowerUpSequence (screenshot) |
| ENT on OK? goes on to the self-test | Trainer; PG | TestPowerUpSequence |

## Differs or not done

- The copyright line names fshub's data source ("X-Plane navigation
  data", "Simulator navigation data") instead of Jeppesen.
- The splash, land, terrain, obstacle and airport terrain pages are left
  out: fshub has no such databases, and the splash is Garmin artwork.
- The cycle comes from `navdb.Version`: X-Plane's stated cycle, else the
  cycle in effect today.
- AUX Utility's Database Versions page is not built.
