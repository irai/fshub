# Check record: GI 275D first slice (2026-12-02)

## Sources

- GI 275D Pilot's Guide, 190-03060-00 Rev. C (December 2024, software
  3.40): sections 1.1 to 1.6, 2.1 to 2.3, appendix A. Read as text; its
  figures could not be viewed, so nothing is laid out from them.
- No trainer: Garmin has no PC trainer for the GI 275D.

## Evidence

- `go test ./panels/garmin/gi275d/`: `TestAttitude`, `TestRoundScreen`,
  `TestTapeRanges`, `TestFailures`, `TestUnusualAttitude`, `TestNav`,
  `TestInstallOptions`, `TestMenu`, `TestMenuScreens`,
  `TestMessageIndicator`, `TestScreens`, `TestOnTheBus` (the display on a
  second instance reading a fake simulator through the gateway; the knob
  sets the altimeter, STD BARO and the course).
- `go test ./panels/garmin/efis/` for the shared attitude display.
- `go test ./panels/garmin/gdu1210/` with `GDU_SCREENSHOTS` before and
  after moving the shared code to `efis`: all 95 screenshots identical.
- The screenshots from `GI_SCREENSHOTS` looked at: cruise, climb and turn,
  3-1 metric with the sky pointer and standard symbol, ILS, NO GS, VNE
  and STD BARO, ADC failed on GSL, AHRS failed on GPS track, extreme
  pitch, every menu page.
- The browser page run on an fshub instance flying the demo aircraft:
  three Small knob detents took the setting from 29.91 to 30.00 in, a
  push gave STD BARO and a second push 30.00 in again; a 0.9 s hold on
  the knob's centre opened the menu; touches on NAV, CRS ▶ twice and
  Back set the course from 100° to 102°, read back from the simulator.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| 3-1 or 4-1: attitude, airspeed, altitude, and heading | PG 1-1, 1-3 | `TestScreens`, `TestInstallOptions` |
| One dual knob, only the Small knob pushes; push and hold opens and closes the menu | PG 1-2 | `TestMenu` |
| Message Alert Indicator flashes until the Messages page is viewed, again when messages change | PG 1-3 | `TestMessageIndicator` |
| Red X over failed attitude, air data, heading | PG 1-4, 2-19, 3-21 | `TestFailures` |
| GPS track shown as TRK in magenta without magnetic heading | PG 1-4, 2-14 | `TestFailures` |
| Units: BARO inHg/hPa, ALT/VS feet/metres; the overlay in the other unit | PG 1-5, 2-12 | `TestScreens` |
| Backlight offset with the Small knob or the arrows | PG 1-6 | `TestMenu` |
| Blue sky, brown ground, white horizon; pitch every 2.5° to ±20°, 5° beyond; roll ticks 10, 20, 30, 45, 60; slip/skid under the pointer | PG 2-9 | `TestAttitude`, `TestScreens` |
| Sky or fixed roll pointer; roll arc optional; chevron or standard symbol, white or yellow | PG 2-9, 2-10 | `TestInstallOptions`, `TestScreens` |
| Airspeed tape: labels every 10 kt, ticks every 5; alive at 20, 30 or 40 kt, dashed below | PG 2-11 | `TestScreens` |
| Readout white on red above VNE | PG 2-11, 2-12 | `TestScreens` |
| Altimeter: labels every 100 ft, ticks every 50; minor ticks optional | PG 2-12 | `TestScreens` |
| Small knob turns the setting; a push toggles STD BARO, back to the previous setting or 29.92 | PG 2-13 | `TestOnTheBus` |
| VSI range ±2000/3000/4000 sets the tapes to 60/70/80 kt and 500/600/700 ft | PG 2-14 | `TestTapeRanges` |
| Heading card: heading up, letters at the cardinal points, labels every 30°, ticks every 10° and 5° | PG 2-14 | `TestScreens` |
| Misc field: TAS, GS or OAT, or off | PG 2-15 | `TestMenu`, `TestScreens` |
| CDI and VDI in green; NAV > CRS, CRS DEVS, CRS Select, Mode ILS/BC | PG 2-16, 2-17 | `TestNav`, `TestMenu`, `TestOnTheBus` |
| ILS shown on the front course with the glideslope, NO GS without one | PG 2-17 | `TestNav` |
| GSL altitude from GPS with the ADC failed; the setting disabled | PG 2-19 | `TestFailures` |
| Red extreme pitch chevrons from 40° up and 20° down, or 50° and 30° | PG 2-20 | `TestUnusualAttitude` |
| Beyond +30°/-20° pitch or 38° bank: baro, metric altitude and VDI declutter; menu and buttons unavailable | PG 2-20 | `TestUnusualAttitude` |
| GPS INOP, NAV INOP, AHRS no GPS messages | PG 3-23, 3-24 | `TestMessageIndicator` |

## Touch on the fields (fshub's own)

The guide has the unit worked by the knobs only (PG 1-2), so these have
no source. `TestTouchFields`, `TestBaroEntry`; run in the browser on the
demo aircraft: a touch on the BARO setting opened the keypad, 3 0 1 2 and
Enter set 30.12 in, read back from the simulator; touches on the misc
field and the CDI opened Misc. Field and NAV, and Back went back to the
instruments.

## What differs or is not done

See README.md, "What differs from the real unit". In short: the layout
is from the guide's text only and not checked against a unit; NAV 2,
Mach, the backup battery, AHRS alignment and PFD syncing are not built.
