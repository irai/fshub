# Check record: GI 275 full-screen menu and data entry keypad (2026-12-03)

## Sources

- GI 275 Pilot's Guide figures, shown by the user (not kept in the
  repository): "Battery - Power-Off Menu" (the System menu) and "Data
  Entry" (the keypad). In words:
  - System menu: the title at the top in light blue; large rows down the
    middle, one above the other, the selected one with a cyan rim; a Back
    button on the left with a blue arrow turning back above the word, and
    "Scroll" and "PSH SEL" with a knob icon under it; up and down arrow
    buttons on the right; a scroll bar between the rows and the arrows.
  - Data Entry: the title at the top; the Entered Data field ("00",
    highlighted) with a BKSP button beside it; a keypad of 1 to 9 in
    three rows, then +/- and 0; Back on the left; Enter with a return
    arrow on the right.
- The user (a GI 275 pilot): buttons that enable data entry take digits
  from the screen and from the knob, as the manual says; menus look like
  the real unit with Back on the left; buttons large enough for a finger.
- The guide's text on data entry with the knobs could not be read: the
  PDF was not found at Garmin's usual addresses.

## Evidence

- `go test ./panels/garmin/gi275/`: `TestKeypad` (digits in from the
  right, BKSP, +/- on a signed value only, the knobs' cursor and digit,
  a push entering, out of range keeping the keypad open, Back leaving the
  value), `TestAirspeedsMenu` (a Vspeed's page, the arrows, the keypad,
  Back to the row that opened it), `TestTouchFields` (each ADI field's
  keypad and the knob it keeps, a hold syncing, 30.12 in entered, an out
  of range BARO refused, ALT by the knobs), `TestMenu`, `TestMenuScreens`.
- Screenshots with `GI_SCREENSHOTS`, looked at: `gi275-menu-system.png`,
  `gi275-menu-nav.png`, `gi275-menu-airspeeds-set.png`,
  `gi275-keypad.png`, `gi275-keypad-bad.png`.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| Full-screen menu: title at the top, large rows in the middle, the selected row with a cyan rim | PG figure (System menu) | `TestMenuScreens`, screenshots |
| Back on the left, "Scroll / PSH SEL" under it, up and down arrows on the right, a scroll bar | PG figure (System menu), user | `TestMenu`, screenshots |
| Buttons sized for a finger: rows 260 × 86 px, Back 90 × 124, arrows 80 × 84, keys 84 × 64 on the 480 px screen | User | screenshots |
| The keypad: title, Entered Data, BKSP, 1 to 9, +/-, 0, Back left, Enter right | PG figure (Data Entry) | `TestKeypad`, screenshots |
| Digits can be entered by touch or by the knob | User, PG 1.3 | `TestKeypad` |

## What differs or is not done

- The knobs on the keypad (the Large knob moves the cursor, the Small
  knob turns the digit, a push enters) follow Garmin's usual data entry,
  not the GI 275 guide's text, which was not read. Check them against the
  guide.
- Digits coming in from the right, a value out of range shown by a red
  rim, and which items open the keypad (NAV > CRS, the Vspeeds, Alt Min
  Value, Backlight Offset) are ours. Each Vspeed now has its own page
  (Bug, Speed) so a touch on the speed can open the keypad.
- The ADI's touch fields (BARO, selected altitude, airspeed reference,
  heading) open their keypad on a touch, at the user's request; the guide
  (PG p. 43 to 46) has the touch give the field the Small knob, which it
  still does, after the keypad closes. A touch and hold closes the keypad
  the touch opened and syncs the field. BARO enters inches with two
  decimals (27.94 to 32.01) or whole hPa (946 to 1084); ALT 0 to 50000 ft;
  IAS 20 to 400 kt; HDG 1 to 360°. These ranges are ours.
- The half-screen menu of a primary ADI or HSI keeps its tiles with Back
  below them: no figure of it was available.
