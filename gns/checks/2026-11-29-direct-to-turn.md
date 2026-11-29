# Check record: the turn onto a direct-to course (2026-11-29)

Applies to the GNS and the GTN family (shared `gns/nav` engine).

## Sources

- Two live flights. With Direct-To pressed while flying away from the
  waypoint, the aircraft rolled out beside the course:
  - MSFS, `docs/checks/2026-11-26-msfs-r7.md`: Direct-To YSBK from abeam
    YSCN, 1.2 NM right of course after the turn;
  - X-Plane, `docs/checks/2026-11-27-xplane.md`: "the turn back ran out to
    1.25 NM".
- 500W pilot's guide, Direct-To: the course is from the present position
  to the waypoint. It says nothing about the turn onto it.
- 500W quick reference, holds and procedure turns: course guidance on the
  inbound course only, with guidance through the turn "via roll
  steering-equipped autopilots". The same split is used here: the CDI on
  the course, roll steering round the turn.
- Trainer: not watched for this. Whether the real units draw the course
  from the end of the turn is not known.

## What was wrong

The course ran from the aircraft's position when Direct-To was pressed. An
aircraft tracking away has to turn first, on a radius, and ends the turn
beside that course: by two radii after a reversal, which is 1.2 NM at
120 kt and standard rate. Nothing in the navigation was at fault after
that; the course was not flyable from the start.

## What changed

When Direct-To is pressed at 30 kt or more with the waypoint 15° or more
off the track:

- the turn is an arc from the present position along the present track,
  the short way round, at the hold's radius (standard rate or 25° of bank,
  whichever is wider);
- the course is the tangent from that arc to the waypoint, and starts
  where the arc ends;
- roll steering (`SteerMag`, `SteerXTKNM`) follows the arc, then the
  course;
- the CDI, cross-track and desired track show the course throughout;
- the maps draw the arc with the other turn arcs.

No arc when the change of track is under 15°, the aircraft is slower than
30 kt, the waypoint is inside the turn, or the pilot selected a course
(the Direct-To CRS field). The arc is dropped after four minutes, or when
the aircraft is more than a radius and half a mile off it.

## Evidence

- `go test ./gns/nav -run "DirectTo|DirectTurn"`.
- `gns`, `gtn`, `panels` and `cmd` tests pass unchanged.
- Not flown in MSFS or X-Plane with this build, and not looked at on the
  unit's map.

| Behaviour | Source | Test |
|---|---|---|
| After a direct-to 45° to 180° off the track, at 90, 120 and 180 kt, a coupled aircraft rolls out within 0.05 NM of the course and passes within 0.05 NM of the waypoint | fshub | `TestDirectToCourseReversal` |
| The same reversal with the course from the present position rolls out about 1.2 NM off | live flights | `TestDirectToCourseReversal` (last case) |
| The arc leaves along the track, meets the course at a tangent, turns the short way | geometry | `TestDirectTurnGeometry` |
| No arc for a small change of track, a slow aircraft or a waypoint inside the turn | fshub | `TestDirectTurnGeometry` |
| CDI and DTK on the course during the turn; roll steering on the arc; the arc on the map | QR (holds: the same split) | `TestDirectTurnKeepsTheCDIOnTheCourse` |
| A selected course has no arc | PG Direct-To (CRS) | `TestDirectTurnKeepsTheCDIOnTheCourse` |

## Differs or not done

- This is fshub's own behaviour, not one read from the guide or seen on
  the trainer. Watch the trainer: press Direct-To while flying away, and
  note where the course line starts and what the CDI shows in the turn.
- The desired track for a direct-to pressed in a turn is now a few degrees
  from the bearing at that moment, because the course starts at the end of
  the turn.
- During the turn the CDI is off scale on the side of the course. An
  autopilot that follows the CDI and not roll steering intercepts the
  course as it would any other; it gains only that the course is one it
  can reach without overshooting twice.
- A partner navigator gets the course (crossfill carries where it starts)
  but not the arc. Only the navigator the Direct-To was pressed on steers
  round the turn.
- A simulator's own autopilot may turn wider or tighter than standard
  rate. The steering closes the difference; the roll-out is then not
  exact.
