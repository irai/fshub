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
| `build.ps1` | builds `build/fshub-bridge/` with the SDK's clang |

## Install

Users don't install anything. The `fshub` app embeds the built package
(`release/fshub-bridge`, see `wasm.go`) and, at startup on Windows, copies
it into every MSFS 2024 Community folder it finds (`msfs/bridge/install`):

- The Community folder comes from `InstalledPackagesPath` in `UserCfg.opt`,
  for the Microsoft Store and the Steam versions.
- It installs when the package is missing and updates when the installed
  `package_version` is older. Raise `package_version` in
  `package/manifest.json` for every release that changes the bridge.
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

The script compiles `src/*.c` as C++ (the SDK headers are C++-friendly) with
`WASM\llvm\bin\clang.exe`. It links `MSFS_WasmVersions.a`, which MSFS 2024
needs to treat the module as a 2024 module, and writes `manifest.json`,
`layout.json` and `modules/fshub_bridge.wasm`. You can also build the three
sources with a Visual Studio "MSFS 2024 WASM Module" project.

## Not yet verified against the real SDK or sim

The code was written from the SDK documentation pages and checked natively
against a stub header. Before relying on it, confirm:

- **Header name**: `#include <MSFS/MSFS_PlannedRoute.h>`. The name comes from
  MSFS dev-support threads; adjust if the SDK names it differently.
- **SimConnect in WASM**: `SimConnect_CallDispatch` is called once in
  `module_init`, the usual pattern for WASM modules.
- **Frames per frame**: SimConnect is assumed to deliver every
  `SetClientData` (ON_SET), including two in the same sim frame (a data
  frame and an ACK). If it coalesces them, the stop-and-wait resend recovers
  after 500 ms.
- **Respond ownership**: `fsPlannedRouteRespondToRequest` is assumed to copy
  the route during the call (the bridge frees it right after).

Watch the bridge's log lines (`[fshub-bridge] ...`) in the MSFS developer
mode console, and fshub's `msfs: fshub bridge connected` log line.

## Known simulator behaviour

- Facility legs (`FsEnrouteLegType_Normal`) carry the fix ICAO only. Their
  lat/lon are not meaningful (MSFS dev support: by design), so the bridge
  doesn't send them. Resolve fixes through the Facilities API (`gns/simnav`).
- Both EFB buttons are pressed by the player. The API has no unsolicited
  avionics → EFB push.
- The aircraft's own avionics may also answer "Sync Route From Avionics".
  The EFB expects one answer, so fshub should answer only when the player
  wants its navigator's plan.
