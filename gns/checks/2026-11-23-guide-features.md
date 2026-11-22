# Check record — navigation, flight plan and airspace features from the guide (2026-11-23)

**Source.** 500W pilot guide 190-00357-00 Rev B only (page numbers are PDF
pages): flight mode annunciations (p. 93), ILS approach (pp. 114–119),
Points to Remember (p. 123), Active Flight Plan options (pp. 81–87), Direct-To
options (p. 73), Airspace Information on the Map (pp. 46–47), AUX Setup 1
CDI / Alarms (pp. 185–189), message list (pp. 201–207). **No side-by-side run
against the trainer yet**; window layouts are ours.

| Guide | Ours | Test |
|---|---|---|
| L/VNAV annunciation (LNAV/VNAV minima) | L/VNAV when the data has LNAV/VNAV minima (simulator HAS_LNAVVNAV); LP likewise; order LPV, L/VNAV, LP, LNAV+V, LNAV | `TestDPRTAndLVNAV` |
| DPRT: departure, HAL 0.3, FSD 0.3 NM | DPRT on a departure procedure leg within 30 NM of the departure airport (the guide gives no distance; we use the terminal 30 NM), TERM beyond | `TestDPRTAndLVNAV`, `TestDepartureAndArrival` |
| Cancel Direct-To: "resumes navigating the flight plan along the closest leg" | Leg nearest the aircraft (distance to the leg segment) | `TestCancelDirectClosestLeg` |
| ILS CDI auto-switch: approach activated, ILS frequency active, within 1.2 NM of the final course, 2.0–15.0 NM from the FAF; not inside 2 NM; once per activation/selection; ILS, LOC, SDF, LDA only | Same; switch is immediate (guide: gradual); localizer identified by frequency (simulator data) or by the sim receiver's ident (CIFP) | `TestILSCDICapture`, `TestILSCDICaptureNeedsFrequencyAndAuto` |
| AUX Setup 1 "ILS CDI Capture" Auto/Manual (default Auto) | Field under SYSTEM CDI | `TestILSCDICaptureNeedsFrequencyAndAuto` |
| "Select VLOC on CDI for approach": inbound within 3 NM of the FAF, approach not GPS-approved | Same, once per activation | `TestILSCDICapture` |
| "Select appropriate frequency for approach": inbound within 3 NM of the FAF, VLOC frequency mismatch | Same, when the approach frequency is known | `TestILSCDICaptureNeedsFrequencyAndAuto` |
| Missed approach: pilot presses CDI to go back to GPS | No automatic switch back | — |
| Closest Point of FPL: reference waypoint, BRG and DIST to the closest point, Load? creates a user waypoint named from the reference and adds it to the plan; "Invalid closest pt of FPL" beyond the limits of all legs, too far, or no unique name | Same; name = reference ident (first 5 characters) + number, e.g. "REFX1"; too far = 500 NM | `TestClosestPoint`, `TestClosestPointWindow` |
| Parallel Track: 1–99 NM left/right; TF/DF active leg, not on the approach; magenta offset line, original white; "-P" on each leg; GPS-PTK; "PTK end in xx sec" / "Parallel offset terminating"; Cancel? | Same; ends where the offset distance remains to the last leg it can be flown on (TF/DF outside the approach) | `TestParallelTrack`, `TestParallelTrackNotOnApproach`, `TestParallelTrackWindow` |
| Airspace messages "automatically disabled within 30 nautical miles of an arrival airport, when an approach is loaded" | Same (all airspace alert messages); the NRST AIRSPACE list still fills | `TestAirspaceMessagesQuietNearApproachAirport` |
| Map pointer on an open area within an airspace, ENT, "Review Airspace?", ENT for information, frequencies to COM standby | Same (smallest airspace under the pointer; OpenAir gives one frequency) | `TestReviewAirspaceFromMapPointer` |
| (not in the guide) AGL limits | AGL / surface limits above the SRTM terrain under the aircraft when tiles cover it | `TestAGLOverGround` |

## Not settled / not verified

- Live MSFS check of the new facility fields (HAS_LNAVVNAV, HAS_LP,
  ORIGIN_REGION) and the VOR/localizer frequency request: MSFS was closed
  when this was finished. If the simulator rejects a field, the log names it
  ("facility definition rejected") and airport requests fail.
- CD/FD/VD legs from the simulator: none seen yet in live data; mapped like
  the CIFP (distance = DME distance from the recommended navaid).
- Which leg becomes active after a plan edit in flight: the guide only says
  Activate Leg picks a leg "even if it isn't the closest"; ours keeps the
  active leg index (gns/checks/2026-11-22-fpl-fidelity.md).
- Parallel track "Bad geometry" beyond the active leg (e.g. very sharp turns
  later in the plan) is not checked; the offset simply ends before a leg
  that cannot be flown offset.
- Turn anticipation 0.35 NM later than the trainer at 317 kt
  (gns/checks/2026-11-22-sequencing.md) — needs a second trainer run.
