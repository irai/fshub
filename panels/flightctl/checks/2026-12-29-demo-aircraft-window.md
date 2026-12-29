# Check record: Demo Aircraft window (2026-12-29)

Updates [the flight test panel's stick](../../../gtn/checks/2026-12-03-flight-test-panel-stick.md).
The flight test panel is now the Demo Aircraft window: it shows the demo
aircraft from outside and has the controls to fly it.

## Sources

- The user's request: a small window about 640 pixels wide, of a fixed
  size, that shows the aircraft moving; controls to move it; heading, course
  and speed can be set; no avionics in it; no generated forests; the place
  is set on the instructor panel; the name is Demo Aircraft.
- There is no Garmin unit or trainer behind this window. Its layout, the
  aircraft's shape and the step sizes are our own.
- The ground is the terrain fshub has already, through the synthetic vision
  renderer (`efis.SVT`). The runways come from the navigation data.
- The user's report after flying the first version, the same day: the stick
  changed too fast and continuously; a bank of 15° and a pitch of some
  degrees must stay where they are put. The pad then set the elevator, not
  the pitch, and a click anywhere moved the stick there.

## Evidence

- `go test ./panels/flightctl`: the tests in the table.
- `go test ./panels/all -run TestDemoAircraftWindowWithTheGTN`: a whole
  flight with the demo aircraft, on two instances.
- `go test ./display -run TestRunFrameRate`.
- Drawn from the running demo aircraft with real terrain, at Bankstown and
  at Innsbruck, and the pictures looked at. A frame took about 10 ms on the
  development PC (13 ms at twice the size), so 30 frames a second use about
  a third of one core.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| HEADING turns the heading bug; FLY HDG flies it, at the present altitude | request | `TestControlsSendSimCommands`, `TestDemoAircraftWindowWithTheGTN` |
| COURSE is NAV 1's OBS | request | the same |
| SPEED is the throttle, on the demo's scale; under 40 kt it stops | request | the same |
| − and + repeat while held, faster after ten repeats | design | `TestHoldRepeats` |
| The stick selects a bank in steps of 5° (to 30°) and a pitch in steps of 1° (to 10°), and stays there; LEVEL lets go of both | request (see below) | `TestStickFliesTheAircraft` |
| The aircraft holds the bank and the pitch selected, also while the speed changes | request | `TestDemoAircraftWindowWithTheGTN`, `TestStickPitchHeld` |
| Pitch is counted from level flight, so up climbs and down descends at any speed | design | `TestStickPitchHeld` |
| A tap beside the knob is one step; the knob moves only when it is dragged | design | `TestStickFliesTheAircraft` |
| Let go, the aircraft rolls and pitches back to level smoothly | design | `TestStickPitchHeld` |
| The stick takes the aircraft from the demo's pilot, not from fshub's autopilot | design | `TestWhoFlies` |
| PAUSE stops the aircraft where it is | design | `TestDemoAircraftWindowWithTheGTN` |
| With a real simulator it says so and sends nothing | design | `TestOnlyTheDemoAircraft` |
| The motion is even though positions come 10 times a second | design | `TestMotionIsEven` |
| The aircraft shown banks the way it does | design | `TestAircraftBanks` |
| Hills hide the ground lines behind them | design | `TestHillsHideTheGroundBehind` |

## Differs or not done yet

- MSFS and X-Plane can no longer be flown by hand from this panel.
- The HSI is gone: the navigators and the displays show it.
- The demo aircraft has no ground. When it is under it, the view is drawn
  from just above and says so.
- A runway is drawn through the airport's reference point along the heading
  its name gives, so parallel runways lie on each other. The navigation data
  has no runway ends.
- The picture is about 150 ms behind the aircraft, to move evenly.
- Where there is no terrain data the ground is flat, at sea level.
- After a large change of power the pitch is off by up to about 1° for some
  seconds, until the servos have trimmed. Slow climbs with little power can
  lose speed to the stall, as in an aircraft.
- Not tried on a Raspberry Pi. Its screen draws 15 frames a second.