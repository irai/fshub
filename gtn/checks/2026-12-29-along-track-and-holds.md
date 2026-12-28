# Check record: Along Track waypoints and Hold at Waypoint (2026-12-29)

The GTN 625 and 635 now have Along Track (ATK) waypoints and holds at a
waypoint. The GNC 355 has the holds. Its guide has no Along Track. The GNS
530W and the G1000 cannot make either, but they fly and show those of a
partner unit (gns/checks/2026-12-29-user-holds.md).

## Sources

- *GTN 625/635/650 Pilot's Guide*, 190-01004-03 Rev. P: 4.2.1.4 Along Track,
  4.2.3 Hold at Waypoint, 5.8 Direct-To with a hold, 8.8 how holds are drawn,
  and the message HOLD EXPIRED.
- *GNC 355 Pilot's Guide*, 190-02488-01 Rev. C: 3-43 Flight Plan Waypoint
  Options, 3-54 Direct-To with a hold.
- The GTN 6.72 trainer set to the GTN 635, driven by mouse input and captured
  with PrintWindow. Each GTN page below was opened, and one hold was flown in
  demo mode with a teardrop entry.

What the trainer showed:

- **Along Track Offset** is a number keypad with a Mode key: After or Before.
  - At the last waypoint Mode is fixed at Before and the entry starts at -1 NM.
    At the first it is fixed at After, starting at 1 NM. Between two legs it is
    live and starts at 0 NM.
  - Typing fills with zeros on the left: "-020".
  - An offset past the next waypoint gives INVALID ENTRY, "Value must be
    between 1 and 80", or "between -80 and 78" between two legs. OK keeps the
    entry.
  - 0 NM, or an offset that is there already, gives "Could not create ATK
    WPT".
- **An ATK waypoint's row** reads "NPBR -14" and "14.0 NM Before NPBR", with
  no symbol. In its options Along Track, Waypoint Info and Load Airway are
  grey. On the map it is an orange square with a dot.
- **Along Track is grey on the fixes of an approach.** Hold at WPT is not.
- **Hold At Waypoint** has Course, Direction, Turn, Leg Type, Leg Time or Leg
  Distance, EFC and Preview, and the text "Hold SW of YSCN". The defaults are
  the course the waypoint is reached on, inbound, right turns, one minute
  (4.0 NM by distance) and an EFC time in 30 minutes.
- **A hold is a row of its own**, indented under its waypoint and joined to it
  by a line. It reads "Hold 01:00", and shows the elapsed time while holding.
  At an ATK waypoint the waypoint's name stands for "Hold". Its distance is
  once round the hold.
- **Hold Options** opens from that row: Activate Hold, Insert After, Edit
  Hold, Exit Hold (grey unless holding) and Remove.
- **In the hold** SUSP shows in magenta. The strip shows the time, the hold's
  symbol and the waypoint. OBS becomes UNSUSP, on the Map page too. Pressing it
  leaves the hold at the next pass of the fix. It then reads SUSP, which takes
  that back.
- **Direct-To** has a Hold key. For a waypoint of the plan the hold goes into
  the plan. For any other the plan does not change.
- Invert asks first, and drops ATK waypoints and holds. Store keeps them.

## Evidence

- `gtn/unit/userleg_test.go`, with a screenshot of each page compared with
  the trainer's by eye.
- The demo aircraft in fshub with a GTN 635, a GNC 355, a GNS 530W and a
  G1000 MFD: YSBK, YSCN -5, YSCN with a hold. The plan, the ATK waypoint and
  the hold came to the other navigators by crossfill. The aircraft was in the
  hold, UNSUSP and SUSP worked from the Map page, and all units followed.
- The GFC 600 joined the hold from outside it, flew the far turn and came back
  to the fix, 0.16 NM from the inbound course.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| Along Track keypad: Mode, first value, zeros while typing | Trainer | TestAlongTrack, TestAlongTrackMode |
| INVALID ENTRY and "Could not create ATK WPT"; the entry stays | Trainer | TestAlongTrackErrors |
| ATK row, options, Remove question | Trainer; PG 4.2.1.4 | TestAlongTrack |
| Hold At Waypoint: defaults, keys, keypads, Preview, Load Hold | Trainer; PG 4.2.3 | TestHoldAtWaypointPage |
| Edit Hold; Insert After grey at a waypoint with a hold | Trainer | TestHoldAtWaypointPage |
| Hold Options window, its questions | Trainer | TestHoldOptions |
| SUSP, UNSUSP and SUSP keys, leaving the hold at the fix | Trainer | TestHoldFlown |
| HOLD EXPIRED once when the EFC time passes | PG messages | TestHoldFlown |
| Direct-To with a hold, on and off the plan | Trainer; PG 5.8 | TestDirectToHold |
| A stored plan keeps ATK waypoints and holds | Trainer | TestCatalogUserLegs |
| GNC 355: Hold at WPT, Edit Hold | GNC guide 3-43 | TestGNCHold |

## Differences and not done

- **GNC 355 layouts are ours.** No GNC trainer was looked at. The hold pages
  are the GTN's, made to fit the shorter screen. A hold's row opens the
  waypoint options, with Exit Hold in place of Load PROC.
- **GNC number keypad.** Its second row of digits was below the screen. It now
  fits, for every page that uses it.
- **Parallel and direct entries** were not seen on the trainer. The parallel
  entry follows the guide's drawing.
- **ATK on arrivals and departures** was not tried on the trainer. Ours is grey
  there, as on an approach.
- **VNAV Options > Along Track** is from the guide only, and has no test.
- **A simulator's own autopilot** gets the CDI's cross-track, which stays on
  the inbound course in a hold. The demo aircraft's NAV mode did not fly the
  outbound side for that reason. This was so for procedure holds before. The
  GFC 600 and System 50 get the cross-track from the racetrack.
- Not tried with MSFS or X-Plane.
