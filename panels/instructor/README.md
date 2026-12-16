# Instructor panel (`fshub.instructor`, IOS#n)

One panel to teach with. It has five pages:

| Page | What it is for |
|---|---|
| Fly | The flight as it is flown: the phase, what the aircraft is held to, the next fix, the instructor's words, and the failures used most. |
| Position | Put the aircraft on final, in the circuit, before the final approach fix, or anywhere on the map. |
| Failures | Fail sensors, aircraft systems and panels, now or later. |
| Lessons | Fly the plan in the navigator, or a scripted lesson. |
| Debrief | The score, and each plate as it was flown. |

It is a panel like the others: it opens in a window, on a Pi's screen or
on the panel's web page, 1024 by 768. It took the place of two panels that
were pages in a browser: the instructor station, whose type it keeps, and
the flight instructor (`fshub.aiinstructor`). A host that ran either gets
this one, with its window (`app/panels.go`, `moveOldPanels`).

The part that follows a flight and says what an instructor would is the
**coach** (`coach/`). The student either:

- loads a flight plan in a navigator. That is all: the instructor asks for
  one, and starts on it by itself. See "Fly your plan" below. Or
- picks a scripted lesson an instructor wrote: the steps, the ATC calls
  and what the student is held to.

With a lesson the panel says what a flight instructor and ATC would:

- the briefing for each step, the calls to make and what ATC answers;
- a correction when the aircraft leaves the planned track, the cleared
  altitude, an assigned heading or the descent path of an approach, goes
  below a minimum or above a maximum, breaks a speed, bank or sink-rate
  limit, or has the wrong frequency, squawk or altimeter setting.

The Fly page also shows how far the aircraft is from each thing it is held
to (the gauges), so the student sees a deviation grow before the instructor
speaks.

## The voice

On Windows the panel speaks the instructor's and ATC's lines with the
computer's own voice (SAPI, `voice_windows.go`). ATC speaks faster. A
safety line cuts off what is being said. The student's own calls are not
spoken: they are the student's to make. "Voice on" at the bottom right
turns it off, and the choice is kept. On a Pi there is no voice; the
panel's web page can speak the lines instead.

## Position

- The presets work from the waypoint and the runway at the top right. At
  first that is the airport of the plan's approach, or the nearest one.
- **On final**: on a 3° path to the runway. **Left downwind**: 1 NM left of
  the runway, 1000 ft above it. **Overhead**: 1500 ft above it. **Before
  the final fix**: 2 NM before the final approach fix of the plan's
  approach, at its altitude.
- The runway's course comes from the thresholds the gateway has, else from
  the approach to it, else from the runway's number. The last can be a few
  degrees out.
- A tap on the map, or the - and + keys, put the aircraft anywhere.
- "Put it back" undoes the last move.
- The simulator refuses a speed under 50 kt: the aircraft would stall.

## Failures

The cards and the panel tiles are the ones of the fshub window's main page
(`panels/ui`), and both make their list of what can fail in the same place
(`panels/failures`). A failure set in one shows in the other.

"Fail it" says when:

| When | It fails |
|---|---|
| Now | At once. |
| At an altitude | When the aircraft passes the altitude, climbing or descending. |
| At a fix | Within 0.3 NM of a fix ahead in the plan, or as the aircraft passes it within 2 NM. |
| By surprise | At a random moment within the minutes set. The clock stops while the simulator is paused. |

A failure that waits is blue, with what it waits for. Tap it again to
cancel it. "Restore everything" also cancels the ones that wait. They are
kept in this panel's memory: one is lost if fshub stops on this host.

A panel can fail as a whole, or only one of its signals ("No data", or
"Failed"). A signal always fails at once.

## Fly your plan

The student loads any flight plan in a navigator on the bus (a GTN or a
GNS): a departure, en route waypoints, an arrival, an approach, or just a
direct-to. Until there is one, the instructor asks for it. The flight starts
by itself once the plan has stayed the same for 8 s (`planSettle`), so a plan
being typed in is not started at each waypoint. The student can give the
approach's minimum (DA or MDA), which the navigation data lacks, at any time,
also in flight; the approach brief asks for it. A plan the student stops is
not started again until it changes, or from "Fly it again" on the Lessons page.
The instructor makes a lesson from the plan
(`plan.go`) with a part for each thing the plan has, in the order flown:

| Part | Held to |
|---|---|
| Departure | The departure's plate: its track and its altitudes, as in "Plates" below. |
| En route | The navigator's active leg (`follow_plan`), and the level the student settles at (`hold_level`). |
| Arrival | The arrival's plate. |
| Approach | The approach's plate, its descent path, and the minimum, if one was given. |

Bank more than 30° is a finding throughout. Nothing else is assumed: there
are no ATC calls, frequencies, squawk or QNH, because the plan does not
have them.

- **The plan comes from the bus.** The panel reads the plan each navigator
  shares (the `fpl.view` object, `nav.SharedPlan`): its procedures by reference, its
  legs and the active leg. Navigators of one GPS system share one plan;
  the panel takes the latest one sent. The procedures are fetched from the
  gateway as plates, as a lesson's are.
- **It starts where the aircraft is.** The first part is the one the
  navigator's active leg is on. A plan of only procedures does not say
  which one a leg is on, so the plates' fixes decide.
- **It follows the navigator, forward only.** A direct-to past the rest of
  a departure, or to an approach's first fix, moves the lesson on to that
  part. Back is the student's.
- **A changed plan is a new lesson.** When the student changes the plan's
  waypoints or procedures (loads an approach, picks another transition),
  the instructor says so and starts the new plan's lesson where the
  aircraft is. The leg being flown is not a change.

The en route part ends when the active leg is on the arrival or the
approach, or at the plan's last waypoint. The plate parts end at their
plate's last fix, as in a lesson.

### Following the flight leg by leg

While "Fly your plan" runs, the page shows the flight's progress
(`progress.go`). It follows the navigator; there is no Next button.

- **Phases of flight**: taxi, takeoff, departure, en route, descent,
  arrival, approach, then landing or the missed approach. Only the phases
  the plan has are shown. The phase comes from the navigator's active leg
  and the aircraft: on the ground below 40 kt is taxi; faster, or less than
  400 ft above the field, is takeoff; descending at 300 ft/min or more for
  20 s in the en route part is the descent. A phase is never left for an
  earlier one, except for the missed approach.
