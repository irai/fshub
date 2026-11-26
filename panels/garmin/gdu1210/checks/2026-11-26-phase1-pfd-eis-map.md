# Check record: GDU 1210 phase 1, PFD, EIS and map (2026-11-26)

## Sources

- G500/G600 TXi Pilot's Guide, 190-01717-10 Rev. T, sections 3 (PFD), 4
  (AFCS) and 5 (MFD), read from the copy that ships with the trainer.
- TXi trainer v3.85 ("TXi Trainer - GDU1"), observed on screen at power-up
  in the split MFD/PFD/EIS layout. The PFD takes about 40% of the width,
  the MFD the middle and the EIS a strip on the right. A knob function bar
  ("Push Sync | HDG | ALT | VS | IAS | CRS | BARO") runs along the bottom.
  The airspeed tape is on the left with a selected airspeed box above it
  and TAS/GS below. The altimeter is on the right with the selected
  altitude above it (cyan), the baro setting below it (cyan, inches) and
  the VSI scale to its right (marks 1 and 2). HDG (cyan), the current
  heading (white on black) and CRS (magenta) sit above a 360° HSI. The
  wind field reads "No Wind Data" on the ground, and a UTC clock sits at
  the lower left. The EIS has MAP and RPM dials, a vertical fuel flow tape,
  EGT with 50 °F divisions, oil pressure, oil temperature and fuel pressure
  bars, four fuel quantity bars, and amps and volts.
- Nothing was read from the trainer's files. No screenshot is committed.

## Evidence

- `go test ./panels/garmin/gdu1210/`: attitude direction (pitch and bank),
  red X on failed data, TAS, VSI scale, trend rates, and the display on a
  second instance reading the gateway and sending knob commands.
- Ran with the demo aircraft and a GTN 625 on an in-memory bus. Looked at
  it in a browser while the aircraft turned onto a direct-to, the heading
  bug moved 20° with the knob, and the selected altitude moved 500 ft.
- Ran the built `fshub.exe` next to an fshub instance connected to MSFS:
  the GDU 1210 showed the parked aircraft's heading, RPM and OAT from the
  bus.

| Behaviour | Source | Test |
|---|---|---|
| Split layout: PFD, MFD, EIS, knob bar | trainer | TestScreens (looked at) |
| Pitch scale every 2.5°, labels every 5° | PG 3-18, trainer | TestAttitude |
| Roll scale 10/20/30/45/60, roll pointer, slip/skid | PG 3-17, 3-18 | TestScreens (looked at) |
| Standard rate turn marks from TAS, from 60 kt, at most 30° | PG 3-17 | looked at |
| Airspeed and altitude trend vectors, 6 s, magenta | PG 3-27, 3-36 | TestTrends |
| Selected altitude box turns cyan within 1000 ft | PG 3-40 | live demo run |
| Baro in cyan below the altimeter, STD at 29.92 | PG 3-37 | looked at |
| Standard VSI without a numeric field in the 3-pane layout | PG 3-48 | looked at |
| HSI: heading bug cyan, track diamond magenta, turn rate 6 s trend | PG 3-51 | live demo run |
| GPS course magenta, VLOC green, TO/FROM arrow | PG 3-51 | TestScreens |
| Wind: No Wind Data below 30 kt GS, Calm at 2.5 kt or less | PG 3-77 | looked at |
| Red X when attitude or air data is missing | PG section 10 | TestFailures |
| HDG, ALT and VS knobs reach the simulator | PG 3-40, 3-52 | TestOnTheBus |

## Differs or not done yet

- The ground is brown (no SVT); the trainer shows SVT.
- The trainer's PFD shows the HSI map with a deviation strip. Phase 1
  draws the standard HSI.
- MAP, fuel pressure, fuel quantity, CHT, amps and volts show dashes. The
  ENGINES label does not carry them yet (phase 2).
- The selected airspeed shows dashes, and BARO STD by push is not done
  (phase 4).
- Aircraft profile (V-speeds, gauge ranges) is a fixed default (phase 2).
