# fshub

fshub connects a home cockpit to a flight simulator. It runs software
avionics (navigators, flight displays, autopilots) as panels you can show
in a browser, in a window, or full screen on a Raspberry Pi. It also
connects USB hardware panels. Every computer on your network that runs
fshub joins the same cockpit, with no setup.

It works with:

- Microsoft Flight Simulator 2020 and 2024 (SimConnect);
- X-Plane 12 (UDP, and the web API in 12.4 and later);
- no simulator at all: a demo aircraft flies instead, so you can try the
  panels first.

> **Not for real-world navigation.** fshub is a training and simulation
> tool. Its avionics are written from the published pilot's guides. They
> are not certified, and they are not made or endorsed by Garmin, S-TEC or
> any other manufacturer. Product names are used only to say which unit a
> panel behaves like.

## Contents

- [Quick start](#quick-start)
- [The panels](#the-panels)
- [Install on the simulator computer (Windows)](#install-on-the-simulator-computer-windows)
- [Add a Raspberry Pi panel](#add-a-raspberry-pi-panel)
- [Connect the simulator](#connect-the-simulator)
- [Hardware panels](#hardware-panels)
- [Navigation, terrain and airspace data](#navigation-terrain-and-airspace-data)
- [Command-line options](#command-line-options)
- [Troubleshooting](#troubleshooting)
- [Build from source](#build-from-source)
- [Documentation](#documentation)
- [License](#license)

## Quick start

You need Windows 10 or 11. A simulator is optional.

1. Get `fshub.exe`: download it from the project's Releases page, or
   [build it from source](#build-from-source).
2. Run it:

   ```powershell
   .\fshub.exe -panel gtn625
   ```

3. Open <http://localhost:8600> in a browser. This is the **cockpit page**.
4. If no simulator is running, turn on the **demo aircraft** on the cockpit
   page. The GTN now shows a moving aircraft.

When Windows asks whether fshub may use the network, allow it on
**private** networks. Other fshub computers need this to find this one.

## The panels

Turn panels on and off on the cockpit page, or name them with `-panel` when
you start fshub. Short names work: `-panel gtn625,gfc600`.

| Panel | `-panel` name | What it is |
|---|---|---|
| GNS 530 | `gns530` | GNS 530W-style GPS/NAV/COM navigator. |
| GTN 625 | `gtn625` | GTN 625-style touch-screen GPS navigator. |
| GTN 635 | `gtn635` | GTN 635-style GPS/COM, with transponder control. |
| GNC 355 | `gnc355` | GNC 355-style GPS/COM. |
| GDU 1210 | `gdu1210` | TXi-style PFD, MFD and engine display. See [its README](panels/garmin/gdu1210/README.md). |
| GI 275 | `gi275` | GI 275-style round display: attitude, HSI, map or standby. See [its README](panels/garmin/gi275/README.md). |
| GFC 600 | `gfc600` | GFC 600-style autopilot. fshub flies the aircraft itself. See [its README](panels/garmin/gfc600/README.md). |
| S-TEC System 50 | `system50` | S-TEC System 50-style two-axis autopilot. See [its README](panels/stec/system50/README.md). |
| Audio panel | `audio` | Audio panel. |
| Instructor station | `instructor` | Move the aircraft and set failures. |
| Flight instructor | `aiinstructor` | Runs a lesson and gives a debrief. See [its README](panels/aiinstructor/README.md). |
| Flight test | `flightctl` | Fly by hand from a browser, for testing. |
| EFB output | `efbout` | Sends position to ForeFlight or AvPlan. |
| FIX Gateway | `fixgw` | Feeds pyEfis. |
| X-Plane UDP | `xplaneudp` | Lets programs written for X-Plane's UDP read this simulator. |

Each panel can show in three places:

- **a browser**: every panel has a page linked from the cockpit page. A
  tablet on the same network works well;
- **a window** on Windows: the panel opens in its own window with its
  bezel. Click the keys and knobs, or use the mouse wheel on the knobs;
- **full screen on a Raspberry Pi** with a touch screen. See
  [Add a Raspberry Pi panel](#add-a-raspberry-pi-panel).

Two panels of the same kind (two GTNs, say) work together at once. They
share one flight plan and one set of radios, as in a real aircraft.

## Install on the simulator computer (Windows)

The installer copies fshub to `C:\Program Files\fshub`, adds a firewall
rule for private networks, and starts fshub when you log in.

1. Open PowerShell **as administrator** in the folder with `fshub.exe` and
   the `install` folder.
2. Run:

   ```powershell
   powershell -ExecutionPolicy Bypass -File install\windows\install.ps1 -Exe .\fshub.exe
   ```

3. Check that your network is set to **Private** in Windows Settings >
   Network. The firewall rule does not apply on Public networks.
4. Log out and in again, or start `C:\Program Files\fshub\fshub.exe`.

On a computer with MSFS 2024, fshub also installs a small bridge package
into the simulator's Community folder. It lets the EFB send flight plans to
the fshub navigators and back. Start fshub before the simulator. After the
first install, restart the simulator once.

## Add a Raspberry Pi panel

A Raspberry Pi with a touch screen makes a stand-alone panel. Any Pi from
the Pi 3 on works.

1. Install **Raspberry Pi OS Lite** (no desktop). 64-bit is best on a Pi 3,
   4 or 5.
2. Connect the Pi to the same network as the simulator computer.
3. Copy these files to the Pi (from a release, or from `dist\` after
   [building](#build-from-source)):
   - `fshub-linux-arm64` (64-bit OS) or `fshub-linux-arm` (32-bit OS);
   - `install.sh`;
   - `fshub.service`.
4. On the Pi, in the folder with those files:

   ```sh
   chmod +x install.sh
   sudo ./install.sh fshub-linux-arm64
   sudo reboot
   ```

5. On first start the screen asks which panel this Pi is. Touch one.

The Pi finds the simulator computer by itself. To see its log:

```sh
journalctl -u fshub -f
```

You can also add more Windows computers in the same way as the simulator
computer. Each one joins the cockpit.

## Connect the simulator

fshub connects to a simulator that runs **on the same computer**. Start
either one first; fshub connects when the simulator is ready. The other
fshub computers reach the simulator through this one.

### MSFS 2020 and 2024

Nothing to set up. fshub uses SimConnect on `127.0.0.1` port 500, which MSFS
opens by default.

### X-Plane 12

Nothing to set up for normal flying. fshub talks to X-Plane on UDP.

To move the aircraft from the instructor station, X-Plane 12.4 or later is
needed, with incoming network traffic allowed in X-Plane's
**Settings > Network**.

### No simulator

Turn on the demo aircraft on the cockpit page. It flies a simple aircraft
model, so every panel can be tried and set up on the ground.

## Hardware panels

Plug USB panels into **any** fshub computer, not only the simulator
computer. fshub finds them by itself.

| Hardware | Notes |
|---|---|
| Raspberry Pi Pico panels | Built with the TinyGo library in [`firmware/`](firmware). There is an example panel in `firmware/pico`. |
| CSV serial panels | fshub's older USB and TCP panel protocol. Found by itself. |
| RealSimGear bezels | Found by itself. See [docs/realsimgear.md](docs/realsimgear.md) for the supported models. |
| MobiFlight boards | **Untested:** written from the MobiFlight firmware source, but not yet tried with a real board. Name the serial ports with `-mobiflight COM5,COM6`. Map the controls in `mobiflight.json` in fshub's config folder. |

The GNS 530 stand in [`hardware/`](hardware) is a 3D-printable stand for a
screen.

## Navigation, terrain and airspace data

fshub ships with no real navigation data.

- **While connected to MSFS**, the navigators use the simulator's own
  airports, waypoints and procedures. fshub keeps a copy in your user cache
  folder, so the navigators still have them when the simulator is not
  running. This copy stays on the simulator computer.
- **With no simulator**, fshub uses a small built-in demo database, or data
  you give it:

| Data | Option | Where to get it |
|---|---|---|
| Airports and navaids | `-data <folder>` | [OurAirports](https://ourairports.com/data/) CSV files. You can add X-Plane's `earth_fix.dat` to the same folder. |
| US procedures | `-cifp <file>` | The FAA's free CIFP download. |
| Terrain | `-terrain <folder>` | SRTM `.hgt` tiles. Without this option, tiles are downloaded as you fly; turn this off on the cockpit page. |
| Airspace | `-airspace <file>` | An OpenAir file. |

## Command-line options

Every option is optional. `fshub -h` lists them all.

```powershell
fshub                         # start; everything is found by itself
fshub -panel gtn625,gfc600    # also run these panels here
fshub -web :9000              # cockpit page on another port (- for none)
fshub -nosim                  # never connect to a simulator on this computer
fshub -nohw                   # don't look for USB panels here
fshub -display none           # browser only: no windows, no Pi screen
fshub -l info                 # show more in the log (error, warn, info, debug)
fshub bus dump                # watch the fshub computers, panels and traffic
```

## Troubleshooting

**Other computers don't see the simulator computer.** Check that Windows
calls the network Private, and that the installer's firewall rule is there
(`Get-NetFirewallRule -DisplayName fshub`). All the computers must be on
the same network (the same subnet). Run `fshub bus dump` on any of them to
see what it can see.

**fshub doesn't connect to MSFS.** Start with `-l info` and look at the
log. MSFS must offer SimConnect on `127.0.0.1` port 500; if you have edited
your `SimConnect.xml`, keep an IPv4 entry on that port.

**The EFB doesn't send routes to the navigator (MSFS 2024).** Start fshub
first, then restart the simulator once, so it loads the bridge package from
the Community folder.

**Running two copies on one computer.** Give the second copy its own config
folder, or it takes the first one's identity: set `APPDATA` to another
folder before starting it, and start it with `-nosim -nohw`.

**Where are the settings?** In `%APPDATA%\fshub` on Windows and
`/var/lib/fshub/fshub` on a Pi.

## Build from source

You need [Go](https://go.dev/dl/) 1.27 or later.

```powershell
git clone https://github.com/irai/fshub
cd fshub
go build -o fshub.exe .
.\fshub.exe -panel gtn625
```

To build the Windows and Raspberry Pi binaries into `dist\`:

```powershell
powershell -File install\build.ps1
```

To run the tests (no simulator, network or downloaded data needed):

```powershell
go test ./...
```

The MSFS 2024 bridge is a prebuilt WASM module in
`msfs/bridge/wasm/release`. To rebuild it you need the MSFS 2024 SDK; see
[msfs/bridge/wasm/README.md](msfs/bridge/wasm/README.md).

## Documentation

| Read | For |
|---|---|
| [AGENTS.md](AGENTS.md) | Repository layout, build and test, and the rules every change must keep. Start here to contribute. |
| [docs/network-architecture.md](docs/network-architecture.md) | The design: panels, the gateway, fsbus, systems and primaries. |
| [gns/README.md](gns/README.md), [gtn/README.md](gtn/README.md) | The navigators, and the clean-room rules. |
| [msfs/bridge/PROTOCOL.md](msfs/bridge/PROTOCOL.md) | The MSFS bridge protocol. |
| [docs/realsimgear.md](docs/realsimgear.md) | RealSimGear hardware. |
| [docs/mcp.md](docs/mcp.md) | Driving fshub from a code agent over MCP. |

## License

See [LICENSE](LICENSE).

fshub uses these libraries, each under its own license:
[go.bug.st/serial](https://github.com/bugst/go-serial) (BSD 3-Clause),
[golang.org/x/image](https://pkg.go.dev/golang.org/x/image) and the Go
fonts (BSD 3-Clause), [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys)
and [golang.org/x/text](https://pkg.go.dev/golang.org/x/text) (BSD 3-Clause),
and [github.com/creack/goselect](https://github.com/creack/goselect)
(MIT).

Garmin, GNS, GTN, GNC, GI 275, GFC, TXi, S-TEC, Microsoft Flight Simulator,
X-Plane, RealSimGear and MobiFlight are trademarks of their owners. fshub
is not affiliated with or endorsed by any of them.
