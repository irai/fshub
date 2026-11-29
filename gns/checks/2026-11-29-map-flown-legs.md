# Check record: legs already flown on the maps (2026-11-29)

Applies to the GNS and GTN maps (shared `gns/nav` engine) and the GDU 1210
map.

## Sources

- Report: the maps fill with previous lines as a flight goes on.
- Garmin pilot's guide 190-03123-01 Rev B, "Flight Plan Navigation
  Indications": "Active and upcoming flight plan legs are displayed on
  maps and in the Active Flight Plan."
- Trainer: not run for this.

## What was wrong

Every map drew every leg of the plan from its first waypoint, whatever had
been flown. Seen on the GTN map after flying two legs of a four-waypoint
plan and then two Direct-Tos: the magenta direct-to course with two white
lines beside it, one a leg flown ten minutes earlier and one the leg the
direct-to had replaced. Nothing was ever taken off, so a flight with a
departure, an approach and a missed approach ended with all of it on the
screen.

## What changed

The maps draw the active and upcoming legs only (`nav.Engine.DrawFrom`):

- flying the plan: the active leg and the legs after it;
- direct to a waypoint of the plan: the direct-to course, and the plan's
  legs after that waypoint;
- direct to a waypoint off the plan, or nothing active: every leg of the
  plan, as none of it is behind the aircraft.

The GDU 1210 does the same from the navigator's leg list, and leaves out
the labels of waypoints behind the legs it draws.

## Evidence

- `go test ./gns/nav -run TestDrawFrom`; all packages pass.
- Looked at on the GTN map (rendered from a flown scenario, before and
  after): after the second Direct-To, the two stale white lines are gone
  and the one upcoming leg remains.
- Not looked at on the GNS map or the GDU 1210, which use the same rule.

| Behaviour | Source | Test |
|---|---|---|
| Legs already flown are not drawn | Garmin PG | `TestDrawFrom` |
| Direct to a plan waypoint: the legs to it are not drawn | Garmin PG (the direct-to course is the active leg) | `TestDrawFrom` |
| Direct off the plan: the plan is still drawn | fshub | `TestDrawFrom` |

## Differs or not done

- The quoted guide is for a newer Garmin system than the GNS 530W. The
  530W trainer has not been watched to see whether it keeps flown legs.
- The direct-to course is still drawn from where it started, so the part
  already flown stays until the waypoint is reached.
- The flight plan page still lists the flown waypoints, with blank
  fields, as the trainer does.
- The older `panels/gdu` display draws no route, so it is unchanged.
