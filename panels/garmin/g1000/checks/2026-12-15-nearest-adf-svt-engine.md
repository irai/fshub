# Check record: G1000 nearest pages, ADF/DME, glidepath, synthetic vision and engine pages (2026-12-15)

## Sources

- G1000 Pilot's Guide for Cessna Nav III, 190-00498-08 Rev. A:
  - section 2.1, vertical deviation, glideslope and glidepath (guide page 56),
    the bearing pointers and the DME information window;
  - section 3, EIS: ENGINE, LEAN (lean assist) and SYSTEM;
  - section 4.2, COM auto-tuning from the NRST pages and the Nearest
    Frequencies page;
  - section 4.5, DME tuning (guide page 122);
  - section 5.3, the Nearest Airports, Intersections, NDB, VOR and User
    Waypoint pages and the PFD's NRST window (guide pages 171 to 188);
  - section 5.4, Nearest Airspaces;
  - section 8, Synthetic Vision Technology (guide pages 489 to 497).
- The ADF in the ADF/DME window follows later G1000 software, which this
  guide does not cover; the controls are the guide's DME window with the
  ADF frequencies added.
- No trainer was observed.

## Evidence

- `go test ./panels/garmin/g1000/`: TestNearestAirportsPage,
  TestPFDNearestWindow, TestADFDMEWindow, TestADFBearing,
  TestVerticalFlags, TestSynVisKeys, TestLeanAssist, and TestDraw for every
  NRST page, the ADF/DME window, the Airport Information window and the
  three engine pages.
- `go test ./panels/all/ -run G1000`: both displays on the in-process bus
  with the demo aircraft, SYN TERR, PATHWAY, HRZN HDG and APTSIGNS on, over
  a synthetic terrain tile.
- The PNGs from `GTN_SCREENSHOTS` were looked at: the PFD with synthetic
  vision on the bus, every NRST page, the NRST and ADF/DME windows, and
  the engine pages with demo data.

| Behaviour | Source | Test |
|---|---|---|
| NRST group order: Airports, Intersections, NDB, VOR, User, Frequencies, Airspaces | PG 5.3, 5.4, 4.2 | TestNearestAirportsPage |
| Nearest Airports boxes: 5 airports, information, 1 runway, 3 frequencies, 3 approaches | PG 5.3, Figure 5-37 | TestDraw (screenshot) |
| APT, RNWY, FREQ, APR softkeys put the cursor in their box; LD APR with an approach highlighted | PG 5.3 | TestNearestAirportsPage |
| ENT in the airport list moves to the next airport | PG 5.3 | TestNearestAirportsPage |
| ENT on a frequency loads the COM standby | PG 4.2 | TestNearestAirportsPage |
| MENU: Select Airport/Runway/Frequency/Approach Window | PG 5.3 | TestNearestAirportsPage (draws the menu) |
| Dashed white line from the aircraft to the selected airport | PG 5.3 | TestDraw (screenshot) |
| "NONE WITHIN 200NM" with nothing near | PG 5.3 | TestDraw |
| Nearest VOR: class, magnetic variation, frequency; FREQ, ENT loads NAV standby | PG 5.3 | TestDraw |
| Intersections and User: the reference VOR with radial and distance | PG 5.3 | TestDraw |
| Nearest Frequencies: ARTCC, FSS, WX boxes and softkeys | PG 4.2 | TestDraw |
| Nearest Airspaces: alerts, airspace and agency, vertical limits, frequencies; ALERTS, FREQ | PG 5.4 | TestDraw |
| PFD NRST window: ENT on a frequency tunes it; ENT on an identifier shows Airport Information; ENT returns on the next airport; CLR closes | PG 5.3, 4.2 | TestPFDNearestWindow |
| DME modes NAV1, NAV2, HOLD with the small FMS knob; HOLD keeps the frequency | PG 4.5 | TestADFDMEWindow |
| ADF bearing pointer from the relative bearing and heading; absent in ANT mode or without a station | PG 2.1 | TestADFBearing |
| Glideslope green diamond; GPS glidepath magenta diamond; VNAV magenta chevron | PG 2.1 | TestVerticalFlags, screenshot |
| "NO GS" on a localizer without a glideslope; "NO GP" when the approach is downgraded | PG 2.1 | TestVerticalFlags |
| PATHWAY, HRZN HDG, APTSIGNS work only with SYN TERR on | PG 8 | TestSynVisKeys |
| Pitch scale cut to 10° up and 7.5° down with synthetic vision | PG 8 | bus screenshot |
| Horizon headings every 30°; airport signs from 15 NM, identifier inside 8 NM, gone at 4.5 NM | PG 8 | bus screenshot |
| Runways within 45° of the heading white, others grey; the approach runway outlined | PG 8 | efis SVT code, shared with the TXi |
| Pathway boxes 700 ft by 200 ft, magenta on GPS, green on a localizer | PG 8 | code review; boxes were off screen in the bus run |
| Flight path marker | PG 8 | bus screenshot |
| ENGINE: VAC and the electrical readouts | PG 3.1 | bus screenshot |
| LEAN: EGT and CHT columns, lean assist with the peak and ΔPEAK | PG 3.2 | TestLeanAssist |
| SYSTEM: engine readouts, fuel, electrical, fuel calculations | PG 3.3 | TestDraw |

## What differs or is not done

- The ADF is an aircraft system (`ADF_*` in `labels.SysNames`); its MSFS
  calculator code and X-Plane datarefs in `panels/sim/aircraft` have not
  been tried in a simulator. The demo aircraft has no ADF.
- The DME distance comes from NAV 1's receiver only. NAV2 and HOLD show a
  distance only while NAV 1 is on the same frequency.
- One EGT and one CHT column on LEAN; CYL SLCT is grey. No engine hours.
- Pathways cover the active leg only, at the selected altitude or down
  the glidepath; there are no programmed altitudes for each leg.
- ARTCC and FSS frequencies come from the airports that publish them.
- The PFD's Airport Information window shows identifier, name, city,
  position and elevation; the guide's window also has runway details.
