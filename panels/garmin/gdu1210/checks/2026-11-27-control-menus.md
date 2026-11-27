# Check record: PFD control menus and keypad (2026-11-27)

## Sources

- G500/G600 TXi Pilot's Guide, 190-01717-10 Rev. T:
  - 3-12: the PFD controls; one is active at a time, and control goes
    back to heading 10 s after the last entry;
  - 3-13: touch and touch: the menu slides up from the bottom, the centre
    key opens a keypad, more controls sit left and right;
  - 3-14: each control's menu options;
  - 3-41: the lower half of the altitude tape opens the MINS keypad;
  - 3-52: HDG SYNC and HDG;
  - 3-62: GPS AUTO course has no touch key.
- TXi trainer v3.85, full PFD layout, observed on screen:
  - touching HDG opens a "Heading" menu at the foot of the PFD with HDG
    SYNC and HDG 166°; the Menu key becomes Close and the MFD key goes;
  - Altitude: MINS SYNC (greyed) and ALT 5300; Airspeed: IAS SYNC and
    IAS 100; Vertical Speed: VS SYNC and VS 0; Barometer: STD BARO with an
    on/off bar and BARO 29.92 IN; Course with GPS1: "GPS1", "AUTO", 150° in
    magenta, no keys;
  - the value key opens a keypad at the lower left: the function, the
    value highlighted, Backspace, round keys 1 to 9 and 0, Back in the
    Close key's place, Enter right of the keypad; the bar reads "Push
    Enter";
  - VS keypad: +/- and 00 either side of 0; BARO keypad: a point right of
    0;
  - typing 2 7 0 and Enter set the heading bug to 270°, closed the keypad
    and left the menu open;
  - the menu and keypad closed by themselves after some seconds without
    input.
  The trainer was left as found (heading bug 166°).

## Evidence

- `go test ./panels/garmin/gdu1210/`: TestControlMenus drives HDG, VS,
  ALT, IAS, BARO and MINS by touch and checks the SIM_SET commands, the
  refused 400°, Back, Close and the 10 s return to heading;
  TestControlScreens saves each menu and keypad.
- Live on a second instance: HDG menu and keypad opened from the browser,
  digits typed, Back and Close (no value entered: the instance was on a
  live simulator).

| Behaviour | Source | Test |
|---|---|---|
| Touching a control gives it the knob and opens its menu | PG 3-13, trainer | TestControlMenus |
| SYNC key on the left, value key in the middle | PG 3-14, trainer | TestControlScreens |
| Value key opens the keypad; Enter sets the value and keeps the menu | PG 3-13, trainer | TestControlMenus |
| VS keypad +/- and 00; BARO keypad point | trainer | TestControlMenus |
| Push of the knob is Enter while the keypad is open | trainer ("Push Enter") | TestControlMenus |
| Close in the Menu key's place; Back on the keypad | trainer | TestControlMenus |
| Back to heading 10 s after the last input | PG 3-12 | TestControlMenus |
| GPS course: AUTO, no keys | PG 3-62, trainer | TestControlScreens |
| Lower altitude tape opens the MINS keypad | PG 3-41 | TestControlMenus |

## Added 2026-11-28: MINS SYNC and the VOR1 course preset

Sources:

- PG 3-14: the Altitude menu has MINS SYNC; the Course menu has VOR(1/2)
  PRESET on GPS.
- PG 3-40: MINS SYNC "synchronizes altimeter bug to the MDA/DH
  setting". It needs barometric minimums and a valid minimums altitude.
- PG 3-62: on GPS the course is automatic, with no touch key. VOR1 PRESET
  sets the VOR course ahead of switching to VLOC, from its key and
  keypad or the inner knob.

Evidence: TestMinsSyncAndPreset checks that MINS SYNC does nothing
without minimums and sets AP_ALTITUDE to them with. It checks that the
preset key opens the keypad at NAV 1's OBS and that Enter sets NAV_OBS.
TestControlScreens saves the Altitude menu with minimums set, the GPS
Course menu and the preset keypad.

| Behaviour | Source | Test |
|---|---|---|
| MINS SYNC sets the altitude bug to the minimums | PG 3-40 | TestMinsSyncAndPreset |
| MINS SYNC grey and inactive without minimums | PG 3-40, trainer | TestMinsSyncAndPreset |
| GPS course AUTO with no key; VOR1 PRESET key beside it | PG 3-62 | TestControlScreens |
| PRESET keypad sets NAV 1's OBS | PG 3-62 | TestMinsSyncAndPreset |
| Inner knob on GPS turns the preset | PG 3-62 | not tested (needs the bus) |

The trainer's Course menu on GPS showed no PRESET key, perhaps because of
its configuration. fshub follows the guide.

## Differs or not done yet

- ALT CAP, VS AUTO/ENG, AP HDG REF (autopilot-specific), the baro PRESET
  and the IAS/Mach switch are not built.
- fshub's minimums are always barometric, so MINS SYNC needs only a
  minimums altitude.
- Values out of range are refused silently; the trainer's message for
  them was not observed.
- The keypad for ALT and IAS has no 00 key; only the VS and BARO keypads
  were observed.
