# Simulator output — live check in MSFS 2024 (2026-11-22)

Setup: `go run ./cmd/gns -sim msfs` with the Australian data, aircraft parked
at YSBK heading 291° magnetic. Direct-To YSCN (Camden), DTK/BRG 234°M, 16.8 NM.
Simulator state was read back through fshub with a throwaway SimConnect probe
(heading bug, `fs.Navigation`).

| Mode | Written | Read back from the sim | Result |
|------|---------|------------------------|--------|
| Baseline | — | bug 0, GPS drives NAV1, DTK 360, TO/FROM OFF | |
| GPSS (HDG bug) | heading bug | bug **234** | OK: steering heading (no drift correction below 30 kt GS) |
| HSI COURSE on (GPS source) | NAV1 OBS | GPS-driven HSI shows the GPS course, not NAV1 OBS | NAV1 OBS only matters with VLOC/NAV1 on the HSI |
| GPS override, units "degrees"/"nautical miles" | GPS WP vars | BRG read as ~13400°, DTK 147 | **Wrong**: MSFS stored the numbers in native units |
| GPS override, radians/metres | GPS WP vars | BRG **234**, DIS **16.8**, XTK 0, DTK **226** | BRG/DIS/XTK OK; DTK 8° off; TO/FROM shows FROM |
| AP COUPLING Off | GPS OVERRIDDEN = 0 | sim GPS values return (its own, no plan) | Release OK |

Findings

1. Writes to the GPS WP variables ignore the data definition's unit and take
   the value in the variable's native unit (radians, metres). fshub
   `msfs/gpsout.go` now sends radians and metres.
2. With the override on, `GPS WP DESIRED TRACK` reads 226° for 234° written,
   and the HSI TO/FROM flag reads FROM. Something in the sim still adjusts
   these (true/magnetic handling or its own GPS logic). Not resolved.
3. Not checked (no view of the cockpit from this session): what the panel HSI
   needle and the autopilot NAV/GPS mode do while overridden, and GPSS in
   flight with the autopilot engaged in HDG mode.

Next: fly a leg with AP in HDG (GPSS) and in NAV (override) and watch the HSI;
compare DTK read-back with `GPS MAGVAR` to explain the 8° offset.
