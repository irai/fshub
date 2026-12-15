# Check record: G5 attitude indicator and HSI, first slice (2026-12-15)

## Sources

- G5 Electronic Flight Instrument Pilot's Guide for Certified Aircraft,
  190-01112-12 Rev. L, software 8.00: sections 1 (controls, power,
  backlight, failures, pages, menu, messages), 2 (PFD and HSI pages, CDI,
  VDI), 3 (GFC 500 annunciations, ESP), 4 (GAD 29 GPSS, GAD 13). Text
  only: the figures could not be viewed.
- No trainer: Garmin has none for the G5.

## Evidence

- `go test ./panels/garmin/g5/` (state-level drawing tests, menu and power
  scenarios, and `TestOnTheBus`, the panel on a second instance driving
  the fake simulator through the gateway).
- `$env:G5_SCREENSHOTS` screenshots of each page, looked at.
- The panels run in fshub with the demo aircraft, in the browser.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| Power press turns on; once on, opens the backlight page; again selects Auto; push closes; hold 5 s turns off | PG 1.1, 1.4.2, Table 1-1 | TestPower |
| Knob turns the altimeter setting on the PFD page and the heading bug on the HSI page; push opens the menu | PG Table 1-1, 2.2.2 | TestOnTheBus, TestMenu |
| Push and hold syncs the heading bug (HSI page) and, while editing, the heading or altitude | PG 2.1.3, 2.1.5, 2.2.2 | code |
| ALIGNING after power on; ATTITUDE FAIL and a red X with no attitude | PG 1.3, 1.4.1.1 | TestFailures |
| GPS track in magenta replaces a missing heading; red X with neither | PG 1.4.1.2 | TestFailures |
| HSI page from the menu (when enabled); back to the PFD at an unusual attitude | PG 1.5.1, 2.2 | TestMenu, TestUnusual |
| [!] message indicator, flashing until viewed; Message menu item | PG 1.6 | TestPower |
| Airspeed tape: 10 kt labels, 60 kt in view, bands, 6 s magenta trend, Vspeeds right of the scale | PG 2.1.1 | screenshots |
| Attitude: pitch lines every 2.5°, roll ticks 10/20/30/45/60, ground or sky pointer, slip/skid ball | PG 2.1.2 | TestAttitude |
| Altimeter: 100 ft labels, 20 ft ticks, 400 ft in view, selected altitude box and bug, baro below | PG 2.1.3 | screenshots |
| Altitude alerting: within 1000 ft, 200 ft, deviation in yellow | PG 2.1.3.2 | TestAltitudeAlert |
| Turn rate indicator with standard rate marks and trend | PG 2.1.4 | screenshots |
| Heading tape at the top: 10° labels, 5° and 1° ticks, cyan bug, magenta track, course | PG 2.1.5 | screenshots |
| VSI fixed tape on the right | PG 2.1.6 | screenshots |
| Battery status: charge or time left, colour bands, lightning bolt while charging, always / on battery only | PG 2.1.7 | TestPower |
| HSI rose: 30° labels, 10° and 5° ticks, track triangle and dashed line, bug, course and deviation, TO/FROM | PG 2.2 | TestHSIPage |
| Bearing pointers 1 and 2, cyan, single and double, outside a white ring; None/GPS/VLOC in Setup | PG 2.2.1.1, 2.2.2 | TestHSIPage, TestMenu |
| CDI magenta for GPS, green for VOR/LOC; VDI glideslope, NO GS, glidepath, VNAV | PG 2.3 | screenshots |
| Course menu item with VOR/LOC data | PG 2.3.5 | code |
| AFCS status box: lateral, AP, vertical; active green, armed white; references for ALT, VS, IAS; flashing AP after a disconnect | PG 3.2.6, 3.3 | TestAPBox |
| Command bars, hollow when hand-flying; trim alerts | PG 3.3.3.3, 3.4.1 | screenshots |
| ESP roll limit indicators, menu item | PG 3.5 | screenshots |
| GPSS menu item, hollow bug, amber with no steering | PG 4.1.1 | screenshots |
| GAD 13: OAT, TAS, wind on the HSI | PG 4.2 | TestWind |

## What differs or is not done

- Layout positions and sizes are fshub's: the figures were not seen.
- Setup's GPS Status and About are fshub's; Baro Units in Setup is where
  fshub puts the guide's unit choice.
- ESP has no effect on fshub's autopilots; GPSS sends no steering.
- Not built: OBS menu item, dual-cue flight director, MAXSPD/MINSPD,
  navigator messages (MSG, WPT), the remaining system messages.
- Baro steps 1 hPa a detent in every unit.
