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

## DTK offset investigation (same day)

Raw SimConnect probe, navigator stopped so nothing else wrote the GPS vars:

| Test | GPS WP DESIRED TRACK read back |
|------|--------------------------------|
| Override on, DTK written 0 / 45 / 90 / 180 / 270° (radians) | 112.632 every time: DTK is not writable, it stays frozen |
| Override on, DTK left out, PREV/NEXT positions written | still 112.632 |
| Override off, NEXT = YSCN, PREV moved north / east / onto a 264° course | 233.58 = direct bearing aircraft→YSCN; PREV ignored |
| Override off, NEXT due south of the aircraft | 167.2 = direct bearing (180 T − 12.7 var) |
| GPS_OBS_ON + GPS_OBS_SET 264 / 054 / 234 | OBS value stored; DTK, XTK, HSI needle, TO/FROM unchanged |

Also: `GPS WP CROSS TRK` and `HSI CDI NEEDLE` stayed 0 and `HSI TF FLAGS` TO in
every case, and `GPS OVERRIDDEN` usually reads back 1 after 0 is written.

Conclusion: in MSFS 2024 (this aircraft) the legacy GPS variables cannot carry
an arbitrary course. DTK is the direct bearing from wherever the aircraft was
when NEXT changed, so the "8° offset" was the sim's own stale value. Writing
NEXT/PREV gives the right DTK only for a Direct-To from present position, so
that approach was dropped. The cockpit HSI was not observed; whether it reads
these variables at all depends on the aircraft's avionics.

## Auto: decide per flight

Because the result depends on the aircraft (and the aircraft changes often),
AP COUPLING `Auto` tests the sim GPS at each flight start (SimStart) and on
aircraft change, then picks GPS override or GPSS (gns/link `auto`).

Live, PA28-236 Dakota, Direct-To YSCN:

| Read back after the 2 s test | Value |
|------------------------------|-------|
| GPS WP DESIRED TRACK (test course 021°) | 112.632: course not taken |
| HSI CDI NEEDLE (1 NM test cross-track) | 63.5: needle does follow XTK |
| Verdict shown on Setup 2 | GPSS: SIM GPS IGNORED |
| Heading bug afterwards | 234 = course to YSCN (GPSS flying) |
| After release: active waypoint / needle | 0 / 0 |

The first run left the needle at 63.5 because clearing GPS OVERRIDDEN does
not stick in MSFS 2024; release now zeroes the GPS values before clearing.
Not yet seen live: a re-test on a new flight or aircraft (covered by
TestAutoChoosesPerFlight), and an aircraft that passes.
