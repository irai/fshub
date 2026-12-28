# gtn — clean-room GTN 625-style navigator in Go

This package reimplements the behaviour of a Garmin GTN 625 style
touchscreen GPS navigator. It runs as a panel of fshub (in a window, on a
Pi's screen or in a browser) and can be driven from
fshub's simulator connections (MSFS, X-Plane). It shares the navigation
engine, databases and simulator output with the GNS 530W-style unit:
`gns/nav`, `gns/navdb`, `gns/geo`, `gns/link` and the `gns/gfx` canvas.

The GTN 625 is a GPS/SBAS navigator only: no COM radio (that is the 635) and
no NAV receiver (that is the 650). So the right-hand column shows two data
fields and the transponder instead of frequencies. The GTN 635 is modelled
too (below); the 650 is not.

## GTN 635

The GTN 635 (`unit.NewModel(db, unit.GTN635)`, panel type `garmin.gtn635`)
is the GTN 625 with a VHF COM radio (`gtn635.go`). The COM window takes the
place of the two data fields. The right knobs tune the standby frequency on
every page that does not use them for data entry (hint "Com Freq"), and
holding the small knob flip-flops. The volume knob sets the COM volume;
push it to override the squelch, hold it for 121.50. Touch STBY for the COM
Standby keypad, with Find (recent, nearest, flight plan and user
frequencies). User frequencies are saved with the stored flight plans. The
COM radio state is shared with the GNC 355. System - Setup has a COM page
for the channel spacing, reverse look-up and sidetone, and the System menu
has no User Fields tile. See `checks/2026-11-25-gtn635.md` and
`checks/2026-11-29-gtn635-menus.md` (the menus and pages checked against
the 635 trainer).

```
fshub -panel gtn635                    # then open http://localhost:8600
```

In the browser, the volume knob is at the upper left of the bezel: click a
half to turn it, the centre to push, hold the centre 2 s for 121.50. Hold the
centre of the right knob for the flip-flop. Keys: `f` flip-flop, `+`/`=` and
`-` volume.

## GNC 355

The same package also models a GNC 355 GPS/COM (`unit.NewModel(db,
unit.GNC355)`, panel type `garmin.gnc355`). It shares the pages, the
navigation and the simulator output, and has its own frame: a 600 x 195
screen, a COM window and Direct-To key in the right column, one dual knob
with page navigation, standby tuning and volume modes, the COM Standby
panel, and the GNC's own menus (`gnc.go`). Its sources are the *GPS
175/GNC 355/GNX 375 Pilot's Guide* and the GNC 355 trainer, under the same
clean-room rules. See `checks/2026-11-25-gnc355.md`.

```
fshub -panel gnc355                    # then open http://localhost:8600
```

## Clean-room rules (same as gns/README.md)

Sources allowed:

- Garmin's published **pilot's guide and cockpit reference guide** for the
  GTN 625/635/650, and the GPS 175/GNC 355/GNX 375 pilot's guide (user
  documentation).
- **Observed behaviour** of the running Windows trainer: screenshots, touches,
  key presses and what the screen does in response. Trainer screenshots stay
  out of the repo, because they show Garmin and Jeppesen content. Check
  records describe them in words.
- Public navigation maths and **open data** (OurAirports, user-supplied
  X-Plane fix files, FAA CIFP), as for the GNS.

Never used:

- Disassembly, decompilation or reading of the trainer's `.exe`/`.dll`/`.gca`
  files or any of its data files.
- Garmin/Jeppesen databases, logos, fonts or artwork. The key and tile icons
  are simple shapes drawn in `gtn/unit/icons.go`. The text uses the open Go
  fonts.

## Layout

| Package | Role |
|---|---|
| `gtn/unit` | The device (GTN 625 or, in `gnc.go`, GNC 355): HOME and Direct-To keys, dual concentric knob, touch targets and page stack (`unit.go`), the screen frame of left keys, right data column and annunciator bar (`frame.go`), and the Home, Map, Default Navigation (`dnav.go`, with its user fields), Direct-To, keypad, Flight Plan (`fpl.go`; its menu, waypoint options, data fields and catalog pages in `gtn_fpl.go` and `catalog.go`; Along Track waypoints and holds at a waypoint in `userleg.go`, see `checks/2026-12-29-along-track-and-holds.md`), Procedures (`proc.go`), Nearest, Waypoint Info (`wptinfo.go`), Utilities (`util.go`, `trip.go`, `dalt.go`) and System (`system.go`, `gtn_system.go`, with the Weather and Services menus) pages. The Traffic page is shared with the GNC (`gnc_hazard.go`). The screen is 600 x 266. |
| `panels/garmin/gtn625` | The unit as a panel of the fshub app (its bezel is `panels/garmin/navpanel/face.go`). It reaches the simulator only through the gateway. `gtn635` and `gnc355` are the other models. |

## Run it

The unit runs as a panel of the `fshub` app. There is no stand-alone GTN
command: one would open its own simulator connection beside the gateway's.

```
fshub -panel gtn625                    # the GTN on this host
fshub -panel gtn625 -data D:\navdata   # OurAirports CSVs (+ optional earth_fix.dat)
fshub -panel gtn625 -cifp D:\FAACIFP18 # US procedures from the FAA CIFP
fshub -panel gtn625 -terrain D:\srtm   # your own .hgt tiles (default: downloaded as you fly)
fshub -panel gtn625 -airspace au.txt   # OpenAir airspace: map, Nearest Airspace, alerts
```

Open http://localhost:8600 and pick the GTN. With MSFS or X-Plane running on
the gateway the unit follows it; with none, turn the demo aircraft on from
the fshub window for a flight from Bankstown.

Stored flight plans are kept in `<user config dir>/fshub/gtn-flightplans.json`.
The XPDR window sets the simulator's transponder.

Procedures (PROC) come from the simulator's navigation database under MSFS
(`-simprocs`, on by default), or from an FAA CIFP file. If both are given,
the CIFP covers airports the simulator lacks. Airports in the CIFP that the
waypoint data lacks are added, so you can go Direct-To them.

Open http://localhost:8625. Touch the screen as you would the unit, and drag
to pan the map or scroll lists. On the knob, click the left or right half to
turn it (the outer ring is the large knob, the inner ring the small knob),
click the centre to push it, or use the mouse wheel. Hold HOME for one
second to get Default Navigation. Keyboard: ←/→ small knob, ↑/↓ large knob,
Enter = push, h = HOME, d = Direct-To.

Simulator output uses the GNS coupler (`gns/link`). It always sets the CDI
course (NAV1 OBS) to the desired track. By default (Auto) it also writes
MSFS's GPS variables if the aircraft follows them. It never writes the
heading bug. To change the mode, go to Home > System and touch Steering.

In the `fshub` app, a GTN with no flight plan follows the active leg of the
simulator's own GPS plan (MSFS): see "Simulator GPS leg" in
[gns/README.md](../gns/README.md). This is an fshub addition.

## Tests and screenshots

```
go test ./gtn/...
$env:GTN_SCREENSHOTS="C:\some\dir"; go test ./gtn/...   # also saves PNGs of each step
```
