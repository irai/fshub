# Check record: Along Track waypoints and user holds in the nav engine (2026-12-29)

The engine side of gtn/checks/2026-12-29-along-track-and-holds.md, shared by
every navigator.

## Sources

- *GTN 625/635/650 Pilot's Guide*, 190-01004-03 Rev. P: 4.2.1.4, 4.2.3, 5.8
  and 8.8.
- The GTN 6.72 trainer in demo mode, with one hold flown (teardrop entry).

## Evidence

`gns/nav/userleg_test.go`, `gns/nav/directhold_test.go` and the existing hold
tests in `gns/nav`. The demo run is in the GTN record.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| An ATK waypoint keeps its place when the plan changes; 1 to 200 NM, not past the next waypoint | PG 4.2.1.4; trainer | userleg_test.go |
| A hold follows its waypoint; SUSP until the pilot leaves it | PG 4.2.3; trainer | userleg_test.go |
| Leaving a hold at the next pass of the fix, and taking that back | Trainer | userleg_test.go |
| Direct-To with a hold, on and off the plan | PG 5.8; trainer | TestDirectHoldOnPlan, TestDirectHoldOffPlan |
| Partner units follow both, and the hold being flown | Ours (crossfill) | TestDirectHoldOffPlan, userleg_test.go |

## How the other units show them

- **GNS 530W.** The ATK waypoint is a row like any other, and a map symbol.
  A hold is a row with "hold" for its DTK. The map draws the racetrack.
- **G1000.** A hold's row has HOLD for its DTK.
- **Maps of the Garmin flight displays.** They draw the racetrack from the
  shared plan, for one speed whatever the aircraft flies.
- **GNS and G1000 catalogs.** They leave both out of a stored plan, as neither
  unit can edit them.
- **Coach.** It does not hold the student to a straight leg in a hold.

## The simulator's own autopilot

The gateway writes one cross-track to the simulator's GPS. The simulator uses
it for its HSI needle and its autopilot (MSFS: `GPS WP CROSS TRK`). It was the
CDI's, which stays on the inbound course, so an autopilot in NAV mode left the
hold on the outbound side.

It is now the racetrack's, with the track error to match, while the steering
follows a path of its own: in a hold, a procedure turn, and the turn onto a
direct-to (`gns/link` `Output`). Tests: TestOutputInHold, and
TestNAVFliesAHold, which flies direct, teardrop and parallel entries for 20
minutes each and stays within 0.4 NM of the racetrack. Without the change the
same test drifts 15 to 25 NM away.

- The simulator's own HSI needle shows the racetrack in a hold, not the
  inbound course. The fshub displays that read the navigator keep the inbound
  course, as the guide says.
- It needs a simulator and aircraft that take the GPS output (AP COUPLING
  Auto finds out). An MSFS aircraft that ignores it, and X-Plane, get the
  course only, so their autopilots do not fly the hold. The GFC 600 and
  System 50 do.
- Not tried in MSFS. It takes no desired track in some aircraft
  (2026-11-22-sim-output.md), so how its autopilot turns there is not known.

## Differences and not done

- The GNS and G1000 have neither function in their guides, so how a real one
  shows a partner's is not known. The above is ours.
- The changes to the G1000 rows, the flight displays' maps and the coach have
  no test of their own.
