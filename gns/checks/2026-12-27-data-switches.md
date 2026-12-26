# Check record: units with data turned off (2026-12-27)

## Sources

- fshub's own design: `docs/network-architecture.md`, "Data services". The
  real units have no such switches, so there is no guide section for them.
- The trainer was not used.

## Evidence

- Tests in `panels/all/data_test.go`, `gns/navdb/switch_test.go`,
  `panels/cockpit/data_test.go`, `app/data_test.go` and
  `app/sysui/settings_test.go`.
- The app with two hosts, the demo aircraft, a GTN 625, a G1000 PFD and a
  GI 275 on the in-process bus. The Data page was looked at with everything
  on, and with airports, terrain and the X-Plane fixes off.

## What was checked

| Behaviour | Source | Test |
|---|---|---|
| Every panel with a screen starts, draws and takes touches with each kind of data off, and with all off | design | `TestPanelsWithoutData` |
| Data goes and comes back while the panels run | design | `TestPanelsWithoutData`, `TestDataIsTheCockpits` |
| With airports off there are none, not the built-in sample | design | `TestSetAllow` |
| Turning a source off shows the same airport from another source | design | `TestDataSourceUncoversAnother` |
| User waypoints stay | design | `TestSetAllow`, `TestReplace` |
| Procedures fall back to the next source that is on | design | `TestProcDBSwitch` |
| No traffic source while traffic is off | design | `TestTrafficOff` |
| The gateway's airspace goes from the other hosts, and comes back | design | `TestGatewayAirspaceOff` |
| A file that can't be read is a fault on the page, and the panels start | design | `TestDataFaults`, `TestDataPageSays` |

## Not done

- Not tried with MSFS or X-Plane running, nor on two computers.
- What each unit writes on its pages while a kind of data is off was not
  checked page by page.