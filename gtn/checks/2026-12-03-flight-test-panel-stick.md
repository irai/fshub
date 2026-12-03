# Check record: flight test panel stick (2026-12-03)

Updates [2026-11-25-flight-test-panel.md](2026-11-25-flight-test-panel.md).
The flight test panel (`panels/flightctl`) now flies the aircraft by hand.
Its autopilot box (mode readout, HDG, NAV and ALT) and the altitude UP and
DN are gone. The SPEED slider, the HSI and the CRS and HDG knobs stay.

## Sources

- The user's request: roll left and right, pitch up and down, and a LEVEL
  button that centres both; no autopilot; keep the CDI with CRS and HDG,
  which keep turning while held; keep the speed control. Then: each roll
  click banks the aircraft 5°, not a continuous roll. Then: the stick is
  off while the autopilot flies, and an AP DISENGAGE button turns it off.
- The trainer is not the source here. Its control panel has autopilot
  buttons instead. The stick's layout and step sizes are our own.

## Evidence

- `go test ./panels/flightctl`:
  - `TestStickFliesTheAircraft`: each ROLL click selects 5° more bank, up
    to 30°, and holding the button does not repeat; PITCH moves the
    elevator in steps that stay; the gateway's servos roll toward the
    selected bank and set the elevator; LEVEL releases the controls;
  - `TestStickOffWithTheAutopilot`: with the autopilot on, the stick
    buttons do nothing, a bank held from before is let go, and AP
    DISENGAGE sends the AP master off;
  - `TestHoldRepeats`: on a local screen (panel window, Pi screen) a held
    PITCH button repeats until the finger comes up or slides off, and so
    does the HDG knob; a touch from a bus command never repeats;
  - `TestControlsSendSimCommands`: CRS, HDG and SPEED as before, and no
    autopilot variable is written;
  - `TestBrowserEndpoints`: PITCH and the knobs answer "repeat" (the page
    repeats them while held), ROLL and LEVEL "once".
- `go test ./panels/sim -run TestWithStick`: the stick drives the servos
  only while the autopilot drives no axis; the bank is limited to 45°.
- `go test ./panels/all -run TestFlightPanelFliesTheDemoWithTheGTN`: the
  demo starts holding its altitude, so the stick is off; AP DISENGAGE
  turns that off. Then, with a GTN direct-to YSCN, three ROLL L clicks bank the demo aircraft 15° left
  and hold it there while it turns onto the GTN's course; LEVEL rolls the
  wings level; the HSI matches the GTN; a faster SPEED and PITCH UP climb;
  after LEVEL it holds the new altitude.
- `go test ./bus/labels`: `STICK` in the registry lock and the 1.8 corpus.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| Each ROLL L or R click banks 5° more, and the bank is held | request | `TestStickFliesTheAircraft`, `TestFlightPanelFliesTheDemoWithTheGTN` |
| PITCH UP and DN move the elevator, which stays where it is put | request | `TestStickFliesTheAircraft` |
| LEVEL centres both and lets go of the controls | request | `TestStickFliesTheAircraft`, `TestFlightPanelFliesTheDemoWithTheGTN` |
| No autopilot controls but AP DISENGAGE | request | `TestControlsSendSimCommands`, `TestStickOffWithTheAutopilot` |
| Stick off while an autopilot flies | request | `TestStickOffWithTheAutopilot`, `TestFlightPanelFliesTheDemoWithTheGTN` |
| CRS and HDG keep turning while held | request | `TestHoldRepeats`, `TestBrowserEndpoints` |
| SPEED slider kept | request | `TestControlsSendSimCommands` |
| HSI with the selected nav source | trainer screenshot (earlier record) | `TestHSIShowsTheNavSource` |

## Differs or not done yet

- The 30° bank limit and the elevator step (1% of travel, at most 50%;
  about 200 fpm a press on the demo aircraft at 120 kt) are our choice.
- The bank is held by fshub's servos, the same inner loop the GFC 600
  uses, so starting a bank switches the simulator's own autopilot off.
  The pitch is not held: the elevator stays where it is put.
- Not yet flown on MSFS or X-Plane. There, LEVEL gives the surfaces back
  centred; it does not level the aircraft.
- On a real simulator SPEED still sets `AP_AIRSPEED`, which changes the
  speed only when the aircraft's autopilot holds airspeed. (Changed later
  the same day: SPEED moves `THROTTLE`, on the demo aircraft's scale of
  300 kt at full throttle; the selected airspeed is the autopilot's
  target only.)
- A touch sent from another host's mirror window does not repeat (it has
  no release); the browser page and local windows do.
