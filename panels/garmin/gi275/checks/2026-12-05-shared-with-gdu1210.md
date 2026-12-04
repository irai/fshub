# Check record: drawing and data shared with the GDU 1210 (2026-12-05)

The GI 275 and the GDU 1210 had their own copies of several instruments
and computations. They now share one copy in `panels/garmin/efis`. The
unit also sends through `avsys.Controls` only, and reads the autopilot
references from its AP unit. This record lists what that changed on the
screen and in behaviour.

## Sources

- GI 275 Pilot's Guide, 190-02246-01 Rev. T: 1.3 (Data Entry), 2-9 (roll
  scale and standard rate pointers), 2-12 (flight director), 2-14
  (minimums), the Terrain and Fuel pages.
- AGENTS.md, "Systems and primaries", rule 4: a unit follows the
  simulator's read-back, except fields it just changed, held for the
  settle time. `avsys.Shared` does this; a panel does not hold its own.
- No trainer exists for the GI 275.

## Evidence

- `go build ./...`, `go vet ./...`, `go test ./...`.
- `go test ./panels/garmin/efis/`: `TestKeypadEntry`, `TestDestDistance`.
- `go test ./panels/garmin/gi275/`: `TestKeypad`, `TestTouchFields`,
  `TestMinimumsBug`, `TestStandardRatePointers`, `TestOnTheBus`,
  `TestDataField`.
- Screens of every gi275 screenshot test (`GI_SCREENSHOTS`) before and
  after, compared pixel by pixel. The differences are listed below. The
  MSG key's flash differs between runs because it follows the clock.
- Not run in the app with a simulator.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| Pitch ladder: lengths and labels every 10°, drawn by `efis.ADI.Ladder` with `efis.LadderGI275` | PG 2-9 | `TestScreens` |
| Flight director bars: magenta, as wide as the aircraft symbol | PG 2-12 | `TestScreens` (`gi275-fd`) |
| Minimums bug colours | PG 2-14 | `TestMinimumsBug` |
| Keypad: the first digit clears the field, a digit pushes the first one out, BKSP, +/- only where signed, the knobs edit the digit under the cursor | PG 1.3 | `TestKeypad`, `TestKeypadEntry` |
| Altimeter, altitude, airspeed and heading fields set the simulator through the actuators | AGENTS.md | `TestTouchFields`, `TestOnTheBus` |

## What differs

- **Standard rate pointers.** The wedges are the TXi's, scaled to the
  GI 275: their base is about 16 px from the roll scale instead of 12,
  so they are a little longer.
- **Pitch ladder.** The right end of each line is one pixel further
  right, from the shared rounding.
- **Flight director bars.** The bars' offsets now scale with the
  display (`ADI.K`), which moves them by less than a pixel.
- **Distance to destination.** It is now the TXi's rule. From the active
  waypoint, along the legs. On a Direct-To to a waypoint of the plan, to
  that waypoint and then along the plan. On a Direct-To off the plan, to
  that waypoint only. Before, on any Direct-To, the GI 275 measured
  straight to the plan's last waypoint. That is not the route flown.
- **Fuel at destination** follows from the distance above. Range and
  fuel at destination now need a ground speed of 30 kt or more (was more
  than 30 kt), the same as the TXi.
- **Autopilot references.** The heading bug, selected altitude and
  selected airspeed are read from the AP system's shared state
  (`avsys.Controls.APC`), not from `AP_STATE` with a private hold. With a
  gateway that has no systems (Direct mode) there is no settle hold.
