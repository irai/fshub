# Check record: Utilities (2026-11-23)

**Sources:**

- GTN 625/635/650 Pilot's Guide (190-01004-03 Rev P), section 14.
- The GTN 6.72 trainer (GTN 625, demo mode), parked at YSBK and going
  direct to YSCN. Observed: the Utilities page (all rows), VNAV Profile,
  Trip Planning (inputs, the Ground Speed keypad, computed data), DALT /
  TAS / Winds, and Flight Timers (Generic, Trip / DEP).

**Evidence:**

- `go test ./gtn/...`, including `util_test.go`.
- A run of `go run ./cmd/gtn` in a browser: Utilities > Flight Timers >
  Start; the generic timer counted 00:00:03, then 00:00:06.

## Matches the trainer / guide

| Behaviour | Source | Test |
|---|---|---|
| Utilities page: three tiles a row in the trainer's order (VNAV, Trip Planning, Fuel Planning / DALT/TAS/Winds, RAIM Prediction, Flight Timers / Scheduled Messages, Checklists, Logs / Clean Screen in the middle), Up/Down | trainer | `TestUtilitiesMenu` |
| Numeric keypad: title, entry with its unit and cursor, BKSP, round 1–5 / 6–0 keys, Enter in the lower right. The hint is "Num Entry / Psh Enter". Back changes to Cancel once something is typed | trainer | `TestTripPlanning`, `TestNumPadFormat` |
| Trip Planning inputs: P.POS (on by default, with a green bar), From (position or waypoint), To (defaults to the active waypoint), Use Sensor Data, Mode, Depart Time and Date (default now), Ground Speed, Compute Data | trainer, PG 14.4 | `TestTripPlanning` |
| Trip Planning results: DIS, DTK, ESA / ETE (hh:mm:ss), ETA / Sunrise and Sunset at the destination, Edit Input Data | trainer, PG 14.4 | `TestTripPlanning` |
| YSBK to YSCN at 120 KT, departing 00:59: ETE 00:08:16 and ETA 01:07 (trainer 00:08:17, 01:07; it has 16.6 NM, we have 16.5) | trainer | `TestTripPlanning` |
| Sunrise / sunset at YSCN on 23-NOV-26: 18:41 / 08:45, the same as the trainer | trainer | `TestSunriseSunset` |
| Flight Plan mode: the active flight plan, Cumulative or one leg | PG 14.4.2 | rendered |
| Fuel Planning: Fuel on Board, Fuel Flow and Ground Speed in; Fuel Required, Fuel at Destination, Time at Destination, Endurance, Range and Efficiency out | PG 14.5 | `TestFuelPlanning` |
| DALT / TAS / Winds: Indicated ALT, BARO, CAS, TAT, TRK, HDG and Ground Speed keys. Results are density altitude, TAS, wind and head or tail wind | trainer, PG 14.6 | `TestDALTTASWinds` |
| Flight Timers, Generic: Direction (Up or Down), Preset (count down only), Start/Stop, Reset (or Preset) Timer. Trip / DEP: Criteria (Power On or In Air), Reset Timer / Reset Time, departure time. Keys switch between the two | trainer, PG 14.2 | `TestFlightTimers` |
| Scheduled Messages: the message list and Create New Message. Message, Type (One Time or Periodic) and Timer keys. Messages appear when due; periodic ones repeat | PG 14.8 | `TestScheduledMessages` |
| Clean Screen ignores touches until HOME | PG 14.7 | `TestUtilitiesMenu` |

## Differs or not available

- **Times are UTC.** The trainer labels them LCL, with its local offset set
  to zero, so the numbers agree. There is no local time zone setting yet.
- **ESA** needs `-terrain` (SRTM tiles), and is blank without it.
- **DALT / TAS / Winds:** Use Sensor Data is unavailable, because fshub
  doesn't read air data (TAT, CAS, baro) from the simulator. The density
  altitude is the usual approximation, 120 ft per °C off standard. TAS
  comes from the density ratio, and TAT is corrected for ram heating.
- **Fuel units:** GL and GPH, with whole numbers on entry. The installer's
  fuel units are not modelled.
- **Not available:** VNAV, RAIM Prediction, Checklists and Logs. They need
  altitude constraints, satellite almanacs, a checklist file and a datacard.
  Event-based scheduled messages are not supported either; only One Time and
  Periodic.
- **The "In Air" threshold is 30 kt** (the guide's example). The real value
  is set by the installer.
- **Message text:** "Generic timer expired" is ours. The trainer's text was
  not observed.
