# Check record: GDU 1210 alerts, AOA, VNAV and more pages (2026-11-26)

## Sources

- G500/G600 TXi Pilot's Guide, 190-01717-10 Rev. T:
  - 2-47: aural alerts;
  - 3-24: VNAV indications in magenta (target altitude field, required
    vertical speed, VDI);
  - 3-27 to 3-31: low-speed awareness band with angle of attack,
    approach speed cue, underspeed colours;
  - 3-34: the Fast/Slow indicator is PC-12 only;
  - 3-40: selected altitude alert tone;
  - 3-44: "Minimums, minimums";
  - 3-49: required vertical speed chevron;
  - 4-13: SVT;
  - section 7: traffic, "TRAFFIC";
  - 8-22: Terrain-FLTA alerts and messages;
  - section 9: lean assist and exceedances.
- Live MSFS 2024 runs (PA28-236 Dakota) through a probe of simulation
  variables and SimConnect exceptions named by packet.

## Evidence

- `go test ./panels/garmin/gdu1210/`:
  - TestClassifyTraffic, TestTerrainAlert, TestAuralSequence;
  - TestStallSpeed, TestFPM, TestLeanAssist, TestNewPages;
  - the screenshots in TestPhase5Screens (annunciations, low-speed
    band, VNAV).
- `go test ./gtn/unit/ -run TestVertSolution`, `go test ./panels/all/ -run
  TestPlanViewAtStartup`, `go test ./msfs/ -run TestModularElectrics`.
- MSFS 2024, Dakota in flight. The GDU on a second instance shows the
  YSBK plan from start-up, SVT terrain, bus volts and battery amps from
  the fallback, and no SimConnect exceptions.

| Behaviour | Source | Test |
|---|---|---|
| Selected altitude alert tone | PG 3-40 | TestAuralSequence |
| "Minimums, minimums" on reaching minimums | PG 3-44 | TestAuralSequence |
| TRAFFIC annunciation and "Traffic" | PG section 7 | TestClassifyTraffic, TestAuralSequence |
| TERRAIN caution and warning, "Caution/Warning, Terrain, Terrain" | PG 8-22 | TestTerrainAlert, TestAuralSequence |
| Low-speed band from AOA, red readout, approach speed cue | PG 3-27 to 3-31 | TestStallSpeed, TestPhase5Screens |
| VNAV VDI, required VS chevron, target altitude in magenta | PG 3-24, 3-49 | TestVertSolution, TestPhase5Screens |
| SVT flight path marker | PG 4-13 | TestFPM |
| Lean assist: peak and difference | PG section 9 | TestLeanAssist, TestNewPages |
| Exceedance shown white on red, flashing | PG section 9 | TestNewPages |

## Differs or not done yet

The README's "What differs from the real unit" covers these in full:

- traffic advisories and terrain alerts are worked out by the display;
- no TCAS II RAs and no TAWS-B modes;
- runways are drawn from runway names, not runway ends;
- CHRT is an airport page, not charts;
- SXM has no receiver;
- AOA in X-Plane has not been checked;
- there is no Fast/Slow indicator.

## Home page and layouts (trainer)

Observed on the TXi trainer: the MFD opens on a Home page of keys (Map,
Traffic, Terrain; Charts, Flight Plan, Weather; Waypoint Info, Music,
System; Engine alone in the middle of the last row). A page has Back and
Home keys at its foot, the map also a Menu key, and a title box at the top
right. The map menu has Map View, Map Detail and Map Setup on the left and
overlay keys with a green bar when on (TOPO, Terrain, Airways, Airspaces,
Charts, Traffic, Radar, NEXRAD). The PFD's Full key spreads the PFD over
the MFD; there its place is taken by an MFD key at the right, which brings
back the split layout, and the bar lists the PFD knob functions under both
knobs.

| Behaviour | Source | Test |
|---|---|---|
| MFD opens on Home; its keys open the pages | trainer | TestHomePage |
| Back and Home keys; map Menu with overlays | trainer | TestHomePage |
| Full layout: MFD key back to split; both knobs work the PFD | trainer | TestMenu, TestHomePage |
