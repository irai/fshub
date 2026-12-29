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
- The selected altitude (the ALT knob) is shared in the same way as the
  heading bug: a turn on either display shows on both, on every other unit
  of the autopilot controls, and goes to the simulator. The altitude an
  autopilot holds in ALT is a separate number, shown in the AFCS box.

Run it with `fshub -panel g1000pfd` or `-panel g1000mfd`, and turn on the
demo aircraft from the fshub window.

## What works

PFD:

- Attitude, speed tape with trend and Vspeed flags, altitude tape with
  selected altitude, altitude alerting, baro (IN, HPA or STD), VSI,
  HSI (360 or arc), bearing pointers (NAV, GPS, ADF), OAT, wind (three
  options), the DME window, transponder box and clock (PG 2).
- Vertical deviation (PG 2.1): the glideslope as a green diamond, the GPS
  approach glidepath (LNAV+V, L/VNAV, LPV) as a magenta diamond, the
  baro-VNAV path as a magenta chevron with the VNV target altitude, "NO GP"
  when an approach is downgraded and "NO GS" on a localizer without a
  glideslope.
- Synthetic vision (PG 8): PFD, SYN VIS, SYN TERR draws the terrain from
  the user's terrain data, with runways (white within 45° of the heading,
  grey beyond, the approach runway outlined; between their thresholds, on
  level ground), the flight path marker and a
  pitch scale cut to 10° up and 7.5° down. PATHWAY, HRZN HDG and APTSIGNS
  add pathway boxes, horizon headings every 30° and airport signs; they
  are grey until SYN TERR is on. The drawing is shared with the TXi
  (panels/garmin/efis/svt.go).
- The ADF/DME window (ADF/DME softkey; PG 4.5): the ADF's active and
  standby frequencies (190 to 1799.5 kHz, a digit at a time with the FMS
  knobs, ENT swaps), its mode (ANT, ADF, ADF/BFO, ANT/BFO) and the DME
  pairing (NAV1, NAV2, HOLD).
- The softkeys at every level: INSET, PFD (SYN VIS, DFLTS, WIND, DME,
  BRG1, HSI FRMT, BRG2, ALT UNIT, STD BARO), OBS, CDI, ADF/DME, XPDR (STBY,
  ON, ALT, GND, VFR, CODE, IDENT), CODE (0-7, IDENT, BKSP), TMR/REF, NRST,
  ALERTS (PG 1.6, 2, 4.4).
- Transponder code entry: the code becomes active 5 s after the fourth
  digit, and an entry is cancelled after 10 s without a digit. IDENT
  shows IDNT for 18 s and returns to the top-level softkeys. VFR toggles
  1200 and the previous code (PG 4.4).
- CDI steps GPS, VOR1/LOC1 and back to GPS, and moves the tuning box to
  NAV1 (PG 2, Figure 2-21).
- The inset map, the TMR/REF window (timer, Vspeeds, minimums), the
  alerts window.
- The NRST window (PG 5.3, 4.2): the nearest airports with bearing,
  distance, a COM frequency and the longest runway. The cursor steps
  through each identifier and its frequency: ENT on a frequency loads the
  COM standby, ENT on an identifier shows the Airport Information window,
  and ENT or CLR there returns on the next airport.

MFD:

- The engine strip (PG 3). ENGINE: manifold pressure, RPM, fuel flow,
  oil pressure and temperature, EGT, vacuum, fuel quantity, bus volts and
  battery amps. LEAN: fuel flow, EGT and CHT columns, and lean assist
  (ASSIST): the peak EGT is marked once the EGT falls past it, with PEAK
  and ΔPEAK. SYSTEM: RPM, fuel flow, oil, fuel pressure and quantity,
  volts, battery and alternator amps, and the fuel calculations.
- Page groups MAP, WPT, AUX, FPL and NRST, chosen with the FMS knobs
  (PG 1.7): the navigation map, traffic map, airport, intersection, VOR
  and NDB information, system setup and status, the active flight plan,
  the stored flight plans.