- **Legs**, grouped by the part of the plan they are in. Each shows its
  course, length and what the plate asks at its fix. The active leg shows
  how far along it the aircraft is, and the distance and time to go (from
  the navigator's distance and the ground speed). A leg flown shows the
  altitude at its fix and whether it had corrections. A part flown folds to
  one line.
- **The next fix** with a countdown and its 5Ts: turn, time, twist,
  throttle, talk. Only what the fix asks for is lit:

| T | Lit when |
|---|---|
| Turn | The next leg's course is 15° or more from this one's, with the new course. At the missed approach point it is "if you go around". |
| Time | At the final approach fix of an approach with no descent path. |
| Twist | At the approach's first fix (approach loaded, terminal scale), the final approach fix (approach scale and mode), the missed approach point (start the missed approach). |
| Throttle | The next fix has an altitude the aircraft is 200 ft or more outside, with the rate to make it; a descent path, with its rate at the ground speed; the missed approach altitude. |
| Talk | Starting the approach, "Final", "Going around", the end of the departure. |

**The instructor speaks only at decision points**, so a student flying well
hears little:

- the departure brief before the takeoff, and the approach brief about
  150 s before the approach (final approach fix, minimum, missed approach);
- the top of descent, a minute before a 3° path down to the first altitude
  of the arrival or the approach, or at once when past it;
- "*fix* coming up" about 75 s before a fix, once, with the lit Ts. A fix
  with nothing lit gets no prompt;
- "*fix* at 3520 ft. Good." at a fix crossed within its altitudes. A fix
  crossed outside them is the monitor's finding, said once.

The 5Ts and the briefs use only the plan, the plates and the aircraft. The
calls are general ("Final, RNAV 36"): the plan has no ATC units. The rates
are worked out from the ground speed, not from the aircraft's performance.

### Two checks a lesson can use too

| Field | Check |
|---|---|
| `follow_plan` | The track is the navigator's active leg, whatever the plan is. Not on the ground (below 30 kt) and not in OBS mode. A direct-to with no start the navigator gave is not checked. With no `until` the step ends as the en route part above. A step with `follow_plan` sets no `plate`, `to` or `hdg_deg`. |
| `hold_level` | Once the aircraft has been level (under 300 ft/min) for 20 s, that altitude rounded to 100 ft is its level. More than the altitude tolerance off it for 5 s while level is a finding. Climbing or descending at 300 ft/min or more for 5 s leaves the level, and the next level-off is the new one. Not on the ground. A step with `hold_level` sets no `alt_ft` or `path`. |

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

## Rules it keeps

- **The coach only reads the bus.** Position, air data, attitude, COM 1,
  the transponder and the flight plans in the cockpit. It sends no command.
- **The rest of the panel writes through the sim panel**: `SIM_POSITION`,
  `SIM_PAUSE` and `SIM_FAILURE`, and `FAIL` to the panel that is to fail.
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
| `instructor.go` | The panel: the bus, the commands, and what the screen shows. |
| `screen.go` | The header, the tabs, the footer, and touch, mouse, wheel and keys. |
| `fly.go` | The Fly page. |
| `place.go`, `position.go` | The Position page: where the aircraft goes, and its drawing. |
| `failpage.go`, `armed.go` | The Failures page, and the failures that wait. |
| `lessons.go`, `debrief.go`, `graph.go` | The Lessons and Debrief pages. |
| `voice*.go` | The voice. |
| `coach/coach.go` | Reads the bus once a second, keeps the feed, and runs the lessons. |
| `coach/lesson.go` | The lesson format, its checks, and loading. |
| `coach/plan.go` | "Fly your plan": a lesson made from the navigator's flight plan, and where on it the aircraft is. |
| `coach/progress.go` | The flight leg by leg: phases, legs, the next fix's 5Ts, the briefs and prompts. |
| `coach/lessons/*.json` | The built-in lessons, embedded in the binary. |
| `coach/monitor.go` | The checks: steps, findings and when each is said. No bus, no clock of its own, so the tests fly it second by second. |
| `coach/plate.go` | Plates: finding a procedure in an airport's data, and following the aircraft along it. |
| `coach/debrief.go` | The score of each step and the debrief. |
| `coach/profile.go` | The record of each plate flown, for the debrief's graphs. |

## Lessons

A lesson is a JSON file in the `fshub/lessons` folder of your user
configuration folder. "Open the lessons folder" on the Lessons page opens
it. A file put there, or changed there, appears on the page by itself. A
lesson with the id of a built-in lesson replaces it. "Save a copy" puts a
built-in lesson in the folder, to start from.

A file with a mistake is not used, and the page says what is wrong. A field
fshub does not know is said too, because a misspelt check is never made;
the rest of that lesson is used. A lesson's id is letters, digits, `-` and
`_`. The files are on this host only.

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
| `max_alt_ft` | Not above it for more than 5 s. No tolerance: it is a limit. |
| `path` | The vertical path along the leg to `to`; see below. More than `path_ft` (100 ft) above or below it for 5 s is a finding, with the altitude the aircraft should be at. Not with `alt_ft`. |
| `hdg_deg` | An assigned magnetic heading, 1 to 360. The student has 90 s to turn onto it; then more than `hdg_deg` of the tolerances (5°) off it for 10 s is a finding, with the way to turn. |
| `limits` | `ias_min_kt`, `ias_max_kt`, `bank_max_deg`, `sink_max_fpm`: exceeded for 3 s is a finding. Too slow and sinking too fast are urgent. The minimum speed is not checked below 30 kt (on the ground). |
| `qnh_hpa` | The altimeter setting, within 1 hPa, after the settle time. |

`limits` and `qnh_hpa` can also be set on the lesson, for the whole flight.
A step's `limits` replace the fields they set.

### Plates

A lesson names the plates it is flown on: approaches, departures (SIDs) and
arrivals (STARs). A step on a plate is held to the plate's track and
altitudes, so the lesson's author does not copy them from the chart:

```json
"plates": {
  "rnp35": {"airport": "YBTH", "kind": "approach", "name": "RNAV 35", "transition": "BTHSG"}
},
...
{"id": "approach", "title": "RNP runway 35", "plate": "rnp35", "min_alt_ft": 2890}
```

- `kind` is `approach`, `departure` or `arrival`. `name` is the procedure
  as a navigator lists it, or its ident; case and spaces do not matter.
  `transition` is the approach's IAF (none: the final segments only, as
  with vectors) or the en route transition; `runway` is the runway
  transition of a departure or an arrival (`RW29C`).
