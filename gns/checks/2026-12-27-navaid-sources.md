# Check record: navaids from the simulator and X-Plane (2026-12-27)

## Sources

- `SimConnect.h` of the MSFS 2024 SDK: `SIMCONNECT_DATA_FACILITY_VOR` and
  `SIMCONNECT_DATA_FACILITY_NDB`, their packing, and the
  `SIMCONNECT_RECV_ID_VOR_LIST_HAS_...` flags.
- X-Plane's `earth_nav.dat` (format 1200, data cycle 2406) as installed on
  the development machine, read there and not copied.
- fshub's own design for the order of the sources. The trainer was not used.

## Evidence

- Tests in `gns/navdb/navaids_test.go`, `panels/all/data_test.go`,
  `panels/all/simlists_test.go`, `panels/all/navcache_test.go`,
  `simconnect/airportlist_test.go` and `msfs/navaids_test.go`. The
  `earth_nav.dat` in `gns/navdb/testdata` is made up.
- A run on the real files: 8,146 navaids from X-Plane alone, each with a
  name. With OurAirports, 13,207 navaids and no station twice within 5 NM.
- The Data page was looked at with two hosts on the in-process bus.

## What was checked

| Behaviour | Source | Test |
|---|---|---|
| Decodes the simulator's VOR and NDB lists, for both ident lengths | SDK | `TestToRecvNavaidLists` |
| ILS localizers in the simulator's VOR list are left out | SDK | `TestVORType` |
| Every panel with a database gets the navaids from the gateway, and skips a type it does not know | design | `TestEveryDataPanelLoadsTheGatewayLists` |
| The gateway serves the list from its cache with no simulator | design | `TestGatewayNavCache` |
| Reads the VORs, NDBs and stand-alone DMEs of `earth_nav.dat`, and no ILS part | X-Plane file | `TestLoadXPlaneNavaids` |
| One waypoint for a station of several sources, in whatever order they load | design | `TestAddNavaids`, `TestAddNavaidsFarApart` |
| Each source can be off, and the next one takes its place | design | `TestNavaidSources` |
| A name does not stay when its source goes off | design | `TestNavaidSources` |

## Not done

- The simulator's lists were not read from a running MSFS 2024. The layout
  is the SDK's.
- The magnetic variation in the simulator's lists is not used: its sign has
  not been checked.