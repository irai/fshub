# Flight instructor panel (`fshub.aiinstructor`, AI#n)

The flight instructor runs a lesson. The student picks one on the panel's
page, sets the aircraft and the flight plan up in the simulator, and flies.
The panel follows the flight and says what a flight instructor and ATC
would:

- the briefing for each step, the calls to make and what ATC answers;
- a correction when the aircraft leaves the planned track or the cleared
  altitude, goes below a minimum, is on the wrong frequency or has the wrong
  squawk.

## Who says what

These are IFR lessons, so the two voices have different jobs:

- **ATC tells the pilot what to do.** Levels, tracks, frequencies and the
  squawk reach the student as ATC calls in the lesson's `calls`, as they
  would on the radio.
- **The instructor corrects.** It holds the pilot to what ATC cleared, and
  outside controlled airspace to the flight plan, and it says which: "your
  cleared level" on the frequency of a unit marked `"control": true`,
  "your planned level" elsewhere. Its briefing (`do`) is for what ATC does
  not say: the set-up, technique, and flying outside controlled airspace.

So a lesson puts an instruction in an ATC call, and gives the step the
matching `alt_ft`, `to` or `com` for the instructor to check.

It is separate from the instructor station (`panels/instructor`), which
moves the aircraft and fails systems.

## Rules it keeps

- **It only reads the bus.** Position, air data, COM 1, the transponder and
  the flight plans in the cockpit. It writes nothing to the simulator and
  sends no command to another panel.
- **It needs no other panel.** The lesson carries the planned track.
  Waypoints are found in this host's navigation data, then in the student's
  flight plan (any navigator's `fpl` object, or the simulator's own plan).
- **fshub decides every number.** Altitudes, headings and frequencies come
  from the lesson and the aircraft, in `monitor.go`. The voice model of the
  next stage chooses words only.
- **A lesson holds no navigation data.** It names waypoints. `points` is for
  a place neither the data nor the plan has.

## Files

| File | What |
|---|---|
| `lesson.go` | The lesson format, its checks, and loading. |
| `lessons/*.json` | The built-in lessons, embedded in the binary. |
| `monitor.go` | The checks: steps, findings and when each is said. No bus, no clock of its own, so the tests fly it second by second. |
| `panel.go` | The panel: reads the bus once a second, keeps the feed, serves the page. |
| `index.html` | The page. It can speak the feed with the browser's own voice. |

## Lessons

A lesson is a JSON file. Your own go in the `fshub/lessons` folder of your
user configuration folder (the page shows the path). A file with the id of
a built-in lesson replaces it. "Read lesson files again" on the page loads
an edited file without a restart.

```json
{
  "id": "ysbk-yscn",
  "title": "Bankstown to Camden",
  "callsign": "Victor India Quebec",
  "squawk": "3241",
  "frequencies": {"dep": {"name": "Sydney Departures", "mhz": "118.400", "control": true}},
  "tolerances": {"alt_ft": 100, "track_nm": 1},
  "parts": [{
    "id": "outbound", "title": "Outbound",
    "steps": [{
      "id": "direct", "title": "Direct Camden",
      "calls": [{"who": "atc", "text": "{callsign}, cleared direct Camden, maintain 3000."}],
      "to": "YSCN", "alt_ft": 3000, "com": "dep", "squawk": true,
      "until": {"within_nm": 5, "of": "YSCN"}
    }]
  }]
}
```

A lesson has **parts** (the student can start at any part), and a part has
**steps**. While a step is current the monitor checks what the step sets:

| Field | Check |
|---|---|
| `alt_ft` | The cleared altitude. A climb or descent to it is not a finding. Leaving it by more than the tolerance for 5 s is, as is passing through it, or not climbing or descending toward it for 15 s. |
| `min_alt_ft` | Never below it. Said at once, and marked urgent. |
| `from`, `to` | The leg. With no `from` it starts where the step began (a direct-to). More than the tolerance off it for 10 s is a finding, with the side, the distance and an intercept heading (30°, or 45° when more than three tolerances off). `track_nm` sets the step's own tolerance. |
| `com` | COM 1 must be on that frequency `settle_sec` (30 s) after the step begins. A frequency with no `mhz` is not checked. |
| `squawk` | The lesson's code must be set, after the same time. |

`until` ends the step when every field it sets holds: `alt_above`,
`alt_below`, `ias_above`, `within_nm` or `beyond_nm` with `of`, `reached`
(within 1 NM), `com`, `squawk`, `plan_has` (a flight plan has these
waypoints in order). With no `until` the student presses Next. Next always
works, so a step whose condition can't be known (a waypoint with no
position) is never a dead end.

`calls` are by `you`, `atc` or `instructor`. `{callsign}`, `{squawk}` and
`{f.key}` (a frequency) are filled in.

A finding that stays is said again every `repeat_sec` (30 s). When the
student corrects an altitude or track finding, the instructor says so.

## The first lesson

`lessons/ysbk-ybth-rnp35.json`: Bankstown to Bathurst on the MECKO ONE
departure, NOLAN transition, direct KADAM; airwork on the RNP runway 35
approach; return to Bankstown via RNP Z. Not in the lesson yet:

- the frequencies of Bankstown Ground and Tower and the Bathurst CTAF;
- the levels after KADAM, and the approach's altitudes at each fix and its
  minimum;
- the return leg and the RNP Z approach (placeholder parts).

The waypoint names are as the student gave them and need checking against
the charts. A name the navigation data and the flight plan lack shows as
"Not found" on the page, and the track to it is not checked.

## Not done yet

- Stage 2: findings spoken by a voice model. Stage 3: the student's calls
  heard and graded, ATC answering with variations. Until then the page
  shows the calls and can read the feed with the browser's voice.
- A saved debrief. The page shows the feed and the count of corrections.
- Altitude is the indicated altitude. There is no check of the altimeter
  setting, speed, or the vertical path of an approach.
- The intercept heading does not allow for wind.

## Tests

`monitor_test.go` flies the monitor on fictional points. `lesson_test.go`
covers the format, the user's folder and the page's endpoints.
`panels/all/aiinstructor_test.go` runs the panel on the in-process bus
against the demo aircraft, with a GTN supplying the flight plan.
