# Check record: GI 275 airspeed reference button and STD (2026-12-03)

## Sources

- The real unit, as described by the user (a GI 275 pilot): the ADI has
  an airspeed button, and the Barometric Pressure Datafield shows only
  "STD" on the standard setting, so it fits the field. Garmin has no PC
  trainer for the GI 275.
- GI 275 Pilot's Guide, 190-02246-01 Rev. T ("GI 275 PG"): p. 244 (the
  airspeed reference above the airspeed indicator), p. 43 and 44 (the
  touch fields: a touch gives the Small knob, a touch and hold syncs),
  2-13 (STD BARO).

## Evidence

- `go test ./panels/garmin/gi275/`: `TestTouchFields` (a touch on the
  airspeed reference picks it; three detents add 3 kt; a touch and hold
  sets the airspeed) and the earlier STD BARO tests.
- Screenshots with `GI_SCREENSHOTS`: `gi275-page-ADI.png` (the button
  with 140KT above the airspeed tape) and `gi275-vne-std.png` ("STD" in
  the field), looked at.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| An airspeed reference button above the airspeed indicator with the selected airspeed | Real unit (user), GI 275 PG p. 244 | `TestTouchFields`, screenshots |
| A touch gives it the Small knob, which sets the airspeed reference | Real unit (user), GI 275 PG p. 43 | `TestTouchFields` |
| A touch and hold, or a push, sets it to the airspeed | GI 275 PG p. 44 (as for the other fields) | `TestTouchFields` |
| The baro field shows "STD" on STD BARO | Real unit (user) | screenshots |

## What differs or is not done

- The button shows whenever the autopilot reports, with "---KT" when no
  speed is set; the bug on the tape only while the autopilot holds an
  airspeed. When the real unit shows the button is not checked.
- 1 kt a detent and a 20 kt floor are ours.
