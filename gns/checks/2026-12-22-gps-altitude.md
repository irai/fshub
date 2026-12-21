# Check record: GPS altitude and indicated altitude (2026-12-22)

Applies to the GNS and the GTN family (shared state, `gns/nav`), and to the
G1000, GDU 1210 and GI 275 displays.

## Sources

- Garmin G1000 and GTN 625/635/650 pilot's guides, terrain and TAWS
  sections, read as search extracts and not as whole documents: the unit
  converts GPS altitude to a height above mean sea level (GSL altitude) and
  uses that for terrain alerts. It needs no altimeter setting. GPS altitude
  can differ from the altimeter, and the altimeter is the reference for
  assigned altitudes.
- X-Plane's `DataRefs.txt` (12, 2026-11-09): `elevation` is metres above
  mean sea level, `altitude_ft_pilot` follows the pilot's altimeter setting.
- MSFS SDK: `PLANE ALTITUDE` is the aircraft's altitude, `INDICATED
  ALTITUDE` the altimeter's.
- Trainer: not run.

## What was wrong

- On X-Plane both altitudes were the true one. The altimeter did not follow
  its setting.
- On MSFS both were the indicated one. Terrain, traffic and the GSL field
  moved with the altimeter setting.
- The navigators replaced the GPS altitude with the indicated one.

## Evidence

- The tests below, on the in-process bus and with hand-written values.
- Not flown in MSFS or X-Plane. To check live: change the altimeter setting
  in flight. The altimeter must move; the GSL field and the terrain colours
  must not.

| Behaviour | Source | Test |
|---|---|---|
| The two altitudes are separate on X-Plane and MSFS | DataRefs.txt, SDK | `TestCoreInstruments` (`xplane`), `TestCoreGPSAltitude` (`msfs`) |
| `GPS_POSITION` has the GPS altitude, `AIR_DATA` the altimeter's | design | `TestTwoAltitudes`, `TestNavigatorAltitudes` |
| Terrain alerts use the GPS altitude | PG, terrain | `TestTerrainAlert` (`gdu1210`) |
| VNAV goes by the altimeter when there is one | charted altitudes are flown on it | `TestVNAVUsesAltimeter` |
| A selected altitude drawn over terrain is moved to its true height, so an aircraft level at it is on the line | fshub's choice | `TestTrueAlt` |

## Differs or not done

- The relative altitude of traffic is the difference of two true
  altitudes, because that is what the simulators give. A real system
  compares pressure altitudes.
- Whether the real units use the altimeter or GPS altitude for VCALC and
  VNAV was not checked. They keep using the altimeter, as before.
- Legs that end at an altitude still wait for the pilot (`State.BaroValid`
  is not set), as before.
- Height above ellipsoid and geoid error are not modelled.
