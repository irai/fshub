# fshub-bridge (MSFS 2024 WASM module)

A standalone WASM module, loaded from the Community folder, that relays
MSFS 2024's WASM-only **Planned Route API** to fshub over SimConnect client
data:

- the EFB's "Send Route To Avionics" route, and the current EFB route on
  request, go to fshub;
- the EFB's "Sync Route From Avionics" request goes to fshub, which can
  answer it with its own flight plan.

It also runs gauge calculator code (`execute_calculator_code`) for fshub, so
fshub reaches the L-vars, H-events and B-events of complex aircraft: once,
or as watches that send each change.

The wire format is in [../PROTOCOL.md](../PROTOCOL.md). It is versioned and
built to grow (capabilities, unknown records are skipped). The Go side is
`msfs/bridge` (codec and link) plus `msfs/efbroute.go` (SimConnect wiring,
`FS2020.SetEFBRouteHandlers`, `RequestEFBRoute`, `RespondEFBRouteRequest`)
and `msfs/calc.go` (`ExecCalc`, `EvalCalc`, `WatchCalc`, `UnwatchCalc`).

## Layout

| Path | |
|------|-|
| `src/fshub_proto.[ch]` | frames, stop-and-wait link, records. No MSFS dependencies |
| `src/fshub_route.[ch]` | `FsPlannedRoute` ⇄ `ROUTE` records |
| `src/fshub_calc.[ch]` | `CALC_EXEC` and watches, with the evaluator passed in. No MSFS dependencies |
| `src/fshub_bridge.c` | module entry points, SimConnect, Planned Route API and `execute_calculator_code` calls |
| `test/` | native harness and a stub of `MSFS_PlannedRoute.h` (from the SDK docs) used by `go test ./msfs/bridge` with gcc |
| `package/manifest.json` | Community package manifest |
| `build.ps1` | builds `build/fshub-bridge/` with the SDK's clang (`clang-cl` in gcc mode) |

## Install

Users don't install anything. The `fshub` app embeds the built package
(`release/fshub-bridge`, see `wasm.go`) and, at startup on Windows, copies
it into every MSFS 2024 Community folder it finds (`msfs/bridge/install`):

- The Community folder comes from `InstalledPackagesPath` in `UserCfg.opt`,
  for the Microsoft Store and the Steam versions.
- It installs when the package is missing and updates when the installed
  `package_version` is older. Raise `package_version` in
  `package/manifest.json` for every release that changes the bridge.
- `minimum_game_version` is the oldest MSFS 2024 the bridge was run on
  (1.9.24, see "Verified in the sim"). MSFS doesn't load it on an older
  version, and fshub then works without it. Lower it only after a run on
  the older version.
- It only writes the `fshub-bridge` folder, and never replaces one whose
  manifest has another `creator`. The copy is made beside Community, then
  swapped in: MSFS would load a stray copy inside Community.
- MSFS loads Community packages when it starts. If it was running, the
  console and the cockpit page say to restart it. An update fails while
  MSFS holds the old files; the cockpit page says to close MSFS and start
  fshub again.

Until a build is committed to `release/`, fshub installs nothing.

## Build

Needs the MSFS 2024 SDK (WASM component).

```powershell
.\msfs\bridge\wasm\build.ps1 -Sdk "C:\MSFS 2024 SDK"
.\msfs\bridge\wasm\build.ps1 -Install "<your Community folder>"
```

The script also copies the package to `release/fshub-bridge`. Commit that
folder so fshub builds carry it.

The SDK is installed from inside MSFS 2024: Developer Mode, Help, SDK
Installer. Its installer needs the .NET 8 Desktop Runtime
(`winget install Microsoft.DotNet.DesktopRuntime.8`). Visual Studio is not
needed.