- **The plate comes from the gateway.** The panel asks the sim panel for
  the airport (`PROC_FETCH`, `navbus.ProcDB`), which answers from the
  gateway's navigation cache whatever the simulator, so the instructor on
  any host has the plates the navigators fly. A CIFP loaded on this host
  stands in when the gateway has none. The plate is kept in memory only.
- When a lesson starts, the instructor says which plates to have out and
  the panel fetches them. If the gateway lacks one, the instructor says so
  once, with the names the airport does have, and the rest of the step is
  still checked. The page shows the plate's fixes, their altitudes and the
  one the aircraft is flying to.

While a step on a plate is current the monitor follows the aircraft from
fix to fix and checks:

| Check | Rule |
|---|---|
| Track | The leg to the next fix: `track_nm` of the step, else 0.3 NM after the final approach fix and the lesson's tolerance before it. Near a fix the aircraft is on track when it is on either leg of the turn. Arcs, holds, heading legs and direct-to legs are not checked. |
| Altitude ahead | Approaches and arrivals: not below the altitude of the next fix that has one, less the altitude tolerance, until that fix is passed. Urgent. |
| Altitude at a fix | As each fix is passed: outside its "at", "at or above", "at or below" or window by more than the tolerance is said once ("You crossed XMPFF at 2250 ft. The plate has it at or above 2400 ft.") and counted in the debrief. A departure's "at or above" is not checked: it is climbing. |
| Descent path | Where the plate has a descent angle into a fix (the final approach), the path at that angle to the fix's altitude, as `path` below. |

A step on a plate sets no `from`, `to` or `path`. It may set `alt_ft`
("climb via the SID to 3000"), `limits`, and `min_alt_ft`: **the minimum
(MDA or DA) is not in the navigation data**, so the lesson gives it.
`plate_from` and `plate_to` limit the step to part of the plate. With no
`until` the step ends when the aircraft passes the plate's last fix; an
approach's last fix is its missed approach point.

### An approach without a plate

Where the navigation data has no plate, an approach is steps like any
other: one for each segment. A segment gets
its track (`from`, `to`, and a tighter `track_nm`), its minimum
(`min_alt_ft`: the segment's minimum altitude, or the MDA) and its `path`:

```json
{
  "id": "final", "title": "Final approach",
  "from": "FAF", "to": "RW35", "track_nm": 0.3, "min_alt_ft": 2890,
  "path": {"angle_deg": 3, "to_alt_ft": 2490, "from_alt_ft": 4500},
  "limits": {"ias_min_kt": 70, "ias_max_kt": 100, "sink_max_fpm": 1000},
  "until": {"within_nm": 1, "of": "RW35"}
}
```

- With `angle_deg` the path rises from `to_alt_ft` at `to` at that angle.
  `from_alt_ft` caps it: the aircraft flies level there until the path
  comes down to it.
- Without `angle_deg` the path is a straight line from `from_alt_ft` at
  `from` to `to_alt_ft` at `to` (a descent between two fixes).

The altitudes come from the chart, which the lesson's author reads; fshub
has none of them. For a segment with only a "not below" altitude use
`min_alt_ft` alone, and for an "at or below", `max_alt_ft`.

`until` ends the step when every field it sets holds: `alt_above`,
`alt_below`, `ias_above`, `ias_below`, `within_nm` or `beyond_nm` with `of`, `reached`
(within 1 NM), `com`, `squawk`, `plan_has` (a flight plan has these
waypoints in order). With no `until` the student presses Next. Next always
works, so a step whose condition can't be known (a waypoint with no
position) is never a dead end.

`calls` are by `you`, `atc` or `instructor`. `{callsign}`, `{squawk}` and
`{f.key}` (a frequency) are filled in.

A finding that stays is said again every `repeat_sec` (30 s). When the
student corrects an altitude, path, track, heading or speed finding, the
instructor says so.

## The debrief

The monitor keeps, for each step, the time flown, the time with a finding
in effect, how many times each kind of finding was raised, and the worst
deviation from the level, the path and the track. The score is the per
cent of the time, in the steps that check something, with no finding in
effect. A briefing or a set-up step does not count.

The Debrief page shows it while the lesson runs and after it ends or is
stopped, until the next lesson starts. "Save the debrief" writes it as JSON
to the `fshub/debriefs` folder of your user configuration folder; the
instructor's closing line says the score and what to work on.

### Profiles

The Debrief page draws each plate flown in one of three ways:

- **Plan view**: the plate's legs and fixes, with the
  track flown over them.
