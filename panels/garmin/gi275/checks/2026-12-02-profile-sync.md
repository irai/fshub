# Check record: GI 275 crew profile and Standby SYNC (2026-12-02)

## Sources

- GI 275 Pilot's Guide, 190-02246-01 Rev. T ("GI 275 PG"), read as text:
  p. 20 (crew profiles), p. 21 (switching, renaming, exporting and
  deleting profiles), pp. 42 and 61 (the Vspeed values and minimums
  return to their defaults at a restart), pp. 55 and 56 (SYNC Control:
  Standby SYNC and Side SYNC). Its figures were not used.
- No trainer: Garmin has no PC trainer for the GI 275.

## Evidence

- `go test ./panels/garmin/gi275/`: `TestCrewProfile` (a unit restarted
  on the same store), `TestRebaro`, `TestStandbySync` (a standby on the
  in-process bus with a fake simulator: its own setting and altitude, no
  write to the simulator, the system's setting again when sync is on, its
  own CDI source, a restart with sync off), `TestMenuScreens`.
- The System, Setup, SYNC Control, Standby SYNC and Crew Profile menu
  screenshots looked at.
- `go test ./panels/garmin/gdu1210/` with `GDU_SCREENSHOTS` after splitting
  `efis.ReadNav`: all 95 screenshots identical.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| With a crew profile active ('Default' included), every setting the crew changes is saved to it with no crew action | GI 275 PG p. 20 | `TestCrewProfile` |
| The unit starts with the active profile's settings | GI 275 PG p. 20 | `TestCrewProfile` |
| 'Default' is the standard active profile | GI 275 PG p. 20 | `TestMenuScreens` |
| The Vspeed values and the minimum altitude bug return to their defaults at a restart | GI 275 PG pp. 42, 61 | `TestCrewProfile` |
| Standby SYNC is under Menu > System > Setup > SYNC Control, with BARO and CDI Source on or off | GI 275 PG pp. 55, 56 | `TestStandbySync`, `TestMenuScreens` |
| Standby SYNC is available on standby units only | GI 275 PG p. 55 | `TestStandbySync` |
| With a setting's sync off the standby has its own independent BARO setting or CDI source, isolated from the rest of the system | GI 275 PG p. 55 | `TestStandbySync` |

## What differs or is not done

- Only the 'Default' profile: New, Rename, Activate, Copy, Delete,
  Import and Export are not built. fshub keeps the profile in the
  instance's store, one per panel.
- Side SYNC is not built: fshub's cockpit has no pilot and co-pilot
  sides.
- Turning a sync on again makes the unit take the system's setting or
  source; the guide does not say.
- The altitude on the unit's own setting is computed from the
  simulator's with the standard atmosphere.
- The page shown, the knob's function, STD BARO and the map's pan are not
  kept: the flight sets them.
