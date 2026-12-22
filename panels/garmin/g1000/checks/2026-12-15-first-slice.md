# Check record: G1000 first slice (2026-12-15)

## Sources

- G1000 Pilot's Guide for Cessna Nav III, 190-00498-08 Rev. A:
  - section 1.6, softkeys;
  - section 1.7, page groups;
  - section 2, flight instruments, including Figure 2-21, CDI sources;
  - section 3, EIS;
  - section 4.2, COM;
  - section 4.3, NAV;
  - section 4.4, transponder, including Figure 4-30;
  - section 5.5, Direct-To;
  - section 5.6, flight plans;
  - section 5.8, procedures, including missed approach on guide page 246;
  - section 7.1, AFCS controls.
- No trainer was observed for this slice.

## Evidence

- `go test ./panels/garmin/g1000/` covers the softkey levels, XPDR code
  entry, Direct-To, the FPL window, PROC load and activate, MFD pages,
  MENU and drawing.
- `go test ./panels/all/ -run G1000` puts both displays on the in-process
  bus with the demo aircraft.
- The PNGs from `GTN_SCREENSHOTS` were looked at for both displays, on the
  bus and off it.

| Behaviour | Source | Test |
|---|---|---|
| PFD top-level softkeys and the INSET, PFD, WIND, HSI FRMT levels | PG 1.6 | TestPFDSoftkeyLevels |
| INSET shows the inset map, OFF removes it (until 2026-12-22 INSET only opened its level) | PG 1.6 | TestPFDSoftkeyLevels |
| BACK returns one level up | PG 1.6 | TestPFDSoftkeyLevels |
| XPDR softkeys STBY, ON, ALT, GND, VFR, CODE, IDENT | PG 4.4, Fig. 4-30 | TestTransponderCode |
| CODE softkeys 0-7, BKSP; the code is active 5 s after the 4th digit | PG 4.4 | TestTransponderCode |
| IDENT returns to the top-level softkeys | PG 4.4 | TestTransponderCode |
| The squawk reaches the simulator | PG 4.4 | TestG1000OnTheBus |
| Direct-To: spell, ENT, ACTIVATE?, ENT | PG 5.5 | TestDirectTo |
| Cancel Direct-To NAV in MENU | PG 5.5 | TestDirectTo |
| Direct-To defaults to the waypoint page shown | PG 5.5 | TestMFDPages |
| FPL: insert before the cursor; a new plan is active | PG 5.6 | TestFlightPlanWindow |
| FPL: CLR removes a waypoint after a confirmation | PG 5.6 | TestFlightPlanWindow |
| Delete Flight Plan with a confirmation | PG 5.6 | TestFlightPlanWindow |
| PROC: SELECT APPROACH, load; Activate Approach is the default once loaded | PG 5.8 | TestProcedureLoad |
| FMS knobs select the page group and page | PG 1.7 | TestMFDPages |
| FPL key opens the active flight plan and returns | PG 5.6 | TestMFDPages |
| CLR held returns to the navigation map | PG 1.7 | TestMFDPages |
| MENU shows NO OPTIONS when there are none | PG 1.7 | TestMenuNoOptions |
| Crossfill: a direct-to on the PFD is the MFD's too | PG 5.6 | TestG1000OnTheBus |
| COM knob and transfer key | PG 4.2 | TestG1000OnTheBus |
| AP and HDG keys | PG 7.1 | TestG1000OnTheBus |
| CDI steps GPS, VOR1/LOC1, GPS and moves the tuning box to NAV1 | PG 2, Fig. 2-21 | not tested (needs a NAV source on the bus) |

## What differs or is not done

- The softkey positions other than XPDR and CODE are read from figures
  and may be one position off. The README lists them.
- No VOR2/LOC2 source, no GND transponder state, and no synthetic vision,
  weather, charts or checklists.
- No map pointer, airways or VNV direct-to.
- Stored plans keep no procedures.
- No trainer has been checked yet.