- **Cross-track**: the distance from the plate's track
  against the distance to the plate's last fix, with the track tolerance
  as a band.
- **Vertical**: the altitude against the same distance, with the
  plate's altitudes at each fix, the descent path and its tolerance, and
  the altitude not to go below (the plate's, or the lesson's minimum).

Where the aircraft was outside a tolerance, the line is drawn thick in
amber, and in red where it was below a minimum. Each finding the instructor
raised is a numbered mark at the point it was first said, and the list under
the graph gives its words. The monitor decides all of this
(`profile.go`): each second on a plate it records where the aircraft was,
the tolerances there, what was past them, and the findings in effect. The
page only draws the record.

Steps on one plate (the initial segments, then the final) make one profile
of the whole plate. A step on the plate begun again starts a new line.
A leg that is not straight (an arc, a hold, a heading leg) is drawn as a
dashed straight line, and distances along it are the straight line's.

A profile holds the simulator's fixes, so it stays in memory: it is on the
page, not in the saved debrief.

## The example lesson

`coach/lessons/ysbk-ybth-rnp35.json` is an example of a scripted lesson to start
from, and is not finished. Bankstown to Bathurst on the MECKO ONE
departure, NOLEM transition, direct KADOM; airwork on the RNP runway 35
approach; return to Bankstown via RNP Z. Not in the lesson yet:

- the frequencies of Bankstown Ground and Tower and the Bathurst CTAF;
- the approach's minimum;
- the return leg and the RNP Z approach (placeholder parts).

The climb is flown on the plate `YSBK` `MECKO1`, `NOLEM` transition, from
lift-off to 4000 ft. Once the aircraft is with Melbourne Centre, the
instructor asks for 6000 ft for the terrain on the way to Bathurst, and the
level is held there to the Bathurst airwork. It names no runway transition, so the legs from the
runway to the departure's common route are not checked. The approach is
flown on the plate `YBTH` `RNAV 35`, `BTHSG` transition.
Those names and the waypoint names are as the student gave them and need
checking against the simulator's data: if the gateway has a plate under
another name, the instructor says so and lists the names it has. A name the navigation data and the flight plan lack shows as
"Not found" on the page, and the track to it is not checked.

## Not done yet

- Stage 2: findings spoken by a voice model. Stage 3: the student's calls
  heard and graded, ATC answering with variations. Until then the
  panel shows the calls and speaks with the computer's voice.
- The debrief is kept in memory: save it from the page before the next
  lesson starts or fshub stops. The profile graphs can't be saved.
- Profiles are drawn for plates only. An approach written as steps with
  `from`, `to` and `path` has no graph.
- Altitude is the indicated altitude, so a path is checked on the
  altimeter as the student has set it. The QNH check is against the
  lesson's number, not the simulator's weather.
- The descent path is checked by distance to its end, not along a curved
  leg. Holds, procedure turns, arcs and the missed approach are not
  checked: the student presses Next.
- A plate is the navigation data's procedure, not the chart: it has no
  minima, no notes and no circling area. Its name must match the data
  (the instructor lists the names when it does not).
- The speed limits do not know the flap or gear position.
- The intercept heading does not allow for wind.
- Lessons are not sent to other hosts: each host has its own.
- Fly your plan: a changed plan starts a new lesson, so the debrief covers
  only the flight since the last change. The minimum is checked down to
  the missed approach point, so a visual descent below it to a runway
  threshold MAP is a finding. With two GPS systems on different plans, the
  instructor follows whichever navigator sent its plan last.

## Tests

In `coach/`: `monitor_test.go` and `limits_test.go` fly the monitor on
fictional points; `plate_test.go` and `profile_test.go` fly it on a
fictional plate; `plan_test.go` covers the plan lesson, the active leg and
`hold_level`; `progress_test.go` flies a plan for the phases, the legs, the
5Ts and when the instructor speaks. `lesson_test.go` covers the format, the
user's folder, the copies and the saved debrief.

`instructor_test.go` works the screen by touch against the demo aircraft on
the in-process bus: moves, refusals, failures now and at an altitude, and
pause. It also draws every page. `FSHUB_SCREENSHOTS` set to a folder saves
the pictures.

`panels/all/coach_test.go` runs the coach against the demo aircraft, with a
GTN supplying the flight plan, for a lesson and for "Fly your plan" (a
direct-to, then an approach loaded in flight).
