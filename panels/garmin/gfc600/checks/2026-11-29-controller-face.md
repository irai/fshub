# Check record: GMC 605 controller face (2026-11-29)

## Sources

- *GFC 600 Pilot's Guide*, 190-01488-00 Rev H (September 2021):
  - 1.2, the GMC 605 equipment figure (a photo of the unit), for the
    layout;
  - 1.4, the controls list and the external controls table;
  - 1.5, the LCD's areas and the LEDs.
  The figure was looked at and described in words; it is not copied or
  committed. The drawing uses our own shapes, colours and font. There is
  no Garmin logo.
- No trainer: Garmin has no GFC 600 trainer.

## Evidence

- `TestScreens` (`panels/garmin/gfc600`): every key's touch area finds
  that key; no keys overlap, and none overlaps the LCD or the wheel; the
  wheel's top half is DN and its bottom half UP; dragging down on the
  wheel raises the VS reference.
- Screens rendered with `GFC_SCREENSHOTS` and looked at: off, HDG/VS with
  GPS and ALTS armed, and abnormal disconnect.
- Run in `fshub.exe -nosim -nohw -panel gfc600` and opened in a browser at
  `/panel/gfc600-1/`. A click on FD lit its LED and showed ROL, PIT and
  ALTS.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| AP, FD and YD stacked on the left, each with a LED to its left | PG 1.2 figure, 1.5 | `TestScreens` (looked at) |
| LCD across the top middle: lateral modes left, vertical modes and reference centre, messages right; active modes large on top, armed modes smaller below | PG 1.2 figure, 1.5 | `TestScreens` (looked at) |
| VS reference drawn with an up or down arrow and its unit (FPM) under it; the second armed vertical mode under the reference | PG 1.2 figure | `TestScreens` (looked at) |
| HDG, NAV, APR, BC, a photocell, then VNV, IAS, VS in one row under the LCD, in two framed groups | PG 1.2 figure | `TestScreens` |
| LVL key blue, above ALT, in a recess right of the LCD | PG 1.2 figure | `TestScreens` |
| Wheel on the far right with DN at the top and UP at the bottom; rolling down is nose up | PG 1.2 figure, 1.4 item 14 | `TestScreens` |
| AP DISC and CWS are not on the controller | PG 1.4 external controls | `TestScreens` (in a YOKE strip under the unit) |

## What differs or is not done yet

- The screen is 800 × 292: the unit face (800 × 248, close to the
  figure's proportions) plus the YOKE strip for AP DISC and CWS, which a
  desk setup needs.
- The figure shows the unit at an angle, so key sizes and gaps are
  estimates.
- The keys have no pressed look, and the LCD and keys do not dim (the
  real unit dims with a dimmer or its photocell, PG 1.4).
- The LCD font is fshub's own (Go Medium), not the unit's.
