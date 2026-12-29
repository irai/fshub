# Check record: cloud and runways in the Demo Aircraft window (2026-12-30)

Adds to [the Demo Aircraft window](2026-12-29-demo-aircraft-window.md).

## Sources

- The user's request: runways and their numbers that can be recognised from
  a distance on an approach; cloud down to 100 ft above the minimums; a small
  slider with altitude markers that sets the cloud base; the view stays the
  one from behind the aircraft.
- The user's report on the first slider, upright at the right of the view: it
  looked like an altitude indicator. It must be less intrusive, a popup that
  is hidden after the choice.
- The user's next request: the slider in height above the ground, so it is
  easy to set for an airport.
- There is no Garmin unit or trainer behind this window. The haze, the
  lights and the sizes are our own.
- Runway positions: the centre, true heading and length in the simulator's
  airport records, through the gateway (`simnav.runwayThresholds`).

## Evidence

- `go test ./panels/flightctl ./gns/simnav`: the tests in the table.
- Drawn with the demo aircraft on a 3° path to runway 11C at Bankstown, over
  real terrain and with the runways of the gateway's MSFS 2024 cache, at
  3, 1.45, 0.85, 0.5 and 0.2 NM, and pictures of it looked at.
- `BenchmarkScene` 3.6 ms and `BenchmarkSceneUnderCloud` 4.0 ms a frame, on
  the development PC, over flat ground.
- All 5151 runway fixes on approaches in that cache (2705 airports) are at
  the centre of their runway, not at the threshold.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| A button says what is set and opens a slider, which goes away 1.5 s after the choice, or at a touch elsewhere | request | `TestCloudSlider` |
| The slider sets the cloud base by touch, drag and wheel; its end is a clear sky | request | `TestCloudSlider`, `TestCloudScale` |
| The base is a height above the airport the navigators' flight plan goes to (approach, arrival, direct-to, last airport), else above the nearest; it does not move as the aircraft passes others | request | `TestDestination`, `TestCloudIsAboveTheAirport`, `TestCloudFollowsTheNavigator` |
| The first 1000 ft take most of the scale, in steps of 20 ft (10 ft with the wheel) | design | `TestCloudScale` |
| The aircraft is clear of cloud at the base, and wholly in it 60 ft above | request | `TestFog` |
| The haze lets the runway be seen from the base on a 3° path, not much further | design | `TestFog` |
| Runways lie between their thresholds, parallel ones apart | request | `TestStrips`, `TestThresholdsFromTheGateway` |
| A runway fix at the centre of the runway is not taken for its threshold | cache, above | `TestRunwayFixAtTheCentre` |
| A sign gives the number of the end the aircraft comes to; the runway it is lined up with is white | request | looked at |

## Differs or not done yet

- **The navigators still use the simulator's runway fix as it is**, so on
  MSFS 2024 data the missed approach point and the foot of the glidepath are
  at the middle of the runway. On a 6000 ft runway a 3° path is then about
  160 ft too high at the threshold.
- The cloud is in this window only. Synthetic vision still shows the ground.
- The height is above the airport's elevation, not the runway threshold's,
  which the navigation data lacks. A chart may give its height above the
  threshold.
- The cloud is level, at one altitude above sea level. With a destination
  much higher than the start, or lower, it is not at the set height over the
  start.
- The haze takes the ground as flat, at the lower of the ground below and
  the nearest airport. Hills above the horizon are in the cloud.
- The minimums are not in the navigation data, so the pilot sets the base
  from the chart.
- Approach lights and a 3° PAPI show at every runway of 4000 ft or more. The
  data does not say what a runway has.
- Of runways close together on the picture only one has a sign.
- The base goes back to clear when fshub starts again.
- Not tried on a Raspberry Pi.