- The seven NRST pages (PG 5.3, 5.4, 4.2), each beside a map:
  - Nearest Airports: the list, information, runways, frequencies and
    approaches boxes. APT, RNWY, FREQ and APR (or the MENU's Select ...
    Window) put the cursor in a box. ENT in the list moves to the next
    airport; ENT on a frequency loads it into the COM or NAV standby; LD
    APR, or ENT on an approach, opens the approach loading page with it
    chosen. A dashed white line on the map joins the aircraft to the
    selected airport.
  - Nearest Intersections and User Waypoints: the list, the position and
    the nearest VOR with the radial and distance.
  - Nearest NDB and VOR: the list, name, class (and the VOR's magnetic
    variation), position and frequency. On the VOR page, FREQ and ENT load
    the NAV standby.
  - Nearest Frequencies: ARTCC, FSS and weather (ATIS, AWOS, ASOS) from
    the nearest airports. ENT loads the COM standby.
  - Nearest Airspaces: the alerts (inside, ahead, near) with the time to
    entry, the class and agency, the vertical limits and the frequency.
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
| PFD top | -, INSET, -, PFD, OBS, CDI, ADF/DME, XPDR, IDENT, TMR/REF, NRST, ALERTS |
| SYN VIS | PATHWAY, SYN TERR, HRZN HDG, APTSIGNS, -, -, -, -, -, -, BACK, ALERTS |
| INSET | OFF, DCLTR, WX LGND, TRAFFIC, TOPO, TERRAIN, STRMSCP, NEXRAD, XM LTNG, METAR, BACK, ALERTS |
| PFD | SYN VIS, DFLTS, WIND, DME, BRG1, HSI FRMT, BRG2, -, ALT UNIT, STD BARO, BACK, ALERTS |
| WIND | -, -, OPTN 1, OPTN 2, OPTN 3, OFF, -, -, -, -, BACK, ALERTS |
| XPDR | -, -, STBY, ON, ALT, GND, VFR, CODE, IDENT, -, BACK, ALERTS |
| CODE | 0, 1, 2, 3, 4, 5, 6, 7, IDENT, BKSP, BACK, ALERTS |
| MFD map | ENGINE, -, MAP, -, -, -, -, DCLTR, SHW CHRT, -, -, CHKLIST |
| NRST airports | ENGINE, -, -, -, APT, RNWY, FREQ, APR, LD APR, -, -, CHKLIST |
| NRST VOR | ENGINE, -, -, -, VOR, FREQ, -, -, -, -, -, CHKLIST |
| NRST frequencies | ENGINE, -, -, -, ARTCC, FSS, WX, -, -, -, -, CHKLIST |
| NRST airspaces | ENGINE, -, -, -, ALERTS, FREQ, -, -, -, -, -, CHKLIST |
| MFD MAP | TRAFFIC, PROFILE, TOPO, TERRAIN, AIRWAYS, STRMSCP, NEXRAD, XM LTNG, METAR, LEGEND, BACK |

## What differs from the guide

- GND sends ON to the simulator and shows GND on the display: the bus has
  no ground state.
- No weather, NEXRAD, lightning, METARs, charts or checklists. Their
  softkeys are grey.
- The ADF is in the ADF/DME window, as on later G1000 software; this
  guide's G1000 has a separate ADF control head. The ADF is an aircraft
  system on the bus (`ADF_*` in `labels.SysNames`), mapped to the
  simulator by the gateway's aircraft profile (`panels/sim/aircraft`). It
  is not an avsys system: there is no primary, and each display writes
  the frequencies directly. The mode stays on the display and decides
  whether the bearing pointer shows. The MSFS and X-Plane bindings have
  not been tried in a simulator, and the demo aircraft has no ADF.
- The DME follows NAV 1 only: the bus has a DME distance from NAV 1's
  receiver alone. NAV2 and HOLD show their frequency, and a distance only
  while NAV 1 is on the same frequency.
- The LEAN page has one EGT and one CHT column: the bus carries one value
  of each, so CYL SLCT is grey.
- No engine hours: the bus has no tachometer or Hobbs time.
- The Nearest Frequencies page lists centre, FSS and weather frequencies
  from the airports that publish them; fshub has no separate ARTCC or FSS
  database.
- Pathways show the active leg only, at the selected altitude, or down
  the glidepath when it is lower. fshub's flight plans have no altitude
  for each leg.
- The CDI does not offer VOR2/LOC2: fshub has no second NAV receiver on
  the bus.
- No map pointer (the joystick only sets the range), no airways and no
  VNV direct-to.
- Stored flight plans keep their waypoints, not their procedures.
- The AFCS mode annunciation is in the second row of the top bar.
- BC and VNV need the GFC 600 panel; the simulator's own autopilot has no
  VNV through APC.
- No reversionary mode and no audio panel; use the GMA 340 (`gma340`).

## Tests

- `g1000_test.go`: the softkey levels, transponder code entry, Direct-To,
  the flight plan window, procedure loading at the fictional KXMP, MFD page
  selection, MENU, the Nearest Airports page and the PFD's NRST window,
  the ADF/DME window and the ADF bearing, the vertical deviation flags,
  the SYN VIS keys, lean assist, and drawing every page and window.
- `panels/all/g1000_test.go`: both displays on the in-process bus with the
  demo aircraft: crossfill, the squawk, COM tuning and the autopilot keys
  reaching the simulator, synthetic vision over a synthetic terrain
  tile, and the ALT knob with the GFC 600 holding an altitude.

Set `GTN_SCREENSHOTS` to a folder to save PNGs of each screen.
