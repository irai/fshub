# Check record — PROC: approaches, departures, arrivals (2026-11-22)

**Method.** Built from the 500W pilot guide (190-00357-00 Rev B) only:
takeoff tour "IFR Procedures" (p. 17), section 4 FPL options (pp. 73–75),
section 5 Procedures (pp. 81–104) and the turn advisory/annunciation list
(PDF page 207); page numbers are the printed ones unless stated. **No
side-by-side run against the trainer has been done for procedures yet** — the
trainer column below is what still needs observing. Procedure data comes from
the FAA CIFP (public domain, ARINC 424); field positions were confirmed
against a third-party open-source ARINC 424 reader's column table, not the
trainer. Tests fly a hand-written CIFP excerpt for a fictional airport, KXMP
(`gns/navdb/testdata/kxmp.cifp`).

## Guide behaviour → ours

| Guide | Ours | Test |
|---|---|---|
| PROC page: Activate Vectors-To-Final?, Activate Approach?, Select Approach?/Arrival?/Departure? | Same five options; activate options greyed until an approach is loaded; loaded procedures listed below | `TestProcPage` |
| Procedure window, "GPS" right of GPS-flyable approaches | RNAV/GPS route types (R, P, H) show "GPS"; VOR/ILS etc. don't | `TestProcPage`, `TestLoadCIFP` |
| Transitions window, "VECTORS" option | VECTORS listed first, then IAF transitions | `TestLoadCIFP` |
| SID/STAR: transition then runway windows | Same (windows skipped when empty; "NONE" with no data) | `TestProcPage`, `TestProcPageNoData` |
| Load? adds to the plan, keeps navigating en route | Approach appended after the destination airport; STAR before it; SID after the departure airport | `TestFlyRNAVApproach`, `TestDepartureAndArrival` |
| Activate? → direct to the IAF, Active FPL page shown | Same | `TestProcPage` |
| Re-activating before the MAP → Restart Approach confirmation | "Restart Approach?" Yes/No | `TestProcPage` |
| Non-GPS approach reminder, confirm with Yes? | Pop-up "GPS for monitoring only - use VLOC" (wording ours) | `TestProcPage` |
| Within 31 NM of destination: ENR → TERM | Same; TERM on STAR legs; DPRT (0.3 NM) on SID legs within 30 NM of the departure airport (2026-11-23-guide-features.md) | `TestFlyRNAVApproach` |
| FAF is TO waypoint and within 45° of final: approach mode; 1.0 NM → lesser of 0.3 NM / 2° over the last 2 NM | Same; 2° measured to the MAP (threshold) | `TestFlyRNAVApproach`: FSD 1.0 at >2 NM, 0.587 at 1 NM, 0.175 at the FAF (5 NM final) |
| After the FAF: tightens to 350 ft at the MAP | 2° angular, clamped 350 ft..0.3 NM | log: 0.058 NM at the MAP |
| Annunciation LPV / LNAV+V / LNAV | LPV with an SBAS path point record; LNAV+V with a coded vertical angle; else LNAV | `TestFlyRNAVApproach` (LPV) |
| "Arriving at waypoint" approaching the MAP | Same, 10 s out | `TestFlyRNAVApproach` |
| At the MAP: SUSP, FROM, guidance on the extended final | Same; no sequencing until OBS | `TestFlyRNAVApproach` |
| OBS starts the missed approach; MAPR, 0.3 NM | Same | `TestFlyRNAVApproach` |
| Course-to-altitude leg: SUSP re-appears within seconds; with baro altitude it sequences on reaching it | SUSP on activation unless `State.BaroValid`; auto-sequence at `BaroAltFt` ≥ altitude; leg shown as "3000ft" | `TestFlyRNAVApproach`, `TestDepartureAndArrival` |
| "Hold direct/parallel/teardrop" before the hold fix | AIM sectors (direct 180°, parallel 110°, teardrop 70°) from the track 10 s before the fix | `TestHoldEntry`, `TestFlyRNAVApproach`, `TestHoldInLieuHF` |
| SUSP at the missed approach holding point | HM (and HA without baro) suspend; HF ends after one circuit | `TestFlyRNAVApproach`, `TestHoldInLieuHF` |
| Vectors-to-final: "VTF" on the active leg, approach mode at once, 2° (max 1 NM, min 350 ft), ends SUSP | Same | `TestVectorsToFinal` |
| DME arc: "Left to ###° in x sec" onto the arc, follow the arc | AF/RF legs: XTK from the arc, DTK = tangent, turn advisory at the arc end | `TestDMEArc` (max deviation < 0.15 NM) |
| Procedure turn stored as a leg: outbound, "Left to 160° in x sec" about a minute out, then the PT leg, sequencing inbound after the 180° turn | Outbound leg to a "D3.0" point (3 NM), fly-by onto the 45° "PTURN" leg, sequence when the track is within 90° of the inbound course | `TestProcedureTurn` |
| Course-from-fix-to-distance points named "D13.0" | FD/CD/VD/FC points named "D" + distance | — |
| "man seq" legs: SUSP, distance FROM the fix, OBS to sequence | VM/FM/VI/CI/VR/CR shown "man seq", FROM, distance from where the leg began | `TestDepartureAndArrival` (CA), `TestDMEArc` plan |

## Still to observe on the trainer

- Exact PROC page layout and order of the options; how loaded procedures are
  shown (we list "KXMP-RNAV 36.WESTT").
- Procedure names in the window (we print "RNAV 36", "VOR/DME 18",
  "RNAV 16 Y") and the non-GPS reminder text.
- The ident used for the procedure turn leg (ours "PTURN") and its outbound
  point (ours "D3.0", 3 NM), and how far out the PT turn advisory appears.
- FPL page procedure headers: now drawn ("Approach RNAV 36" title rows).
- Hold timer on the Default NAV page and holding/PT roll steering — ours only
  guides the inbound course.
- ~~Whether TERM/LNAV shows for overlay or ILS approaches~~: the trainer
  shows LNAV on an ILS from the FAF leg (2026-11-24-turns-and-distances.md);
  ours now does too. The DME arc end is a "Next DTK" alert, not "Left to".
- When "Load?" is used without activating, the trainer may treat sequencing
  into the approach differently; ours flies to the airport then the IAF.
