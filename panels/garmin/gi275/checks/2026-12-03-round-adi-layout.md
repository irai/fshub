# Check record: GI 275 round ADI layout (2026-12-03)

## Sources

- GI 275 Pilot's Guide, 190-02246-01 ("GI 275 PG"), section 2, Flight
  Instruments: the ADI figure "Comparator Annunciations", supplied by the
  user, and the text on the attitude indicator (roll scale ticks at 10,
  20, 30 and 60 degrees, hollow triangles at 45), the airspeed indicator
  (labels and major ticks every 10 kt, minor ticks every 5 kt, the
  airspeed in the black pointer, the trend vector beside the colour
  strip), the altimeter (labels and major ticks every 100 ft, minor
  ticks every 50 ft, the selected altitude above it and the barometric
  setting below) and the heading (a rotating compass card).
- The real unit, as described by the user: the airspeed and altitude
  scales are around the circle, and the readouts point outward at them.
- The figure is described in words here and is not in the repository.
  It shows: the attitude over the whole round screen with the aircraft
  symbol at its centre; the zero index and roll pointer at the top of
  the rim; scale labels close to the left and right rim, further in
  towards the top and bottom as the rim curves; an airspeed readout
  whose point is at the left rim and whose last digit rolls in a taller
  right end; an altitude readout whose point is at the right rim, with a
  large thousands digit, a smaller hundreds digit and two small rolling
  digits; altitude labels as a digit with a small hundreds digit; a
  small box under the altitude readout with an up arrow and "0.6"; the
  selected altitude field at the upper right; the barometric setting at
  the lower right and a cyan heading field at the lower left; pitch
  lines labelled at 10 degrees only; the heading readout at the foot of
  the screen on the heading scale, with the bug on the scale above it.
- A second figure of the guide, supplied by the user, which names the
  Airspeed, Altitude, HDG and BARO buttons. It shows each button running
  out to the rim, its outer end cut by the rim and its inner end
  rounded, with a raised look: lighter at the top, dark at the foot. It
  also shows a "VS" box with the vertical speed under the altitude
  readout, and a level heading tape with the readout under it.
- The real unit, as described by the user: the buttons are flush against
  the rim, not floating, and look rounded and raised.
- No trainer exists for the GI 275.

## Evidence

- `go test ./panels/garmin/gi275/`: all tests pass. `TestTrendVectors`,
  `TestAltitudeAlertField`, `TestVspeedBugs`, `TestMinimumsBug` and
  `TestFailures` now look for their marks on the rim.
- `go test ./panels/...` and `go vet ./panels/...`: pass. The shared
  `efis` drawing is unchanged, so the GDU 1210 is unchanged.
- Screenshots with `GI_SCREENSHOTS`, looked at before and after:
  `gi275-cruise.png`, `gi275-climb-turn.png`, `gi275-ils.png`,
  `gi275-trends.png`, `gi275-vspeeds.png`, `gi275-adc-fail-gsl.png`,
  `gi275-3-1-metric.png`, `gi275-alert-deviate.png`, `gi275-vne-std.png`
  and `gi275-minimums.png`.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| The attitude fills the screen, the aircraft symbol at its centre | PG figure | `TestAttitude`, screenshots |
| Airspeed and altitude ticks start at the rim, labels inside them | PG figure, real unit (user) | screenshots |
| The readouts point outward at their scales | PG figure, real unit (user) | screenshots |
| The speed range strip, trend vectors and selected bugs are on the rim | PG text (beside the colour strip), figure | `TestTrendVectors`, `TestAltitudeAlertField` |
| Altitude labels: thousands with a small hundreds digit | PG figure | screenshots |
| Altitude readout: large thousands, smaller hundreds, two rolling digits | PG figure | screenshots |
| Pitch lines labelled every 10 degrees, shorter lines at 5 and 2.5 | PG figure | screenshots |
| Selected altitude above the altimeter, baro setting below, heading field below the airspeed | PG text and figure | `TestTouchFields` |
| The airspeed, altitude, HDG and BARO buttons are flush against the rim, rounded and raised | PG figure, real unit (user) | `TestTouchFields`, screenshots |
| Heading readout on the card at the foot of the screen | PG figure | `TestFailures`, screenshots |

## What differs or is not done

- **Vertical speed.** The box under the altitude readout is taken to be
  the vertical speed in thousands of feet per minute: the altimeter
  figure labels a "Vertical Speed" item and the text does not describe
  it. The fixed vertical speed scale the panel had right of the
  altimeter is removed, because the figure has the altitude pointer at
  the rim with no room for one. The user, a GI 275 pilot, confirmed that the box is the vertical
  speed. The 100 fpm at which it appears is ours.
- **The heading** is drawn as a compass card arc, as the text says. In
  both figures its labels are level, as on a tape. The user chose to keep the arc.
- The autopilot mode bar of the second figure is drawn; see
  `2026-12-03-flight-director.md`. The lower buttons and the CDI are
  where the second figure has them, also with no autopilot, where the
  first figure has the buttons lower.
- The tapes' backgrounds are plain rounded rectangles cut by the rim;
  the figure's exact outline is not copied.
- The roll arc and its 45 and 60 degree marks cross the top of the
  scales and the fields above them, as in the figure.
- Sizes are measured from one figure by eye and scaled to 480 pixels.
