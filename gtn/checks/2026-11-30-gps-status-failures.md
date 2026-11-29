# Check record: GPS Status and SBAS pages show the GPS failures (2026-11-30)

Applies to the GTN 625 and 635 (System - GPS Status, SBAS Providers) and
the GNC 355 (GPS Status, SBAS Providers). The GNS 530's Satellite Status
page is in `gns/checks/2026-11-30-satellite-status.md`.

## Sources

- GTN pilot's guide, section 15.2 (GPS Status: GPS Solution, Position,
  EPU, HDOP, HFOM, VFOM, the sky view and the signal graph) and 15.2.2
  (SBAS providers can be turned off; without SBAS the unit has no LPV).
- GNC 355 pilot's guide, pages 2-66 to 2-69 (GPS Status).
- Trainer: not run for this change. The trainer cannot fail SBAS, as far
  as I know.

## What was missing

The pages showed "3D Nav" and dashed accuracy fields whatever the
receiver's state. The instructor's GPS failures downgraded an approach
(`gns/checks/2026-11-29-integrity.md`) but could not be seen on these
pages. The SBAS Providers settings changed nothing.

## What changed

- **GPS Solution** is "3D Diff Nav" with SBAS in use and "3D Nav" without.
- **EPU, HFOM and VFOM** are filled from the receiver's protection levels:
  a third of the level. With SBAS lost VFOM is dashed (no vertical bound);
  with integrity lost all three are dashed.
- **A yellow line in the signal graph** says what is wrong: "SBAS not
  available", "SBAS off: all providers disabled" or "GPS integrity lost".
- **SBAS Providers** has a line under the keys: "SBAS in use" in green, or
  why not in yellow. The keys are a little shorter to make room.
- **The GNC 355 has an SBAS key** on GPS Status, opening its own SBAS
  Providers page: the four providers and the same line. The key is as I
  recall the GNC guide; it was not checked against the guide or trainer.
- **Every SBAS provider off** takes SBAS away from the unit's own
  navigation: no differential solution and no vertical bound, so an LPV
  downgrades at the check before the FAF.

## Evidence

- `go test ./gtn/unit -run "GPSStatus|SBASProviders"`.
- Looked at the rendered pages (`GTN_SCREENSHOTS`) for the four receiver
  states on the GTN 635 and the GNC 355: healthy, not reported, SBAS lost,
  integrity lost; and the SBAS Providers pages of the GTN 625 and the GNC.
- Not run with the instructor station on a live bus, and not in a
  simulator. `TestGPSIntegrityOnTheBus` covers the failure reaching the
  navigator's state.

| Behaviour | Source | Test |
|---|---|---|
| Healthy: 3D Diff Nav, accuracy filled, "SBAS in use" | PG 15.2; figures fshub's own | `TestGPSStatusShowsFailures` |
| SBAS lost: 3D Nav, VFOM dashed, "SBAS not available" | fshub | `TestGPSStatusShowsFailures` |
| Integrity lost: accuracy dashed, "GPS integrity lost" | fshub | `TestGPSStatusShowsFailures` |
| No report from the receiver: as before, "No SBAS data" | compatibility | `TestGPSStatusShowsFailures` |
| The GTN 625 has the same pages and figures as the 635 | shared code | `TestGPSStatusShowsFailures` |
| GNC: SBAS key on GPS Status opens SBAS Providers; its keys turn providers off | GNC guide, from memory | `TestGPSStatusShowsFailures`, `TestSBASProvidersOff` |
| All providers off: no SBAS, no vertical bound | PG 15.2.2 | `TestSBASProvidersOff` |
| One provider still on, or no report: nothing changes | fshub | `TestSBASProvidersOff` |

## Differs or not done

- The accuracy figures are not a receiver's: they are a third of fixed
  protection levels. HDOP stays dashed.
- "3D Diff Nav" is the wording as I recall it from the guide; it was not
  checked against the guide or the trainer.
- The yellow line in the signal graph and the line on the SBAS Providers
  page are fshub's own. The real unit shows this through its satellites
  and signal bars, which fshub does not have.
- fshub does not know which SBAS provider covers the aircraft, so SBAS is
  lost only when all four are off. On the real unit turning off the one
  in view is enough.
- RAIM Prediction is not a prediction for the waypoint and time: fshub has
  no satellite almanac. See below.

## RAIM Prediction (added the same day)

Applies to the GTN 625, GTN 635 and GNC 355.

- **Compute RAIM takes the receiver's state then.** "RAIM Available"
  unless the receiver has no horizontal bound within 0.3 NM, which is the
  instructor's "GPS: integrity lost" failure: then "RAIM Not Available" in
  yellow.
- **SBAS lost still predicts RAIM available.** RAIM is the receiver's own
  check and does not need SBAS.
- **The result is the one computed.** A failure set afterwards needs a new
  Compute RAIM.
- The waypoint, date and time are entered as before but do not change the
  result. "RAIM Not Available" is the wording as I recall it from the
  guide; the yellow is fshub's own.
- Evidence: `go test ./gtn/unit -run RAIM`; looked at the rendered pages
  of the GTN 635 and the GNC with integrity lost.

| Behaviour | Source | Test |
|---|---|---|
| Computing, then the result | PG 4-13 (GNC), PG 14 (GTN) | `TestGNCRAIM`, `TestRAIMPredictionFollowsReceiver` |
| Healthy, SBAS lost, or no report: RAIM Available | fshub | `TestRAIMPredictionFollowsReceiver` |
| Integrity lost: RAIM Not Available | fshub | `TestRAIMPredictionFollowsReceiver` |
| A later failure does not change a computed result | fshub | `TestRAIMPredictionFollowsReceiver` |
- The stand-alone `cmd/gtn` has no integrity report, so its pages show
  "3D Nav", dashes and "No SBAS data".
