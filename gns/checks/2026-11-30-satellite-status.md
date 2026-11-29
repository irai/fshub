# Check record: Satellite Status page and SBAS Selection (2026-11-30)

Applies to the GNS 530. The GTN and GNC pages are in
`gtn/checks/2026-11-30-gps-status-failures.md`.

## Sources

- 500W series pilot's guide 190-00357-00, section 3 (NAV pages, Satellite
  Status Page: sky view, signal strength bars, receiver status, position,
  time, altitude, EPU, DOP, HFOM, VFOM) and section 9 (AUX, Setup 2, SBAS
  Selection). Written from memory of the guide; the section was not
  re-read for this change.
- Trainer: not run.

## What was missing

The GNS had no Satellite Status page and no SBAS Selection. The
instructor's GPS failures downgraded an approach and raised INTEG
(`2026-11-29-integrity.md`), but nothing on the unit said why.

## What changed

- **Satellite Status** is a new NAV page, after TERRAIN. It shows the
  receiver status ("ACQUIRING", "3D NAV", or "3D DIFF NAV" with SBAS in
  use), EPU, HFOM and VFOM from the receiver's protection levels (a third
  of the level), the position, time and altitude.
- **A yellow line in the signal graph** says what is wrong: "SBAS NOT
  AVAILABLE", "SBAS OFF (SETUP 2)" or "GPS INTEGRITY LOST".
- **SBAS Selection** is on AUX Setup 2: WAAS, EGNOS, MSAS and GAGAN, On or
  Off. With every provider off the unit navigates without SBAS: no
  differential solution and no vertical bound, so an LPV downgrades at the
  check before the FAF.

## Evidence

- `go test ./gns/unit -run "SatelliteStatus|SBASSelection"`.
- Looked at the rendered pages (`GNS_SCREENSHOTS`): Satellite Status with
  SBAS lost, and Setup 2 with the providers off.
- Not run with the instructor station on a live bus, and not in a
  simulator.

| Behaviour | Source | Test |
|---|---|---|
| Healthy: 3D DIFF NAV, accuracy filled | PG section 3; figures fshub's own | `TestSatelliteStatusShowsFailures` |
| SBAS lost: 3D NAV, VFOM dashed, "SBAS NOT AVAILABLE" | fshub | `TestSatelliteStatusShowsFailures` |
| Integrity lost: accuracy dashed, "GPS INTEGRITY LOST" | fshub | `TestSatelliteStatusShowsFailures` |
| No report from the receiver: 3D NAV, dashes | compatibility | `TestSatelliteStatusShowsFailures` |
| Providers set with the cursor and small knob on Setup 2 | PG section 9 | `TestSBASSelection` |
| All providers off: no SBAS, no vertical bound; one on: no change | fshub | `TestSBASSelection` |
| Satellite Status is the last NAV page | fshub's order | `TestTerrainNotAvailable` |

## Differs or not done

- No satellites: the sky view and the signal graph are empty, and DOP is
  dashed. The accuracy figures are a third of fixed protection levels.
- The page's layout is fshub's own, not compared with the guide's figure
  or the trainer. The real unit has no yellow line in the graph.
- The real NAV group has Position and Vertical Navigation pages around
  Satellite Status; here it follows TERRAIN.
- The guide's SBAS Selection is a page of its own reached from Setup 2;
  here the providers are fields on Setup 2. GAGAN may not be on the 500W
  list.
- fshub does not know which provider covers the aircraft, so SBAS is lost
  only when all four are off.
- The stand-alone `cmd/gns` has no integrity report: the page shows
  "3D NAV" and dashes.

## RAIM Prediction (added the same day)

- 500W PG section 9 (Utility, RAIM Prediction: waypoint, arrival date and
  time, "Compute RAIM?", then "RAIM Available" or "RAIM Not Available"),
  from memory of the guide.
- **AUX Utility ends with RAIM Prediction**: the destination (the plan's
  last waypoint or the Direct-To waypoint), the time of arrival there, and
  "Compute RAIM?" under the cursor. ENT computes.
- **The result is the receiver's state then**: "RAIM AVAILABLE" unless the
  receiver has no horizontal bound within 0.3 NM (the instructor's "GPS:
  integrity lost"), then "RAIM NOT AVAILABLE" on yellow. SBAS lost still
  predicts RAIM available: RAIM does not need SBAS.
- Evidence: `go test ./gns/unit -run RAIMPrediction`; looked at the
  rendered page with integrity lost.

| Behaviour | Source | Test |
|---|---|---|
| No destination: nothing to compute | fshub | `TestRAIMPrediction` |
| ENT: COMPUTING, then the result | PG section 9 | `TestRAIMPrediction` |
| Healthy, SBAS lost, or no report: available; integrity lost: not | fshub | `TestRAIMPrediction` |
| A later failure does not change a computed result | fshub | `TestRAIMPrediction` |

Differs: it is not a prediction for the place and time (no satellite
almanac). The waypoint and arrival time cannot be edited: they are the
destination and its ETA. On the real unit RAIM Prediction is a page of its
own reached from Utility.
