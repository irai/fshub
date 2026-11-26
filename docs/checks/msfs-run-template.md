# Check record: MSFS run, phase <R0..R7> (<YYYY-MM-DD>)

Copy this file to `docs/checks/YYYY-MM-DD-msfs-<phase>.md` for each run.
The scenario and the pass rule are in `docs/network-architecture.md`,
"Testing with MSFS".

## Sources

- Simulator: MSFS <2020 / 2024>, version <...>
- Aircraft: <title>
- fshub commit: <hash>
- Hosts: <FS host, other instances, Pi if any>

## Evidence

- `go test -tags integration -count=1 ./msfs/ ./panels/sim/`: <pass / output>
- Flight scenario: <done / steps skipped>

## Load

| Measure | Parked | Cruise |
|---|---|---|
| Simulator frame rate, fshub off | | |
| Simulator frame rate, fshub on | | |
| SimConnect messages/s received (gateway page, "Simulator link") | | |
| SimConnect messages/s sent | | |
| Bus datagrams/s and KB/s (`fshub bus dump`) | | |
| fshub CPU on the FS host | | |
| fshub CPU and memory on each other host | | |

Busiest data groups (updates/s): <...>

## Scenario

| Step | Result | Notes |
|---|---|---|
| Parked: radios, transponder, lights, avionics switch read back | | |
| Flight plan on GTN#1; AP in NAV follows it | | |
| Direct-to, then approach to minimums on AP | | |
| Fast heading bug and altitude select spin | | |
| COM 1 tuning | | |
| Restart the second instance in flight | | |
| Restart the gateway instance in flight | | |
| Pause, time change, move on the map: panels follow | | |

## Differs or not done

- <...>
