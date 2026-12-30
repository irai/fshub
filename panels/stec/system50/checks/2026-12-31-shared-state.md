# Check record: several autopilots on AP 1 (2026-12-31)

## Sources

- User report: with a System 50 on on the gateway host, one switched on on a
  Linux host did not show the autopilot's status. The user wants all units to
  share AP, HDG, ALT and the rest where possible.
- S-TEC System Forty / Fifty Pilot's Operating Handbook: 1.4.1, 1.4.2 for the
  modes shared. It describes one programmer; several are an fshub addition.

## Evidence

- `go test ./panels/stec/system50 ./panels/all`: the units on separate
  instances of the in-process bus, with the demo aircraft. The joining tests
  failed before the change.
- Not yet run on two real hosts, or with MSFS or X-Plane.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| A System 50 that joins shows STB, or the mode, ALT, GNSS and knob of the first | user report | `TestSTEC50sShareTheirState` |
| A key on any unit works them all | user request | `TestSTEC50sShareTheirState` |
| The next unit flies on when the first is switched off; the first, back, takes the state | user request | `TestSTEC50sShareTheirState` |
| One heading bug and selected altitude | user request | `TestAutopilotsShareTheReferences` |
| A GFC 600 and a System 50 share the modes both have | user request | `TestGFCFollowsTheSTEC50`, `TestSTEC50FollowsTheGFC` |
| A standby that loses its inputs does not disengage | network stall, 2026-12-16 | `TestStandbyDoesNotDisengage` |
| The autopilot switched on flies, never by a key in flight; when it closes, the next flies on | user decision | `TestTheAutopilotSwitchedOnFlies`, `TestTheGFCSwitchedOnFlies` |
| An engagement that turns up late (two parts of a network joining) takes nothing from the one that flies | design | `TestALateEngagementTakesNothing` |
| A Bravo's AP key works the one switched on last, or the first in | user question | `TestBravoWorksTheLastAutopilotOn` |
| Every pair of autopilot types: a standby that loses the network switches nothing off and can take over; one that joins has the state after its unit has gone; after all have gone they start off | invariants 10, 11, 15 | `TestEveryAutopilotShares` |
| The units settle after each key | shared-state rules | `TestSharedAutopilotSettles` |

## Differs or not done

- GFC modes the System 50 lacks (ROL, PIT, LVL, VS, IAS, ALTS, GS, GP, armed
  modes) do not show on it.
- A GFC that takes over from a System 50 also holds the pitch, in PIT, when
  ALT was off. The System 50 leaves the pitch to the pilot.
