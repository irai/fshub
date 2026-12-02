# Check record: GI 275 ADI references and alerts (2026-12-02)

## Sources

- GI 275 Pilot's Guide, 190-02246-01 Rev. T ("GI 275 PG"), read as text:
  p. 40 (standard rate turn bank angle pointers), p. 41 (airspeed trend
  vector, Vne), p. 42 (Vspeed references and ADI Options > Airspeeds),
  p. 45 (altitude trend vector), p. 60 (altitude alerting), p. 61
  (minimum altitude alerting, ADI Options > Minimums) and p. 64 (AHRS
  failure). Its figures were not used.
- No trainer: Garmin has no PC trainer for the GI 275.

## Evidence

- `go test ./panels/garmin/gi275/`: `TestTrendVectors`,
  `TestAltitudeAlertField`, `TestAltitudeAlerting`, `TestVspeedBugs`,
  `TestMinimumsBug`, `TestStandardRatePointers`, `TestAirspeedsMenu`,
  `TestInstallOptions`.
- The screenshots of those tests (`GI_SCREENSHOTS`) looked at.
- The alerting, trend and standard rate code moved from the GDU 1210 to
  `panels/garmin/efis`; `go test ./panels/garmin/gdu1210/` with
  `GDU_SCREENSHOTS` before and after: all 95 screenshots identical.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| Airspeed trend vector: a magenta line right of the speed range strip to the speed in 6 s, or 10 s as configured; absent while the speed holds or without the data | GI 275 PG p. 41 | `TestTrendVectors`, `TestInstallOptions` |
| The indicated airspeed turns yellow while the trend vector crosses Vne; white on red above Vne | GI 275 PG p. 41 | `TestTrendVectors` |
| Altitude trend vector: magenta, right of the altitude tape, to the altitude in 6 s at the present vertical speed | GI 275 PG p. 45 | `TestTrendVectors` |
| Vspeed bugs Glide, Vx, Vy, Vr at their speeds on the tape | GI 275 PG p. 42 | `TestVspeedBugs` |
| ADI Options > Airspeeds: All On, All Off, each Vspeed on or off; the Large knob highlights, the Small knob adjusts; Restore Defaults; values return to the defaults at a restart | GI 275 PG p. 42 | `TestAirspeedsMenu` |
| Minimum altitude bug on the altitude tape, parked at the end off the tape; cyan beyond 100 ft, white within 100 ft, yellow once reached; reset at a restart | GI 275 PG p. 61 | `TestMinimumsBug` |
| ADI Options > Minimums: the bug on or off, the source, the value | GI 275 PG p. 61 | `TestAirspeedsMenu` |
| Altitude alerting reset by a new selection; within 1000 ft the Selected Altitude flashes 5 s and becomes a white box with black numerals; within 200 ft it flashes 5 s; beyond 200 ft after reaching it, yellow text on black, flashing 5 s, the bug yellow | GI 275 PG p. 60 | `TestAltitudeAlertField`, `TestAltitudeAlerting` |
| Standard rate turn bank angle pointers on the roll scale at the bank for 3°/s at the TAS; removed with the attitude | GI 275 PG pp. 40, 64 | `TestStandardRatePointers` |

## What differs or is not done

- No aural alerts: the altitude alerter's tone and "Minimums Minimums".
- Minimums are barometric only; there is no radio altimeter in fshub.
- The pointers are hidden below 60 kt TAS or 40 kt indicated, as on the
  GDU 1210; the GI 275 guide gives no limit.
- The 1000 ft white box stays until the 200 ft alert: the guide does not
  say how long it lasts.
- Vle, Vmca and Vyse are not drawn: fshub's aircraft profiles do not have
  them.
- The settings are not kept across restarts, as the guide says for the
  Vspeed values and minimums.
