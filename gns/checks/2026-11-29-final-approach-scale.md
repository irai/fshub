# Check record: CDI scale on the final approach segment (2026-11-29)

Applies to the GNS and the GTN family (shared `gns/nav` engine).

## Sources

- Garmin pilot's guide 190-03123-01 Rev B, "Course Deviation Indicator
  (CDI) Scaling", two figures, described here in words:
  - "Typical LNAV, LNAV+V, and Visual Approach Service Level CDI
    Scaling": 1.0 NM until 2 NM before the FAF, then narrowing to the FAF,
    where "CDI scale is set to the smaller of 0.3 nm or an angle set by
    the system". After the FAF it stays at 0.3 NM, then follows the angle
    down to 350 ft, which it reaches before the end and then holds.
  - "Typical LNAV/VNAV, LP, LP+V, and LPV Approach Service Level CDI
    Scaling": 1.0 NM until 2 NM before the FAF, then narrowing to the FAF
    with no 0.3 NM step. After the FAF an "angle based on database
    information" narrows all the way to the "course width" at the
    "Landing Threshold". Alongside the runway it holds the course width.
    After it, 0.3 NM.
- The same guide, text: approach scaling starts "within 2.0 NM of the
  final approach fix"; a missed approach sets 0.3 NM.
- 500W pilot's guide (as recorded in `2026-11-22-procedures.md`): 2°
  angular, 350 ft at the MAP.
- EASA SIB CE-11-16 (2011), as reported: on 400W/500W units the lateral
  full scale on some LNAV/VNAV and LNAV+V approaches could go outside the
  allowed limits when the FAF is more than seven nautical miles from the
  MAP; LPV was not affected.
- Trainer: not run for this.

## What was wrong

Every level of service used the first figure's shape: the smaller of
0.3 NM and 2° measured from the threshold, never under 350 ft. For an LPV
that is wrong in two ways:

- the scale reached 350 ft 1.65 NM before the threshold and stopped
  closing there, where a localizer-like scale is still closing at the
  threshold. At 1 NM it was 350 ft where it should be 562 ft: too
  sensitive by 60%;
- it was held to 0.3 NM, which the second figure does not show.

## What changed

LPV, LP and LNAV/VNAV now have the second figure's shape: the course
width at the threshold plus 2° of distance before it. LNAV and LNAV+V are
unchanged.

| Before the threshold | LNAV, LNAV+V (unchanged) | LPV, LP before | LPV, LP now |
|---|---|---|---|
| 0 | 350 ft | 350 ft | 350 ft |
| 1 NM | 350 ft | 350 ft | 562 ft |
| 3 NM | 0.105 NM | 0.105 NM | 0.162 NM |
| 5 NM (a FAF) | 0.175 NM | 0.175 NM | 0.232 NM |
| 10 NM | 0.300 NM | 0.300 NM | 0.407 NM |

LNAV/VNAV follows the LPV column but is held to 0.3 NM.

## Evidence

- `go test ./gns/nav -run "FinalScale|FlyRNAVApproach|VectorsToFinal"`.
- All packages pass.
- Not flown in MSFS or X-Plane.

| Behaviour | Source | Test |
|---|---|---|
| LPV, LP: an angle narrowing to the course width exactly at the threshold; no 0.3 NM limit | Garmin PG, second figure | `TestFinalScale`, `TestFlyRNAVApproach` |
| The course width is held alongside the runway | Garmin PG, second figure | `TestFinalScale`, `TestFlyRNAVApproach` (past the MAP) |
| LNAV, LNAV+V: the smaller of 0.3 NM and the angle, down to 350 ft before the threshold | Garmin PG, first figure | `TestFinalScale` |
| 1.0 NM narrowing over the 2 NM before the FAF to the final segment's scale there | Garmin PG, both figures | `TestFlyRNAVApproach` |
| Vectors-to-final uses the final segment's scale, at most 1.0 NM | Garmin PG ("CDI scale varies if VTF is activated"), 500W PG | `TestVectorsToFinal` |
| A 350 ft course width and 2° give 0.3 NM at 6.9 NM | SIB CE-11-16 (seven nautical miles) | `TestFinalScale` |

## Differs or not done

- The angle and the course width are nominal: 2° and 350 ft (106.75 m).
  A certified receiver takes them from the approach's final approach
  segment data block, where the course width is often 105 m and the angle
  follows from the runway's length. fshub's data sources do not carry
  that block. On a short runway the real angle is wider than 2°.
- The agreement between the nominal values and the bulletin's seven miles
  is the only check that 2° and 350 ft are what the units use. It is an
  inference, not a statement in a guide.
- LNAV/VNAV is held to 0.3 NM. The figure shows no such limit; the limit
  is fshub's reading of the bulletin, which was about LNAV/VNAV going
  past what its minima allow.
- Visual approaches and LP+V are not modes fshub has.
- No integrity monitoring: the level of service never downgrades in
  flight, so the scale never changes shape on an approach.
