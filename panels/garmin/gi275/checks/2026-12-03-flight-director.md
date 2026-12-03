# Check record: GI 275 flight director bars (2026-12-03)

## Sources

- The real unit, as described by the user (a GI 275 pilot): the ADI
  shows the flight director bars.
- GI 275 Pilot's Guide, 190-02246-01: the ADI figure that names the
  buttons, supplied by the user. In words: a magenta wedge each side
  under the yellow aircraft symbol, from its centre out past its wing
  tips.
- No trainer exists for the GI 275.

## Evidence

- `go test ./panels/garmin/gi275/`: `TestFlightDirector` (no bars with
  the flight director off; under the symbol on the command; 5 degrees
  above it for a 5 degree pitch-up command; the GFC 600's flight
  director replaces the simulator's).
- Screenshot with `GI_SCREENSHOTS`: `gi275-fd.png`, looked at.
- Not run in the app with a simulator or the GFC 600 panel.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| Magenta command bars under the aircraft symbol while the flight director is on | Real unit (user), PG figure | `TestFlightDirector` |
| The bars move with the commanded pitch and bank relative to the aircraft | PG figure | `TestFlightDirector` |

## What differs or is not done

- The real unit, as described by the user: aligned, the aircraft symbol
  fits neatly inside the flight director's chevron and the two do not
  overlap. Done: the bar lies along the top of the symbol's wing;
  `TestFlightDirector` checks the symbol is whole under it.
- The real unit, as described by the user: the flight director's
  chevron is as long as the aircraft symbol's; the misc field is at the
  side against the rim, not on a row of its own, and the heading arc is
  directly under the autopilot row. Done; `TestFlightDirector`,
  `gi275-ap-bar.png` and `gi275-msg.png` looked at. Putting the Message
  Alert Indicator against the right rim is ours.
- Single-cue bars only; with the standard aircraft symbol the real unit
  may show another cue. Not checked.
- The pitch command is drawn up to 15 degrees from the aircraft, as on
  the GDU 1210.
- The bars stay at an extreme attitude; whether the real unit removes
  them is not checked.
- The autopilot mode bar is drawn (`apbar.go`, `TestAPBar`,
  `gi275-ap-bar.png`): three cells under the HDG and BARO buttons, as in
  the figure ("LVL", "AP YD", "LVL" in green). The HDG and BARO buttons,
  the CDI and the foot of the scales moved up to make room, as the
  figure has them. Flashing of a changed mode and of AP after a
  disconnect follows the GFC 600 guide (1.5) as on the GDU 1210; neither
  is checked against a GI 275. Not run with a simulator or the GFC 600
  panel.
