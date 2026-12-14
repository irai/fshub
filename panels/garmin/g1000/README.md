# G1000 PFD and MFD

A clean-room G1000-style integrated flight deck: two panel types, the PFD
(`garmin.g1000pfd`, short name PFD) and the MFD (`garmin.g1000mfd`, MFD).
Both are 1024 x 768 screens in the same GDU 1040-style bezel, with twelve
softkeys under the screen.

The source is the G1000 Pilot's Guide for Cessna Nav III, 190-00498-08
Rev. A ("PG" below). Nothing comes from Garmin software, databases or
artwork. See `gns/README.md` for the clean-room rules.

## How it fits fshub

- Each display is a navpanel navigator with its own FMS. The two are
  units of GPS 1, so crossfill keeps their flight plans, direct-to and
  approach the same. A plan entered on the PFD is on the MFD.
- Each display is also a unit of COM, NAV, XPDR and the autopilot
  controls (APC) through `avsys.Controls`. The cyan tuning box picks
  COM1/COM2 or NAV1/NAV2 (index 1 or 2).
- The autopilot keys go to the AFCS role (the GFC 600 panel) when one is
  on the bus. With none, they toggle the simulator's own autopilot
  through APC.
- The heading bug is the pilot's: only the HDG knob and HDG sync write it.

Run it with `fshub -panel g1000pfd` or `-panel g1000mfd`, and turn on the
demo aircraft from the Flight page.

## What works

PFD:

- Attitude, speed tape with trend and Vspeed flags, altitude tape with
  selected altitude, altitude alerting, baro (IN, HPA or STD), VSI,
  glideslope, HSI (360 or arc), bearing pointers, OAT, wind (three
  options), DME, transponder box and clock (PG 2).
- The softkeys at every level: INSET, PFD (SYN VIS, DFLTS, WIND, DME,
  BRG1, HSI FRMT, BRG2, ALT UNIT, STD BARO), OBS, CDI, DME, XPDR (STBY,
  ON, ALT, GND, VFR, CODE, IDENT), CODE (0-7, IDENT, BKSP), TMR/REF, NRST,
  ALERTS (PG 1.6, 2, 4.4).
- Transponder code entry: the code becomes active 5 s after the fourth
  digit, and an entry is cancelled after 10 s without a digit. IDENT
  shows IDNT for 18 s and returns to the top-level softkeys. VFR toggles
  1200 and the previous code (PG 4.4).
- CDI steps GPS, VOR1/LOC1 and back to GPS, and moves the tuning box to
  NAV1 (PG 2, Figure 2-21).
- The inset map, the TMR/REF window (timer, Vspeeds, minimums), the NRST
  window, the alerts window.

MFD:

- The engine strip (manifold pressure, RPM, fuel flow, oil, EGT, fuel
  quantity) with the ENGINE, LEAN and SYSTEM pages (PG 3).
- Page groups MAP, WPT, AUX, FPL and NRST, chosen with the FMS knobs
  (PG 1.7): the navigation map, traffic map, airport, intersection, VOR
  and NDB information, system setup and status, the active flight plan,
  the stored flight plans and the nearest airports, intersections, NDBs
  and VORs.
- The navigation status bar with four configurable fields (default GS,
  DTK, TRK, ETE; PG 5.1).
- MAP softkeys and the map range from the joystick.

Both displays:

- Direct-To (PG 5.5): spell an identifier with the FMS knobs, or pick from
  the FPL, NRST and RECENT lists; ENT, then ACTIVATE?, then ENT. The
  default is the highlighted flight plan waypoint, the nearest airport in
  the NRST window, or the waypoint page shown. MENU offers "Cancel
  Direct-To NAV".
- The flight plan (PG 5.6): insert before the cursor, remove with CLR and
  OK, activate a leg, invert, delete with "Delete all waypoints in flight
  plan?". A new plan becomes active as it is built.
- Stored flight plans: 99 slots, store, activate, invert, copy and delete
  with confirmations.
- Procedures (PG 5.8): PROC, then SELECT APPROACH, ARRIVAL or DEPARTURE.
  Pick the airport, procedure, transition and minimums, then LOAD? or
  ACTIVATE?. The PROC window offers Activate Approach (the default when
  one is loaded), Activate Vector-To-Final and Activate Missed Approach.
  "NOT APPROVED FOR GPS" shows on approaches that are not GPS approaches.
- The radios: dual knobs, the transfer keys, COM transfer held 2 s for
  121.500, the volume and squelch pushes, NAV ID.
- The autopilot keys AP, FD, HDG, ALT, NAV, VNV, APR, BC, VS, FLC, NOSE UP
  and NOSE DN (PG 7.1), HDG sync and CRS centre.
- MENU with "NO OPTIONS" when a page has none; CLR held on the MFD returns
  to the navigation map.

## Softkey positions

The guide names every softkey but shows the positions only in figures.
The XPDR and CODE positions come from Figure 4-30. The others are read
from the figures as well as the text allows and may be one position off:

| Level | Softkeys, 1 to 12 |
|---|---|
| PFD top | -, INSET, -, PFD, OBS, CDI, DME, XPDR, IDENT, TMR/REF, NRST, ALERTS |
| INSET | OFF, DCLTR, WX LGND, TRAFFIC, TOPO, TERRAIN, STRMSCP, NEXRAD, XM LTNG, METAR, BACK, ALERTS |
| PFD | SYN VIS, DFLTS, WIND, DME, BRG1, HSI FRMT, BRG2, -, ALT UNIT, STD BARO, BACK, ALERTS |
| WIND | -, -, OPTN 1, OPTN 2, OPTN 3, OFF, -, -, -, -, BACK, ALERTS |
| XPDR | -, -, STBY, ON, ALT, GND, VFR, CODE, IDENT, -, BACK, ALERTS |
| CODE | 0, 1, 2, 3, 4, 5, 6, 7, IDENT, BKSP, BACK, ALERTS |
| MFD map | ENGINE, -, MAP, -, -, -, -, DCLTR, SHW CHRT, -, -, CHKLIST |
| MFD MAP | TRAFFIC, PROFILE, TOPO, TERRAIN, AIRWAYS, STRMSCP, NEXRAD, XM LTNG, METAR, LEGEND, BACK |

## What differs from the guide

- GND sends ON to the simulator and shows GND on the display: the bus has
  no ground state.
- No synthetic vision, weather, NEXRAD, lightning, METARs, charts or
  checklists. Their softkeys are grey.
- The CDI does not offer VOR2/LOC2: fshub has no second NAV receiver on
  the bus.
- No map pointer (the joystick only sets the range), no airways and no
  VNV direct-to.
- Stored flight plans keep their waypoints, not their procedures.
- ENT in the NRST window tunes the airport's first frequency into the COM
  standby.
- The AFCS mode annunciation is in the second row of the top bar.
- BC and VNV need the GFC 600 panel; the simulator's own autopilot has no
  VNV through APC.
- No reversionary mode and no audio panel; use the `simple` audio panel.

## Tests

- `g1000_test.go`: the softkey levels, transponder code entry, Direct-To,
  the flight plan window, procedure loading at the fictional KXMP, MFD page
  selection, MENU, and drawing every page and window.
- `panels/all/g1000_test.go`: both displays on the in-process bus with the
  demo aircraft: crossfill, the squawk, COM tuning and the autopilot keys
  reaching the simulator.

Set `GTN_SCREENSHOTS` to a folder to save PNGs of each screen.
