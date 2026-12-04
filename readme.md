
# FS Hub

fshub runs a home cockpit as panels on a LAN. Install it on the FS host
and on each panel device (PC or Raspberry Pi), plug USB panels into any of
them, and start the simulator. There is nothing to configure. See
[docs/network-architecture.md](docs/network-architecture.md).

```powershell
fshub
```

That is all most people need. It prints the address of the panel pages
(http://localhost:8600). It connects to the simulator if one is running on
this computer. USB panels are found by themselves, old (CSV) and new. On an
MSFS 2024 computer it also installs the fshub bridge into the sim's
Community folder, for EFB flight plan sync; start fshub before the sim, or
restart the sim once after the first install.

Options, only if you want them:

```powershell
fshub -panel gtn625        # also run a GTN here (on a Pi with a screen: full screen)
fshub -web :9000           # panel pages on another port
fshub bus dump             # watch instances, panels and traffic
```

Build for Windows and Raspberry Pi with `install\build.ps1`; install with
`install\windows\install.ps1` or `install/pi/install.sh`.

## What is in it

- **Software avionics**, written clean-room from the published pilot's
  guides: a GNS 530W-style navigator, GTN 625/635 and GNC 355-style units,
  a TXi GDU 1210-style PFD/MFD, a GI 275-style MFI and a GFC 600-style
  autopilot. They are trainers, not certified equipment, and are not made
  or endorsed by Garmin.
- **fsbus**, the protocol the panels speak on the LAN and on USB, with a
  TinyGo library for Raspberry Pi Pico hardware panels (`firmware/`).
- **Simulator connections**: MSFS 2020/2024 through SimConnect (plus a WASM
  bridge to the MSFS 2024 EFB) and X-Plane 12 over UDP. With no simulator
  running, a demo aircraft flies instead.

## Building from source

Go 1.27 or later.

```powershell
go build -o fshub.exe .
.\fshub.exe -panel gtn625      # then open http://localhost:8600
go test ./...
```

Tests need no simulator, network or downloaded data. `install\build.ps1`
cross-builds the Windows and Raspberry Pi binaries.

## Data you supply

fshub ships no navigation, terrain or airspace data. It uses the
simulator's own database while connected, and otherwise whatever you point
it at: OurAirports CSVs (`-data`), an FAA CIFP file (`-cifp`), SRTM `.hgt`
tiles (`-terrain`, or downloaded as you fly) and an OpenAir file
(`-airspace`). With none of these it runs on a small built-in demo
database.

## Documentation

| Read | For |
|---|---|
| [AGENTS.md](AGENTS.md) | Repository layout, build and test, the rules every change must keep. Start here to contribute. |
| [docs/network-architecture.md](docs/network-architecture.md) | The design: panels, the gateway, fsbus, systems and primaries. |
| [gns/README.md](gns/README.md), [gtn/README.md](gtn/README.md) | The navigators, and the clean-room rules. |
| [msfs/bridge/PROTOCOL.md](msfs/bridge/PROTOCOL.md) | The MSFS bridge protocol. |
| [docs/realsimgear.md](docs/realsimgear.md) | RealSimGear hardware. |
