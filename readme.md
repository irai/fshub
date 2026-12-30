# fshub

**Fly every aircraft with your own panels.**

fshub gives you stand-alone avionics units for Microsoft Flight Simulator
(2020 and 2024) and X-Plane 12: navigators, flight displays, autopilots and
an audio panel. You choose the units once, and they stay the same whatever
aircraft you load. Put a GTN in the panel of a Cub, fly a Cessna with a
GI 275 and a GFC 600, or keep the same cockpit layout from one aircraft to
the next.

Each unit runs on its own screen: a window on the simulator PC, a Windows
or Linux tablet, or a Raspberry Pi with a touch screen. All of them are
connected over your home network, with no setup.

> **Not for real-world navigation.** fshub is a training and simulation
> tool. Its avionics are written from the published pilot's guides. They
> are not certified, and they are not made or endorsed by Garmin, S-TEC or
> any other manufacturer. Product names are used only to say which unit a
> panel behaves like.

## Contents

- [Screenshots](#screenshots)
- [How it works](#how-it-works)
- [The panels](#the-panels)
- [Get started](#get-started)
- [Add more screens](#add-more-screens)
- [Fly with your panels](#fly-with-your-panels)
- [Fly without a simulator: the demo aircraft](#fly-without-a-simulator-the-demo-aircraft)
- [Network ports](#network-ports)
- [Hardware panels](#hardware-panels)
- [Navigation, terrain and airspace data](#navigation-terrain-and-airspace-data)
- [Command-line options](#command-line-options)
- [Troubleshooting](#troubleshooting)
- [Build from source](#build-from-source)
- [Documentation](#documentation)
- [License](#license)

## Screenshots

The G1000 and the GTN 635, as their windows look, fly one flight plan
together. It was entered on the GTN, and the G1000 has it too.

**G1000 PFD**, with synthetic vision and the autopilot following the GPS:

![G1000 PFD in its bezel: attitude over green synthetic terrain, speed and altitude tapes, and the HSI on a GPS course](docs/images/g1000-pfd.png)

**G1000 MFD**, with the engine strip and the flight plan on the map:

![G1000 MFD in its bezel: engine gauges on the left, and a terrain map with the flight plan in magenta and white](docs/images/g1000-mfd.png)

**GTN 635**, on its Map page and its Flight Plan page:

| Map | Flight plan |
|---|---|
| ![GTN 635 in its bezel on the Map page: the aircraft on the active leg, with COM and transponder windows on the right](docs/images/gtn635-map.png) | ![GTN 635 in its bezel on the Flight Plan page: YSBK, TWRN and YWOL with track and distance for each leg](docs/images/gtn635-fpl.png) |

**Demo Aircraft**, the small aircraft you can fly with no simulator, here in
a climbing turn by hand:

![Demo Aircraft window: a small high-wing aircraft seen from behind, banked right over green hills, with heading, course and speed controls and a stick below](docs/images/demo-aircraft.png)

The pictures show the demo aircraft, with fshub's small demo database and
made-up terrain. In use, the units show your simulator's airports and real
terrain. [The panels](#the-panels) lists every unit.

## How it works

```
  Simulator PC                    home network
  MSFS or X-Plane  ─┐
  fshub (gateway)   ├───────────┬─────────────────┬────────────────┐
  GTN 625 window   ─┘           │                 │                │
                          Windows tablet     Linux tablet     Raspberry Pi
                          fshub: GI 275      fshub: GDU 1210  fshub: GFC 600
```

- **Every unit is a real program, not a copy of a screen.** fshub is not
  screen sharing or a remote view of the simulator's cockpit. Each screen
  runs its own unit: its own pages, knobs, flight plan and alerts. Each unit
  gets the aircraft's state from the simulator and sends its commands back.
- **The units do not depend on the aircraft.** They read standard
  simulator data (position, attitude, radios, engine), so they work in any
  aircraft, including ones with no GPS or glass cockpit of their own.
  fshub drives the simulator's GPS and course needle from its own
  navigator, so the aircraft's autopilot and HSI follow it.
- **Every screen is a peer on the network.** Run fshub on each device and
  they find each other. The one on the simulator PC connects to the
  simulator and becomes the **gateway**; the others reach the simulator
  through it. Each device can show different panels. Two units of the same
  kind (two GTNs, say) share one flight plan and one set of radios, as in a
  real aircraft.
- **One simulator at a time.** fshub finds MSFS or X-Plane when it runs. If
  you are flying the demo aircraft then, it turns off, so the panels never
  follow two aircraft.
- **Nothing to configure.** There are no IP addresses to type and no
  aircraft profiles to write. Start fshub on each device, and choose which
  panel it shows.

## The panels

| Panel | Name | What it is |
|---|---|---|
| GTN 625 | `gtn625` | GTN 625-style touch-screen GPS navigator, with Along Track waypoints and holds at any waypoint. |
| GTN 635 | `gtn635` | GTN 635-style GPS/COM: the GTN 625 with a COM radio and transponder control. |
| GNC 355 | `gnc355` | GNC 355-style GPS/COM, with holds at any waypoint. |
| GNS 530 | `gns530` | GNS 530W-style GPS/NAV/COM navigator. |
| GDU 1210 | `gdu1210` | TXi-style PFD, MFD and engine display. See [its README](panels/garmin/gdu1210/README.md). |
| G1000 PFD / MFD | `g1000pfd`, `g1000mfd` | G1000-style PFD and MFD with softkeys, FMS, radios, transponder and autopilot keys. See [its README](panels/garmin/g1000/README.md). |
| GI 275 PFD / MFD | `gi275pfd`, `gi275` | GI 275-style round display: the PFD is the primary ADI; the MFD is the standby ADI with the HSI, map, traffic, terrain, data and engine pages. See [its README](panels/garmin/gi275/README.md). |
| G5 ADI / HSI | `g5`, `g5hsi` | G5-style electronic flight instrument: the attitude indicator (PFD page) and the HSI, with the menu, battery and backlight. See [its README](panels/garmin/g5/README.md). |
| GFC 600 | `gfc600` | GFC 600-style autopilot. It flies any aircraft through the controls, even one with no autopilot of its own. See [its README](panels/garmin/gfc600/README.md). |
| S-TEC System 50 | `system50` | S-TEC System 50-style two-axis autopilot. See [its README](panels/stec/system50/README.md). |
| GMA 340 | `gma340` | GMA 340-style audio panel: the COM radio you talk on, and the radios, idents and marker tones you hear. See [its README](panels/garmin/gma340/README.md). |

The flight displays show terrain on their maps and in synthetic vision: a
green coast, tan hills, brown mountains and a blue sea, shaded so ridges and
valleys stand out.

Tools for training and setup:

| Panel | Name | What it is |
|---|---|---|
| Demo Aircraft | `flightctl` | Shows the demo aircraft from outside, with the controls to fly it. It works with the demo aircraft only. See [below](#fly-without-a-simulator-the-demo-aircraft). |
| Instructor | `instructor` | Teach: place the aircraft, set failures now or for later, fly your plan or a lesson with an instructor who checks and corrects you, and a debrief. See [its README](panels/instructor/README.md). |
| EFB output | `efbout` | Sends position to ForeFlight or AvPlan on a tablet. |
| FIX Gateway | `fixgw` | Feeds pyEfis. |
| X-Plane UDP | `xplaneudp` | Lets programs written for X-Plane's UDP read this simulator. |

## Get started

You need Windows 10 or 11 on the simulator PC. You don't need to be an
administrator.

1. **Get `fshub.exe`.** Download it from the project's Releases page, or
   [build it from source](#build-from-source). Put it in any folder.
2. **Run it.** Double-click `fshub.exe`.
3. **Allow it on your network.** The first time, Windows Defender Firewall
   asks whether fshub may use the network. Tick **Private networks** and
   click **Allow**. This lets the other screens find this PC. The ports it
   uses are listed in [Network ports](#network-ports).
4. **Turn a panel on.** The fshub window shows the whole system: the
   simulator, the gateway with its sensors, and a row for each computer
   running fshub. Click **Turn panels on**, or a computer's name, and
   switch on the panels you want. Each opens in its own window, with its
   bezel, keys and knobs. Click the keys, and turn the knobs with the
   mouse wheel. Drag the window to where you want it, on any monitor.
   Closing a panel's window turns the panel off.
5. **Start the simulator** and load any aircraft. fshub connects by itself;
   it doesn't matter which you start first.

fshub remembers which panels were on and where. Next time, just run
`fshub.exe` and they come back in the same places. Closing the fshub
window leaves fshub and its panels running; run `fshub.exe` again to bring
the window back. To stop fshub, click **Settings**, then the computer's
name, and **Stop fshub** at the end of its page.

**Settings** has these pages. You can change any computer's settings from
any other.

- **Home**: your home airport, and whether the navigators share one flight
  plan.
- **Systems**: which panel does which job, such as COM 1 or GPS 1.
- **Simulator**: the simulator fshub is connected to, and the aircraft
  profile.
- **Data**: the airports, navaids, fixes, procedures, airspace, terrain and
  traffic the panels use. For each it shows where the data comes from,
  which panels use it, and its copyright. You can turn off one kind of
  data, or one of its sources, for the whole cockpit. The panels keep
  working without it. The terrain settings here are for every computer:
  downloads, how much to keep, and clearing what is saved.
- **Services**: what sends the simulator's data to other programs, such as
  **EFB output** for ForeFlight or AvPlan. A service runs on the simulator
  PC while the simulator is connected.
- **A page for each computer** running fshub: its display, the controls
  plugged into it, and stopping fshub there.
- **Status**: everything that is running, and how each computer is doing.

The fshub window also simulates failures. Click a sensor, such as the
pitot tube, to fail it, and click it again to restore it. Click a panel
and then **Fail this unit** to make its screen go dark. **Restore
everything** clears all failures.

To start fshub when you log in, put a shortcut to `fshub.exe` in your
Startup folder: press Win+R, type `shell:startup`, and drag a shortcut
there.

On a PC with MSFS 2024, fshub also adds a small bridge package to the
simulator's Community folder. It lets the EFB send flight plans to the
fshub navigators and back. After the first time, restart the simulator
once.

## Add more screens

Any device on the same network can show panels. Each one runs its own
copy of fshub and shows the panels you choose for it, whatever aircraft is
loaded. A new device appears in the fshub window on every computer by
itself, and you can turn its panels on from any of them.

### Windows PC or tablet

Do the same as on the simulator PC: run `fshub.exe`, allow it on Private
networks, and turn on the panels you want there. On a touch screen, touch
the keys and knobs.

### Linux PC or tablet with a desktop

Panels open in windows, as on Windows. This works on any desktop: GNOME,
KDE, Xfce, or the Raspberry Pi OS desktop, on X11 or on Wayland (through
XWayland, which these desktops include).

1. Copy the fshub file for your device to `~/.local/bin/fshub` (from a
   release, or from `dist\` after [building](#build-from-source)):
   `fshub-linux-amd64` for Intel and AMD, `fshub-linux-arm64` for 64-bit
   ARM such as a Raspberry Pi 4 or 5.
2. Make it executable and start it:

   ```sh
   chmod +x ~/.local/bin/fshub
   ~/.local/bin/fshub
   ```

3. Turn panels on in the fshub window. Touch screens work as on Windows.
4. To start fshub when you log in, copy `fshub.desktop` to
   `~/.config/autostart/`. Its windows come back where they were.

Most Linux desktops have no firewall turned on. If yours has one (`ufw`,
for example), allow traffic from your local network.

### Raspberry Pi or Linux device without a desktop

Without a desktop, fshub shows one panel full screen on the device's own
screen, with touch: for example a Raspberry Pi with Raspberry Pi OS Lite,
or a Linux tablet booted to the console. Any Raspberry Pi from the Pi 3 on
works.

1. Connect the device to the same network as the simulator PC.
2. Copy these files to it (from a release, or from `dist\` after
   [building](#build-from-source)):
   - `fshub-linux-arm64` (64-bit Raspberry Pi OS) or `fshub-linux-arm`
     (32-bit);
   - `install.sh`;
   - `fshub.service`.
3. In the folder with those files, install fshub as a service:

   ```sh
   chmod +x install.sh
   sudo ./install.sh fshub-linux-arm64
   sudo reboot
   ```

4. On first start, the screen shows the whole system, as on a PC. Turn on
   the panel this device should be, here or from any other computer. It
   shows that panel from then on. To get back to the system, hold a finger
   in the top left corner of the screen for three seconds.

To see its log:

```sh
journalctl -u fshub -f
```

## Fly with your panels

- **Use your panels instead of the aircraft's.** The aircraft's own
  avionics keep running in the simulator. Fly from your fshub units and
  ignore the ones in the 3D cockpit, or pick an aircraft with simple
  gauges.
- **The aircraft's autopilot can follow fshub.** fshub's navigator drives
  the simulator's GPS and course needle. Set the aircraft's autopilot to
  NAV or GPS and it flies the fshub flight plan.
- **Or let fshub fly.** The GFC 600 and S-TEC System 50 panels move the
  flight controls themselves, so they work in aircraft with no autopilot.
- **Change aircraft freely.** Your panels, flight plan and window layout
  stay as they are.

## Fly without a simulator: the demo aircraft

fshub has a small aircraft of its own, so you can try the panels and learn
them with no simulator. Click **Fly the demo aircraft** in the fshub window.
The Demo Aircraft window opens and shows the aircraft from behind, over the
real terrain and runways. Your panels work with it as they do with a
simulator.

| Control | What it does |
|---|---|
| HEADING | Sets the heading bug. **FLY HDG** turns the aircraft to it. |
| COURSE | Sets the course of NAV 1. |
| SPEED | Sets the speed. |
| The stick | Selects a bank, in steps of 5° up to 30°, and a pitch, in steps of 1° up to 10°. The aircraft holds them until you change them. Drag the knob, or tap beside it for one step. With no pitch selected, the aircraft keeps its altitude. |
| LEVEL | Lets go of the stick: the aircraft goes back to straight and level. |
| PAUSE | Stops the aircraft where it is. |
| Clear sky | The button at the top right. It opens a slider that sets the cloud base, in feet above the airport, and shows the base you chose. The airport is the destination in your navigator (the approach's airport, or the last one in the flight plan), or else the nearest. |

To practise an instrument approach, load it in the navigator and set the
cloud base 100 ft above the minimums. Use the height on your chart, not the
altitude: for minimums of 420 ft, 400 ft above the airport, set 500. The
view is grey until you come out of the cloud,
and haze hides what is far away. A sign at the landing end of the runway ahead gives its number.
Synthetic vision on the flight displays still shows the ground, so turn it
off if you want to fly on the instruments alone.

**FLOWN BY** says who has the aircraft: you, the demo's own pilot, or an
fshub autopilot. While the GFC 600 or the System 50 flies, the stick is off;
press **AP DISENGAGE** in the window to take the aircraft back.

To start somewhere else, open the **Instructor** panel and choose the place
on its **Position** page.

It is a simple model for trying panels, not a flight simulator:

- it has no VOR or ILS receiver, so fly GPS courses and approaches;
- it has no ground, so it can fly through a hill;
- the approach lights are the same at every runway of 4000 ft or more, and
  are not the ones on your chart;
- without the navigation data fshub keeps from MSFS, runways are placed by
  their number, and parallel ones lie on top of each other;
- it ignores controls it does not have.

It turns off when MSFS or X-Plane starts on any of your computers, and
stays off until you turn it on again.

## Network ports

The fshub computers talk to each other on your local network. Windows
Defender Firewall asks once to allow `fshub.exe`. Allow it on **Private
networks**: some of the ports below are chosen by Windows each time fshub
starts, so a rule for the program works where a rule for fixed ports would
not.

Between fshub computers (allow these on the network):

| Port | Protocol | Why |
|---|---|---|
| 4570 | UDP multicast, group 239.70.83.1 | Finding the other fshub computers, and each panel's live data (position, attitude, radios, flight plan state) to every screen. |
| 4570 | UDP broadcast | Finding the other fshub computers when the network blocks multicast (some Wi-Fi access points do). |
| Chosen by Windows | UDP | Commands sent to one computer, such as a knob turn that tunes a radio through the gateway. |
| Chosen by Windows | TCP | Larger replies: flight plans, airport and procedure records. |
| 8600 | TCP | The panels' pages in a browser, and their pictures for the other fshub computers. |
| 8080 | TCP | Older CSV panels over the network. Only used by those panels. |

On the simulator PC only, to the simulator on the same computer (no
firewall rule needed):

| Port | Protocol | Why |
|---|---|---|
| 500 | TCP, 127.0.0.1 | MSFS SimConnect. |
| 49000, 49002 | UDP | X-Plane data and commands. |
| 8086 | TCP, 127.0.0.1 | X-Plane's web API, used to move the aircraft from the instructor panel (X-Plane 12.4 or later). |

Only when you turn on the matching panel: 49002 UDP broadcast and 49707
UDP multicast, on every network the computer is on (EFB
output), 3490 TCP (FIX Gateway), 49000 UDP (X-Plane UDP).

## Hardware panels

Plug USB panels into **any** fshub computer, not only the simulator PC.
fshub finds them by itself.

| Hardware | Notes |
|---|---|
| Raspberry Pi Pico panels | Built with the TinyGo library in [`firmware/`](firmware). There is an example panel in `firmware/pico`. |
| CSV serial panels | fshub's older USB and TCP panel protocol. Found by itself. |
| RealSimGear bezels | Found by itself. See [docs/realsimgear.md](docs/realsimgear.md) for the supported models. |
| MobiFlight boards | **Untested:** written from the MobiFlight firmware source, but not yet tried with a real board. Name the serial ports with `-mobiflight COM5,COM6`. Map the controls in `mobiflight.json` in fshub's config folder. |

The GNS 530 stand in [`hardware/`](hardware) is a 3D-printable stand for a
screen.

## Navigation, terrain and airspace data

fshub ships with no navigation data. It uses your simulator's, so the
navigators have the same airports, waypoints and procedures as the
simulator:

- **With MSFS**, it takes them from the simulator. The gateway keeps a copy
  in your user cache folder, so the navigators have them when the
  simulator is not running. This copy stays on the simulator PC.
- **With X-Plane**, it reads the navigation data of the X-Plane installed
  on the simulator PC. Data you bought (in X-Plane's `Custom Data` folder)
  is used before the data X-Plane ships with.

For airports and navaids of the whole world, open **Settings**, then
**Data**, and click **Download** beside **OurAirports**. fshub gets the free
OurAirports files (about 20 MB) and keeps them in `%APPDATA%\fshub\navdata`
on the simulator PC. Your other computers copy them from there. Click
**Update** to get newer ones. Without them, fshub has only a small sample
around Sydney, and what the simulator gives.

VORs and NDBs also come from MSFS 2024, and from X-Plane on a computer that
has it installed. fshub uses the simulator's first, then X-Plane's, then
OurAirports'. Each has its own switch on the **Data** page.

To add or replace other data, or to use files of your own, give fshub these:

| Data | Option | Where to get it |
|---|---|---|
| Airports and navaids | `-data <folder>` | [OurAirports](https://ourairports.com/data/) CSV files, in place of the download. You can add X-Plane's `earth_fix.dat` to the same folder. |
| US procedures | `-cifp <file>` | The FAA's free CIFP download. |
| Terrain | `-terrain <folder>` | SRTM `.hgt` tiles. Without this option, tiles are downloaded as you fly; you can turn this off in **Settings**, on the computer's page. |
| Airspace | `-airspace <file>` | An OpenAir file. |

## Command-line options

None are needed. `fshub -h` lists them all.

```powershell
fshub                         # start; everything is found by itself
fshub -panel gtn625,gfc600    # run these panels on this computer
fshub -nosim                  # never connect to a simulator on this computer
fshub -nohw                   # don't look for USB panels here
fshub -iface Ethernet         # use this network interface
fshub -l info                 # show more in the log (error, warn, info, debug)
fshub bus dump                # list the fshub computers and panels it can see
```

## Troubleshooting

**A screen doesn't see the simulator PC.**
- Check that Windows calls the network **Private** (Settings > Network &
  internet), on every Windows device.
- Check that fshub is allowed: Windows Security > Firewall & network
  protection > Allow an app through firewall. `fshub` must be ticked for
  Private.
- All devices must be on the same network (the same subnet). A guest Wi-Fi
  network usually keeps devices apart.
- Run `fshub bus dump` on any device to see which fshub computers it can
  see.

**A screen shows live data but knows few waypoints or airports.** The
firewall on the simulator PC lets part of the traffic through. Current
versions work around it when both computers have them; the log then says
"can't connect to another host". Allow `fshub` for Private networks, as
above, and update fshub on both computers.

**A control works on one computer but not from another.** The computers may
run different versions of fshub. They work together, but a new control may
need the new version on the gateway too. Put the same version on all of
them.

**A Raspberry Pi loses the gateway now and then, or its autopilot
disconnects.** The Wi-Fi link is dropping out. Ping the Pi from the
simulator PC: lost replies, or replies over 100 ms, show it. Wi-Fi power
saving is the usual cause. `install.sh` turns it off; by hand:

```sh
sudo iw dev wlan0 set power_save off
```

If replies are still lost, use an Ethernet cable, above all for a Pi that
runs the autopilot.

**The wrong network is used.** A PC with a VPN, WSL or both Wi-Fi and
Ethernet may pick the wrong one. Name it with `-iface`, for example
`fshub -iface Ethernet`.

**fshub doesn't connect to MSFS.** Start it with `-l info` and read the log.
MSFS must offer SimConnect on `127.0.0.1` port 500, as it does by default.
If you have edited your `SimConnect.xml`, keep an IPv4 entry on that port.

**The EFB doesn't send routes to the navigator (MSFS 2024).** Start fshub
first, then restart the simulator once, so it loads the bridge package from
the Community folder.

**Running two copies on one computer.** Give the second copy its own
config folder, or it takes the first one's identity: set `APPDATA` to
another folder before starting it, and start it with `-nosim -nohw`.

**Where are the settings?** In `%APPDATA%\fshub` on Windows and
`/var/lib/fshub/fshub` on a Raspberry Pi.

## Build from source

You need [Go](https://go.dev/dl/) 1.27 or later.

```powershell
git clone https://github.com/irai/fshub
cd fshub
go build -o fshub.exe .
.\fshub.exe
```

To build the Windows, Raspberry Pi and Linux binaries into `dist\`:

```powershell
powershell -File install\build.ps1
```

To run the tests (no simulator, network or downloaded data needed):

```powershell
go test ./...
```

To make the pictures in this file again after a change to a panel's look:

```powershell
$env:README_SCREENSHOTS="$PWD\docs\images"; go test ./panels/all -run TestReadmeScreenshots -count=1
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
| [docs/simulator-controls.md](docs/simulator-controls.md) | What the panels can change in MSFS, X-Plane and the demo aircraft. |
| [docs/realsimgear.md](docs/realsimgear.md) | RealSimGear hardware. |
| [docs/mcp.md](docs/mcp.md) | Driving fshub from a code agent over MCP. |

## License

MIT. See [LICENSE](LICENSE).

fshub uses these libraries, each under its own license:
[go.bug.st/serial](https://github.com/bugst/go-serial) (BSD 3-Clause),
[golang.org/x/image](https://pkg.go.dev/golang.org/x/image) and the Go
fonts (BSD 3-Clause), [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys)
and [golang.org/x/text](https://pkg.go.dev/golang.org/x/text) (BSD 3-Clause),
and [github.com/creack/goselect](https://github.com/creack/goselect)
(MIT).

Garmin, GNS, GTN, GNC, G1000, GI 275, G5, GFC, GMA, TXi, S-TEC, Microsoft
Flight Simulator, X-Plane, RealSimGear and MobiFlight are trademarks of
their owners. fshub is not affiliated with or endorsed by any of them.
