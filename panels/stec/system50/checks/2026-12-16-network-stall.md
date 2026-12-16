# Check record: autopilots through a network stall (2026-12-16)

For the GFC 600 and the S-TEC System 50, which share the servos.

## Sources

- No guide covers this: a real unit has no network between the computer and
  the servos. The rule is fshub's own.
- Seen live: an S-TEC on a Raspberry Pi 4 on Wi-Fi, with the gateway on a
  wired PC. The Pi lost the gateway now and then and the autopilot did not
  stay engaged. From the PC, 10 to 15% of pings to the Pi were lost, replies
  took up to 789 ms, and 5 web requests in 100 s had no answer for 3 s. The
  router lost none.

## Evidence

- `TestAutopilotRidesOutANetworkStall` (`panels/all`), with the real timers:
  three stalls of 1.5 s, both ways, 5 s apart. It fails for both autopilots
  without the change.
- `TestWiFiHostKeepsUnicastToGateway`, `TestAnyDatagramKeepsThePeer` (`bus`).

## What matches

| Behaviour | Source | Test |
|---|---|---|
| The autopilot stays engaged through a 1.5 s stall | fshub's own | `TestAutopilotRidesOutANetworkStall` |
| The servos let go when SERVO_CMD is 2 s old | fshub's own | `TestAutopilotRidesOutANetworkStall` |
| A fault the servos report disconnects at once | AFMS 4-1; GFC 600 PG 2.1 | `TestServoFaultDisconnects`, `gfc600` tests |

## Not done

- Not tried on the Pi yet. A stall of more than about 2 s still disconnects
  the autopilot, on purpose.
- Wi-Fi power saving on the Pi is the likely cause, not confirmed.
