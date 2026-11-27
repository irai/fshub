# Check record: CDI course, not the heading bug (2026-11-25)

Applies to the shared coupler (`gns/link`), so to the GNS, the GTN models
and the gateway's sim panel coupler in the `fshub` app.

## Sources

- Report from a live MSFS flight to Canberra: after a GTN was given a
  destination, the autopilot heading bug followed the navigator and the
  pilot could not move it. The AP's NAV mode did not follow the navigator.
- Cause: AP COUPLING `Auto` tests the sim GPS at each flight start. For
  aircraft that run their own avionics (gns/checks/2026-11-22-sim-output.md:
  the PA28-236 Dakota fails the test), it fell back to `GPSS`, which wrote
  the heading bug every 250 ms and wrote nothing to the sim GPS. So the
  heading bug was taken away from the pilot, and the NAV mode got nothing.
- Pilot's guides (GTN 625 PG and 530W PG, autopilot and CDI sections): the
  GPS couples to the autopilot through the CDI and the autopilot's NAV/GPS
  mode, and it can set the selected course on an HSI. It does not turn the
  heading bug.

## Evidence

- `go test ./gns/link`:
  - `TestNeverWritesHeadingBug`: in every mode (Off, Auto, Course only,
    GPS override) the heading bug is never written and the CDI course
    (NAV1 OBS) is the DTK.
  - `TestCourseThrottleAndDeadband`: course writes are throttled, have a 1°
    deadband, and stop with no leg, no fix or on VLOC.
  - `TestGPSOverrideAndRelease`: the CDI course is also set in override.
  - `TestAutoChoosesPerFlight`: an aircraft that ignores the sim GPS gets
    `Course only` and no heading bug.
- `go test ./panels/all -run TestRemoteGTNFliesTheSim`: a GTN on another
  instance makes the gateway set `NAV_OBS 1`, and never `HEADING_BUG`.
- `go test ./...` passes.
- Not yet flown live with this build.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| The coupler never writes the heading bug | PG; live report | TestNeverWritesHeadingBug, TestRemoteGTNFliesTheSim |
| The CDI course follows the DTK in every mode | PG (GPS sets the selected course) | TestNeverWritesHeadingBug |
| No course write in OBS mode or on VLOC | PG OBS mode, CDI key | TestHSICourseNotInOBS, TestCourseThrottleAndDeadband |
| Auto falls back to course only, not the heading bug | fshub design | TestAutoChoosesPerFlight |
| GNS defaults: AP COUPLING Auto, HSI COURSE On (as the GTN) | fshub design | (default settings) |

## What differs or is not done

- Mode value 2 on GPS_STEERING was `GPSS`. It is now `Course only`; a panel
  that still sends 2 gets the course and no heading bug. The value is not
  reused for anything else.
- **AP NAV mode in the Dakota: not possible over SimConnect.** See the live
  tests below. This change does not make NAV work in that aircraft; the
  EFB bridge does (live test of 2026-11-28 below).
- On an aircraft that takes the sim GPS (`Sim GPS accepted`), override plus
  the AP's NAV mode was not flown live.

## Live tests, MSFS 2024, PA28-236 Dakota (same day)

Throwaway SimConnect programs, a second client beside fshub. The autopilot
was in HDG mode at about 3,000 to 5,800 ft, CDI on GPS (`GPS DRIVES NAV1` 1).

GPS override, 150 s, rewritten at 4 Hz: active waypoint, course 331°
(heading + 40), 20 NM, cross-track 0 for 75 s, then 1 NM.

| Variable written | Read back |
|---|---|
| GPS IS ACTIVE WAY POINT 1 | 1 while written, 0 after release |
| GPS COURSE TO STEER 331° | 331 |
| GPS WP CROSS TRK 1 NM | 1.0; HSI CDI NEEDLE 63.5 (full scale) |
| GPS WP DESIRED TRACK 331° | never; always the ground track (293°) |
| AUTOPILOT NAV1 LOCK | 0 the whole time; the pilot pressed NAV and the AP stayed in HDG |

The pilot reported that the Dakota's autopilot takes NAV only when its own
GNS has a flight plan. Writing the GPS variables does not create one.

`SimConnect_FlightPlanLoad` (packet 0x3F, added to `simconnect`) with a
two-point `.PLN`, present position to YSCB:

| Read back | Value |
|---|---|
| GPS IS ACTIVE FLIGHT PLAN, WP COUNT, WP INDEX | 1, 2, 1, within one second |
| GPS WP NEXT ID, LAT, LON | YSCB, -35.3069, 149.1950 |
| GPS WP BEARING, DISTANCE, CROSS TRK, HSI CDI NEEDLE | 0 for 90 s |
| The Dakota's GNS 530 (pilot) | no flight plan shown |
| AUTOPILOT NAV1 LOCK | 0 |

So the plan reaches the sim's own flight plan, but not the aircraft's GNS,
which is what the autopilot follows. `GPS OVERRIDDEN` read 1 throughout and
does not clear in MSFS 2024 (as on 2026-11-22).

Conclusion: in the Dakota, SimConnect alone cannot give the autopilot a NAV
source from fshub. What is left:

- the EFB bridge: fshub's plan goes to the EFB, and the EFB's "Send Route To
  Avionics" loads it into the GNS (needs the bridge built and installed);
- calculator code through the bridge (H-events on the sim GNS, for example
  a Direct-To), also needing the bridge;
- flying the sim GNS's own plan, which fshub already mirrors ("Simulator GPS
  leg" in gns/README.md).

## Live test of the EFB bridge, MSFS 2024, PA28-236 Dakota (2026-11-28)

The fshub-bridge WASM module built with SDK 1.8.2
(msfs/bridge/wasm/README.md) and installed in the Community folder. fshub
(`-l info`) logged `msfs: fshub bridge connected` with the capabilities
route.efb.get, route.efb.broadcast, route.efb.request, calc.exec and
calc.watch.

| Step (pilot) | Result |
|---|---|
| Flight plan built on fshub's GNS 530 | active plan on our GNS |
| EFB: "Sync Route From Avionics" | our GNS showed EFB REQUEST; ENT sent the plan |
| EFB route page | showed our plan |
| EFB: "Send Route To Avionics" | the Dakota's own GNS loaded the plan |
| Autopilot NAV pressed | NAV engaged and flew the plan |

So with the bridge, the autopilot's NAV mode flies a plan made on an fshub
navigator. The pilot presses the two EFB buttons; the Planned Route API has
no push to the avionics without them. A later change on our panel (a new
Direct-To, for example) reaches the aircraft only after the two buttons are
pressed again.
