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
- **AP NAV mode in aircraft with their own avionics.** In MSFS 2024 an
  aircraft such as the Dakota with the sim's GNS keeps writing the legacy GPS
  variables itself. The desired track fshub writes does not stick
  (gns/checks/2026-11-22-sim-output.md), so the autopilot's NAV/GPS mode
  follows the sim's own GPS, not fshub's. This change does not fix that.
  Options still open: load fshub's plan into the sim GPS through the EFB
  bridge, or test whether powering off the sim's own GPS lets the override
  stick. Both need a live check.
- On an aircraft that takes the sim GPS (`Sim GPS accepted`), override plus
  the AP's NAV mode was not flown live.
