# Check record: STB is a standby (2026-12-22)

## Sources

- User report, X-Plane 12: the autopilot was engaged with none switched on.
  The user asked that the S-TEC's standby not move the ailerons, and that
  the autopilot always start off.
- Seen through the gateway's MCP endpoint: the simulator's autopilot was
  off, this panel was on in STB, and it held the servos' roll axis.
- S-TEC System Forty / Fifty Pilot's Operating Handbook, 3.1.1: STB holds
  the wings level, or flies the turn knob's turn. This panel did that. The
  user asked for a standby instead, so this is a deliberate difference.

## Evidence

- `go test ./panels/stec/system50 ./panels/all`: the S-TEC and stall tests
  pass.
- Not yet checked in X-Plane.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| Off at start; only ON/OFF switches it on, in STB | user request; POH 1.4.1 | `TestEngageNeedsRDY` |
| STB engages no servo, whatever the knob, and the panel stays on | user request | `TestStandbyDrivesNothing`, `panels/all/stec_test.go` |
| Displays show no autopilot in STB | user request | `TestEngageNeedsRDY` |
| A mode chosen from STB takes the roll axis from the bank the aircraft has | smooth engagement | `TestStandbyDrivesNothing` |
| ALT needs a mode other than STB, and STB cancels it | user request | `TestStandbyDrivesNothing` |

## Differs or not done

- The turn knob commands nothing. In the handbook it flies a turn in STB
  (POH 3.1.1).
- What switched the panel on in the reported flight was not found.
