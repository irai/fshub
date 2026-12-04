# Check record: drawing and data shared with the GI 275 (2026-12-05)

The GDU 1210 and the GI 275 had their own copies of several instruments
and computations. They now share one copy in `panels/garmin/efis`. The
display also sends through `avsys.Controls` only, and reads the autopilot
references from its AP unit. This record lists what that changed on the
screen and in behaviour.

## Sources

- TXi Pilot's Guide, 190-01709-00: 3-13 (keypads), 3-17 (standard rate
  indicators), 3-37 and 3-44 (minimums), 4-22 (flight director), 9-83
  (fuel computer); the terrain legend (Terrain Menu > Legend).
- AGENTS.md, "Systems and primaries", rule 4: a unit follows the
  simulator's read-back, except fields it just changed, held for the
  settle time. `avsys.Shared` does this; a panel does not hold its own.
- No new trainer observation.

## Evidence

- `go build ./...`, `go vet ./...`, `go test ./...`.
- `go test ./panels/garmin/efis/`: `TestKeypadEntry`, `TestDestDistance`.
- `go test ./panels/garmin/gdu1210/`: `TestStandardRateBank`,
  `TestFuelComputer`, `TestOnTheBus` (the panel's writes go through the
  actuators), `TestControlScreens`, `TestEngineScreens`.
- Screens of every gdu1210 screenshot test (`GDU_SCREENSHOTS`) before and
  after, compared pixel by pixel. The only differences are the flight
  director bars, in the four screens that show them.
- Not run in the app with a simulator.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| Pitch ladder (lengths, labels every 5°) unchanged, drawn by `efis.ADI.Ladder` with `efis.LadderTXi` | trainer | `TestScreens` (pixel compare) |
| Standard rate indicators unchanged (`efis.ADI.StandardRate`) | PG 3-17 | `TestStandardRateBank` |
| Minimums bug colours: cyan, white within 100 ft, yellow below | PG 3-37, 3-44 | `TestPhase5Screens` |
| Keypads: the first key replaces the value, +/- keeps it, BKSP, a full field refuses a digit | PG 3-13, trainer | `TestControlScreens`, `TestKeypadEntry` |
| Fuel computer: endurance, range, efficiency, at destination | PG 9-83 | `TestFuelComputer` |
| HDG, ALT, VS, IAS and BARO knob writes reach the simulator through the AP and baro actuators | AGENTS.md | `TestOnTheBus` |

## What differs

- **Flight director bars.** Both displays now draw the GI 275's bar,
  scaled to the display. On the TXi the bars are shorter (68 px a side
  instead of 82) and thinner, so they match the aircraft symbol's
  width. The pilot's guide shows the bars as wide as the symbol.
- **Terrain legend.** Its middle row reads "-100 to -1000FT" (the unit
  was missing) and the rows are spaced to fill the box.
- **Destination distance on a Direct-To.** On a Direct-To to a waypoint
  of the flight plan, the fuel computer now adds the legs after that
  waypoint. Before, it used the distance to the Direct-To waypoint only.
  A Direct-To off the plan is unchanged.
- **BARO keypad.** The field holds four digits; the decimal point is
  not counted. 29.92 is entered the same way as before.
- **Autopilot references.** The heading bug, selected altitude, vertical
  speed and selected airspeed are read from the AP system's shared state
  (`avsys.Controls.APC`), not from `AP_STATE` with a private hold. With a
  gateway that has no systems (Direct mode) there is no settle hold: the
  value follows the simulator.
- The test `TestPhase5Screens` keeps its name so that older check records
  still point at it. `phase5.go` is now `pfdrefs.go`.
