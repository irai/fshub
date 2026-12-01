# Check record: one GPS system, last input wins (2026-12-01)

## Sources

- User report, 2026-12-01, MSFS 2024 with the PA28 Dakota: a few degrees
  off track, the simulator's CDI showed no deviation. Read live (SimConnect,
  read only): `GPS OVERRIDDEN` 1, `GPS DRIVES NAV1` 1, `GPS IS ACTIVE WAY
  POINT` 0, cross-track 0, `HSI CDI NEEDLE VALID` 0. The GNS 530 and the
  GTN 625 showed the leg to ESGID; the GTN 635, GPS 1's active unit, was
  on its start-up page.
- User request: any navigator of GPS 1 can be used, and the last pilot
  input on any of them sets the system and every other unit (the plan on
  one, a direct-to on another).
- No pilot's guide section covers this. Real units crossfill the flight
  plan only; sharing OBS, SUSP, parallel track, CDI scale and the
  simulator output settings within one GPS system is an fshub addition.
- Trainer: not run.

## Evidence

- `panels/all`: `TestCoupledSimLegStays` (new; it failed before the fix
  with "a navigator dropped the leg while coupled"), `TestGPSSystemLastInputWins`
  (new), `TestCrossfillGTNandGNS` (extended: GPS 2 keeps its own guidance),
  and the existing `TestNavigatorsMirrorSimGPSLeg`,
  `TestDirectToOffSimLegClearsTheLeg`, under `-race` three times.
- `msfs`: `TestGPSLegHiddenWhileOverridden` (new).
- Manual: none with a simulator after the change.

| Behaviour | Source | Test |
|---|---|---|
| While fshub overrides the sim GPS, the sim's leg is "can't be read", not "removed": the navigators keep the leg and the coupler keeps the GPS | user report | `TestCoupledSimLegStays`, `TestGPSLegHiddenWhileOverridden` |
| A navigator that starts while the GPS is overridden flies the same leg (the bus keeps sending the last `SIM_GPS_LEG`) | design | `TestCoupledSimLegStays` |
| The plan entered on one navigator, a direct-to on another, a leg activated on a third: every unit shows the last, and the simulator's CDI flies it | user request | `TestGPSSystemLastInputWins` |
| OBS (and its course), SUSP, parallel track, CDI scale and vectors-to-final travel with the plan, so OBS on any unit is OBS on all | user request (fshub addition) | `TestGPSSystemLastInputWins` |
| A plan edit on one unit keeps the system's OBS and CDI scale (loading a plan used to reset them on the units that took it) | user request | `TestGPSSystemLastInputWins` |
| The simulator output mode and HSI course setting are shared by the units of a GPS system (object `gps.link`) | user request (fshub addition) | `TestGPSSystemLastInputWins` |
| Between GPS systems only the plan crosses: each system keeps its own guidance, and a guidance-only change on one never reloads the other's plan | real crossfill | `TestCrossfillGTNandGNS` |
| A partner's copy of the sim's leg never replaces a plan the pilot built | as SimLeg already did for the sim's own leg | `TestNavigatorsMirrorSimGPSLeg` (under `-race`) |
| A GTN shows a CDI scale it does not offer (5.0 NM from a GNS) as it is, not as Auto | display | none (drawing) |

## Differs or not done

- The CDI's GPS/VLOC choice is HSI 1's nav source, set by the CDI key on a
  GNS (`NAV_SOURCE_SELECT`) and kept in the cockpit profile, not part of
  the shared state.
- The gateway still couples to the first navigator on GPS 1 to send
  (panels/avsys). With the units sharing their state that choice no longer
  changes what the simulator gets, except while a unit is behind. A unit
  that sends but has fallen behind is not passed over yet.
- Auto mode tests the simulator GPS once per flight. A test run while the
  simulator is held (after a crash, in a menu) fails and leaves
  "course only" for the whole flight. Not changed here.
- The copies of the sim's leg stay unversioned. Sending them as plan
  edits was tried: two units reporting the same sim leg change at
  slightly different times looked like two inputs, and a late copy could
  win over the pilot's plan edit.
- No live run in MSFS after the change.