The script compiles `src/*.c` as C++ (the SDK headers are C++-friendly) with
the SDK's clang. SDK 1.8.2 ships only `WASM\llvm\bin\clang-cl.exe`, which the
script runs in gcc driver mode. `SimConnect.h` comes from the SDK's
`SimConnect SDK\include`. The script links the compiler runtime from the
sysroot by name, and links without startup files: the WASI `crt1.o` imports
a `main()` the sim can't resolve, and MSFS then does not load the module. It
links `MSFS_WasmVersions.a`, which MSFS 2024 needs to treat the module as a
2024 module, and writes `manifest.json`, `layout.json` and
`modules/fshub_bridge.wasm`. You can also build the three sources with a
Visual Studio "MSFS 2024 WASM Module" project.

## Verified in the sim

Built with SDK 1.8.2 and run in MSFS 2024 (1.9.24) on 2026-11-28, in the
Piper PA28-236 Dakota (calculator code the same day):

- The header is `MSFS/MSFS_PlannedRoute.h`, as assumed.
- MSFS loads the module from the Community folder. fshub logs
  `msfs: fshub bridge connected` with all five capabilities.
- A flight plan built on fshub's GNS 530 went to the EFB with "Sync Route
  From Avionics". "Send Route To Avionics" then loaded it into the Dakota's
  own GNS, and the autopilot's NAV mode flew it.

- Calculator code, from a panel on a second instance on the bus through
  `panels/simcalc` and the gateway's sim panel:

  | Code | Result |
  |---|---|
  | `(A:INDICATED ALTITUDE, feet)`, number | 3014 |
  | `(A:TITLE, string)`, string | `Piper PA28-236 Dakota - Fairings` |
  | `7 (>L:FSHUB_CALCTEST)`, then `42 ...`; read back | 7, then 42 |
  | watch `(L:FSHUB_CALCTEST)` | values 0, 7, 42 |
  | `(>K:TOGGLE_TAXI_LIGHTS)` twice; `(A:LIGHT TAXI, bool)` | 0, 1, 0 |
  | empty code | refused by fshub with an error, nothing sent |
  | `(>H:AS530_CDI_Push)` twice; `(A:GPS DRIVES NAV1, bool)` | 1, 0, 1: the Dakota's GNS 530 CDI went to VLOC and back |

  | `(>B:LIGHTING_LANDING_LIGHTS_Toggle)` twice; `(A:LIGHT LANDING, bool)` and `(B:LIGHTING_LANDING_LIGHTS)` | 0, 1, 0 for both |
  | `1 (>B:LIGHTING_LANDING_LIGHTS_Set)`, then `0 ...` | 1, then 0 |

  B: names belong to each aircraft and often differ from the Asobo
  templates: the Dakota has no `LIGHTING_TAXI_1` or `LIGHTING_LANDING_1`,
  and an unknown name does nothing and reports no error. The sim lists an
  aircraft's names with `SimConnect_EnumerateInputEvents` (205 for the
  Dakota).

Not yet checked: whether
SimConnect coalesces two `SetClientData` calls in one frame (the
stop-and-wait resend recovers after 500 ms if it does).

Watch the bridge's log lines (`[fshub-bridge] ...`) in the MSFS developer
mode console, and fshub's `msfs: fshub bridge connected` log line (`fshub -l
info`).

## Known simulator behaviour

- Facility legs (`FsEnrouteLegType_Normal`) carry the fix ICAO only. Their
  lat/lon are not meaningful (MSFS dev support: by design), so the bridge
  doesn't send them. Resolve fixes through the Facilities API (`gns/simnav`).
- Both EFB buttons are pressed by the player. The API has no unsolicited
  avionics → EFB push.
- The aircraft's own avionics may also answer "Sync Route From Avionics".
  fshub answers at once when its navigators have a plan of their own, and
  stays silent when their plan only mirrors the simulator's GPS leg, so the
  aircraft's avionics answer then.
- The 2024 SDK's WASM headers (`MSFS_PlannedRoute.h`, `MSFS_FlightPlan.h`)
  have no call that loads a route into the avionics; only the EFB's "Send
  Route To Avionics" does (checked with SDK 1.8.2).
