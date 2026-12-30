# fshub network architecture

Status: built (all nine phases of the build plan, 2026-11-24). The design
below is kept as written; "Implementation status" lists where the code
differs and what has not been tested on real hardware. "Revision
(2026-11-26)" at the end lists later changes. Its phases R1 to R5 and R7
are built, and R6 is partly built; each phase says where the code differs.
"Systems for every function, with shared state (2026-11-29)" is the
latest: which panel's input reaches the simulator when several do the
same job, and how they stay the same.

## Implementation status

| Phase | Where | Notes |
|---|---|---|
| 1 bus core | `bus/codec`, `bus/labels`, `bus` | Registry lock and golden corpus enforced by tests. The panel contract is in package `bus` (not a new `panel` package; `panel/` stays the legacy CSV transport). |
| 2 gateway | `bus/election.go`, `panels/sim` | Claim races are ranked by protocol minor, then instance id (see step 5). |
| 3 hardware host | `panels/csvpanel` | Every instance hosts USB serial and TCP :8080 CSV panels. |
| 4 software panels | `panels/garmin/*`, `panels/navbus`, `panels/sim/coupler.go` | The coupler and `PROC_FETCH` are extensions of the sim panel. Procedures travel as the simulator's raw facility data (JSON object), and each navigator builds them with its own waypoints. |
| 5 objects | `gns/nav/shared.go`, `panels/navbus/crossfill.go`, `panels/navdata` | Plan changes are detected by comparing a snapshot each update instead of a hook in every editing page. GTN and GNS share one crossfill group (`crossfill:garmin`). The plan's `userLegs` are its Along Track waypoints and the pilot's holds, and `directHold` / `inDirectHold` the hold of a Direct-To off the plan; a reader without them skips these legs. Nav data sharing covers the OurAirports CSVs only. The gateway's copy is the master: other hosts copy its files and read them from their own memory. |
| 6 zero-config, Pi | `app`, `display`, `bus/fallback.go`, `install/` | Bare `fshub` runs the app. Old CSV panels are detected and work in it, so the pre-network hub command was removed. Install scripts are provided, not an SD image. |
| 7 native USB | `firmware/fsbuspico`, `firmware/pico`, `panels/native` | A native Pico is recognised by its identify answer (protocol `fsbus-1.0`), not by frame magic. |
| 8 more panels | `panels/instructor` | The generic GDU (`garmin.gdu`), radio (`fshub.radio`) and autopilot controller (`fshub.ap`) were removed later: fshub trains real pilots, so those functions come from panels that model real units. The generic audio panel (`fshub.audio`) was replaced by the GMA 340 (`garmin.gma340`). Their type codes stay registered. |
| 9 adapters | `panels/adapters/*` | EFB output, X-Plane UDP facade, MobiFlight host and FIX Gateway feed. No GDL 90 (no traffic source) and no X-Plane `BECN` beacon. |

Tested in this repository: everything on the in-process bus (loss,
reordering, partitions, simultaneous claims, failover, mixed minors), and
two instances on real sockets on one Windows host.

**Not yet tested:**
- multicast between separate hosts on a real LAN;
- a Raspberry Pi (framebuffer, touch, systemd);
- the TinyGo build (CI runs it; TinyGo was not installed here);
- real MobiFlight boards and a running FIX Gateway;
- a live MSFS or X-Plane session through the new app.

**Mixed-release CI** runs older-minor instances in one process. Running
previous release binaries needs a first tagged release.

## Goal

A home cockpit made of **panels** spread across several small computers on a
LAN, working with no setup:

- Plug in the devices and start the fshub app on each one.
- The instances find each other.
- One of them connects to the flight simulator.
- A flight plan edit on any panel shows on every other panel straight away.

Today's Raspberry Pi Pico hardware panels keep their USB connection. They plug
into whichever device is nearest, and the instance running there puts them on
the network.

## Terminology

| Term | Meaning |
|---|---|
| **FS host** | The computer running the flight simulator (MSFS or X-Plane). |
| **fshub host** | A networked device (PC, Raspberry Pi) running one or more fshub app instances. The FS host is usually an fshub host too. |
| **fshub app** | The single `fshub` binary. |
| **instance** | One running process of the fshub app. It hosts zero or more panels and joins the bus. Identified by a random 64-bit **instance id**, created on first start and saved. |
| **panel** | One simulated aircraft device: GNS, GTN, GDU (PFD/MFD), radio, audio panel, autopilot controller, switch panel. |
| **software panel** | A panel whose screen and logic run inside an instance (the GTN and GNS today). It shows on a screen attached to its fshub host or in a browser. |
| **hardware panel** | A physical panel (Pico) connected by USB to an fshub host. The instance it's plugged into is its **host instance**. |
| **panel type** | What a panel is, as a stable dotted name plus a registered 16-bit code, for example `garmin.gtn650` (0x0102). New panels get new types, and nothing else in the protocol changes. |
| **panel name** | What people see: the type's short name plus a unit number, for example `GTN#1`, `GNS#2`, `GDU#1`. Assigned automatically. |
| **panel address** | The panel's 8-bit source address in frames, like a CAN node id. Allocated automatically for the cockpit and kept across restarts. It carries no meaning; the descriptor says what the panel is. |
| **panel descriptor** | A panel's self-description: type, name, kind, versions, and the labels, commands, objects and capabilities it uses. Every panel publishes one. |
| **adapter panel** | A panel that translates to something outside fsbus: a legacy CSV Pico, a MobiFlight board, EFB output, the X-Plane UDP facade. |
| **sim panel** | The panel that connects to the simulator (`SIM#1`). It exists only on the gateway instance. |
| **bus** (fsbus) | The CAN-like protocol that connects all panels, on every link (network and USB). |
| **gateway** | A *role* held by exactly one instance: the one connected to the simulator. Chosen automatically. Not a separate program. Holding the role means hosting the sim panel. |

So "node" from revision 1 is now split into *instance* (a process) and
*panel* (a device on the bus). Messages on the bus come from panels, and
discovery and gateway election are done by instances.

## Topology

```
                         LAN  (fsbus: UDP multicast)
   ┌─────────────────────────┬────────────────────────┬───────────────────────┐
   │                         │                        │                       │
┌──┴──────────────────────┐ ┌┴────────────────────┐ ┌─┴───────────────────┐ ┌─┴───────────┐
│ FS host = fshub host    │ │ fshub host (Pi)     │ │ fshub host (Pi)     │ │ any browser │
│  MSFS / X-Plane         │ │  instance           │ │  instance           │ │ software    │
│  instance  [GATEWAY]    │ │   GTN#1 (sw, 5" LCD)│ │   GDU#1 (sw, 10")   │ │ panels over │
│   GNS#2 (sw, browser)   │ │   ── USB ── Pico    │ │   ── USB ── Pico    │ │ HTTP        │
│   ── USB ── Pico        │ │      AUDIO#1 (hw)   │ │      AP#1 (hw)      │ └─────────────┘
│      SWITCHES#1 (hw)    │ └─────────────────────┘ └─────────────────────┘
└─────────────────────────┘
```

Every instance can do the same things:

- host software panels;
- host USB hardware panels;
- become the gateway.

The only difference between instances is which one won the election.

## What we have today, and what changes

| Today | Change |
|---|---|
| `controller` connects to the sim *and* accepts panels on TCP :8080 and USB serial. Panels must connect to that one process. | Done: `controller` is removed. Split it in two. **Accepting panels** (USB enumeration, identify, CSV) goes into every instance, as the hardware panel host. **The sim connection** becomes the gateway role, held by one instance. |
| Pico panels speak CSV over USB serial with a crc8 check (`panel/serial.go`), sending `set_n`, `inc_n`, `set_s` and subscribing to `notification` groups. | They keep working unchanged through a CSV adapter in the host instance (see "Hardware panels"). Later, a native fsbus link over the same USB cable. |
| `cmd/gns` and `cmd/gtn` each opened their own sim connection and their own `link.Coupler`. | Done: the two commands are removed. The units run only as panels (`panels/garmin/...`) on the bus, and only the gateway writes GPS output to the sim. |
| `msfs.NewFS2020` uses SimConnect's local default address. `xplane.NewXplane12Handler` checks for a *local* X-Plane process. | This matches the decision that fshub must run on the FS host. Only instances on the FS host are gateway candidates. |

## Zero-friction behaviour

What a user does:

1. Install `fshub` on the FS host and on each panel device. On a Pi, use the
   image or the `.deb`, which starts fshub at boot.
2. Plug the Picos into any of those devices.
3. Start the simulator.

There are no config files, IP addresses or roles to set. Everything below
happens automatically, and the defaults can be overridden from a panel's own
setup page, not from a file.

| Concern | Automatic behaviour |
|---|---|
| Finding each other | Every instance multicasts a heartbeat. Instances that hear each other form one cockpit. |
| Who connects to the sim | Gateway election (below). |
| What a Pi shows | The system screen, as on every other host, until a panel is turned on for it from this screen or another host. The choice is saved on the device. Holding the top left corner for 3 s returns to the system screen. |
| Hardware panels | Plug-and-play USB. The host instance identifies the panel and gives it a panel address and name. |
| Unit numbers (`#1`, `#2`) | The lowest free number for that panel type, kept on the panel's instance so a restart gets the same number. A clash (two saved `GTN#1`s) goes to the lower instance id, and the other takes the next free number. |
| Crossfill | Navigators of the same family pair up by default (`GTN#1` ↔ `GTN#2`, GNS likewise), as on a real dual installation. |
| Nav source (which navigator flies the autopilot) | Default `#1` navigator. Changed from the CDI or source key on a GDU or navigator, and published on the bus. |
| Nav data and terrain | An instance missing data fetches it from a peer that has it. Files are identified by content hash and served over TCP. So the Pi needs no copy step; data placed on the FS host spreads. |
| Mismatched versions | Old and new hosts and Picos work together, with the features they share (see "Protocol versioning and compatibility"). Only an unsupported major version shows "fshub update needed" on the affected panel. Self-update from a peer can come later. |
| Network | It just works on a wired LAN or a home Wi-Fi router. If multicast is blocked (some Wi-Fi access points, Windows firewall), instances fall back to unicast through the gateway (below). |

## Discovery

- **Heartbeat** (every instance, 2 Hz, multicast `239.70.83.1:4570`, ttl 1):
  `{instance id, hostname, app version, protocol major.minor (and any older
  major it also speaks), role (follower/candidate/gateway), election epoch,
  sim status, panels hosted (address, type code, descriptor hash; also
  addresses being proposed), labels subscribed, TCP service port}`. It is a
  TLV record like everything else, so it grows by the same append-only rules.
- An instance that hears nothing from a peer for 4 s marks it gone, along with
  all its panels. Any datagram counts, not only a heartbeat: on Wi-Fi a few
  heartbeats in a row are often lost while other data arrives. Consumers flag
  those panels' data as failed.
- **Fallback when multicast is blocked**: an instance that has heard no
  heartbeats for 5 s, while the OS reports a usable network, sends a UDP
  broadcast "who's there" to 255.255.255.255:4570. Any instance that answers
  is added as a unicast peer. The gateway then **relays** bus frames to its
  unicast peers. Users never see this. An instance that asks for relay also
  sends to the gateway by unicast, renewed on each heartbeat. A relayed
  frame has the relayed flag, and a relayed heartbeat also carries the
  address it came from (record 6): commands and fetches go to the instance
  itself, not to the gateway that passed its heartbeat on. The gateway
  relays every datagram of a tick, and never relays `WHO` or a frame that
  was relayed before.
  An instance goes on sending by unicast to one that asked, for as long as
  it hears it. An instance that knows only instances that asked still asks
  once itself, because there may be others it has not heard of.
- Windows: the installer adds the firewall rule for UDP 4570 and the TCP
  service port. This is the one thing that would otherwise trip users up.
- Connecting back: a firewall can drop the TCP connections to an instance
  while its UDP gets through. Its signals then arrive, but no descriptor and
  no object does. A requester that is not connected after 300 ms sends
  `DIAL_BACK` (label 0x0006: its instance id, a token and its TCP port) to
  the owner's unicast address, every 500 ms. The owner connects to that port
  at the address the datagram came from, sends `FSBK` and the token, and
  answers requests on that connection. Whichever connection is there first is
  used. For the next minute that owner is asked at once. An owner connects
  back only to an instance it knows from its heartbeats, and one that does
  not know the label ignores it.

## Gateway election

The rule you set: **an instance connects to the sim only if no valid gateway
exists, and the first one to connect becomes the gateway.** "First" has to
mean the same thing on every machine without synchronised clocks, so it is
settled by *claims on the bus*, not by timestamps.

### States

```
           ┌────────── valid gateway heard ──────────┐
           ▼                                          │
     ┌──────────┐  no valid gateway   ┌───────────┐   │   claim not beaten  ┌─────────┐
     │ FOLLOWER │────────────────────►│ CANDIDATE │───┼────────────────────►│ GATEWAY │
     └──────────┘   (after listen)    └───────────┘   │                     └─────────┘
           ▲          sim connect ok? ──► send CLAIM  │                          │
           │          sim connect failed ──► back to FOLLOWER, retry in 5–10 s   │
           └──── higher epoch / better claim heard, or sim lost ─────────────────┘
```

### Steps

1. **Listen.** On start, listen for 1.5 s (3 heartbeats). If a **valid
   gateway** is heard, become a follower and *do not touch the sim*.
2. **Valid gateway** means a heartbeat with role = gateway and sim status =
   connected, from the highest epoch heard, and something heard from that
   instance within the last 3 s.
3. **Try the sim.** With no valid gateway, an instance *that can see a local
   sim* tries to connect. That check is cheap, because `XplaneIsRunning` and
   `simconnect.Open` both fail fast. Instances on other hosts skip this step
   and stay followers. If the connection fails, retry every 5–10 s with
   jitter.
4. **Claim.** If the connection succeeds, multicast
   `CLAIM{epoch = highest seen + 1, instance id, local-sim flag}` and hold the
   connection *read-only* for a 500 ms claim window.
5. **Resolve.** "First claim wins" is kept by never claiming after hearing
   a claim: an instance that hears one waits two claim windows before trying
   the sim itself. Claims can then only race when they are sent within the
   network latency of each other (the same epoch). Those are ranked without
   clocks: the higher protocol minor wins, then the lower instance id.

   Because every instance applies the same rule to the same claims, they all
   agree. The loser disconnects from the sim and becomes a follower.
6. **Gateway.** The winner starts sending sim data and taking commands, and
   heartbeats with role = gateway.

### Watching the gateway

Followers keep checking the gateway they follow:

- Nothing from the gateway for 3 s → the gateway is lost. Start again at step 3.
- The gateway reports `sim disconnected` for more than 5 s (the sim was closed
  or crashed) → run the election again. The old gateway keeps trying as well,
  and the first to reconnect wins as usual.
- A gateway that loses the sim steps down by itself after 5 s.
- A gateway flying the demo aircraft says so in its heartbeat (stand-in
  flag, at the end of the fixed record). A follower that can connect to a
  real simulator claims over it with a higher epoch, and the demo gateway
  steps down. The demo never claims over a real simulator.
- Only one simulator is active in a cockpit. The demo aircraft also stops
  for a simulator that runs but can't be connected yet, such as X-Plane at
  its menu, on any host. It takes up to about 5 seconds for one on the
  demo's own host, and 10 to 15 for one on another host. Stopping turns the demo off: it does not come back when the
  simulator closes, so the panels never jump from a real flight to the demo
  by themselves. While a simulator runs, turning the demo on is refused.

### Simulators

Each simulator link describes itself with an `fs.Simulator`: its id and
title, whether it runs on this host (`State`) and how to connect to it
(`Connect`). `Simulators` in `panels/sim/simulators.go` lists them, in the
order they are looked for. Adding a simulator takes its own package and a
line there.

- The connection is an `fs.FlightSimulatorInterface`. What only some
  simulators do is a small optional interface in `fs` (`fs.Positioner`,
  `fs.AudioPanel`, `fs.Calculator`), found by type assertion. Code outside
  the simulator's package never names its connection type.
- A control the simulator lacks answers `fs.ErrUnsupported`, and the panel
  gets `UNSUPPORTED`. This includes the demo aircraft.
  `docs/simulator-controls.md` lists what each one does.
- The demo aircraft is a simulator like the others once connected. It is not
  in the list, because it flies only when the pilot turns it on.
- A simulator that runs but is not connected is shown on every host. Its
  code in the `host` object is `<id>.flight` (no flight loaded) or
  `<id>.answer` (it does not answer).

### Split-brain protection (two gateways)

- Every gateway frame and every command carries the **epoch**.
- A gateway that hears a heartbeat from a gateway with a higher epoch, or the
  same epoch and a better claim, steps down at once.
- Followers ignore sim data and command acks from a lower epoch.

This covers a network that splits and joins back together.

### No flapping

There is no handover just because another instance could also connect. The
current gateway stays until it fails or loses the sim.

### What the gateway holds

The gateway holds no cockpit state:

- the simulator is the source of truth for aircraft state;
- navigators own their flight plans;
- the coupler starts over when the role moves.

So a failover costs a few missed seconds, with no data to migrate. Keep it that
way: gateway services must not store anything that can't be rebuilt.

## The bus (fsbus)

Unchanged in essence from revision 1. It is CAN-like and copies the Garmin
system model, not Garmin's wire formats. Those aren't published, and the
clean-room rules in `gns/README.md` forbid reverse-engineering them.

| Avionics concept | fsbus |
|---|---|
| LRU with an instance number (`GTN #1`), ARINC 429 SDI | panel name and panel address; the LRU's identity is its descriptor |
| CAN broadcast with priority IDs and heartbeats; Garmin's Ethernet panel bus | multicast frames with a 29-bit CAN-style ID |
| ARINC 429 label + SSM | label + status (Normal / No Computed Data / Functional Test / Failure Warning), which drives flags and failure training |
| GIA integrated avionics unit, the I/O hub | gateway role |
| GTN crossfill | versioned object sync between paired navigators |

Three kinds of traffic:

1. **Signals**: small periodic state (position, attitude, nav solution,
   radios, autopilot). Latest value wins, resent at 5–50 Hz, no acks. Stale
   after 3 missed periods.
2. **Objects**: flight plan, user waypoints, catalog, settings. The owner
   announces `{object, version, hash}` on change and at 1 Hz, and peers fetch
   the object over TCP from the owner's instance. Version = (Lamport counter,
   owner's instance id), so concurrent edits settle the same way everywhere.
   The counter outlives a restart: an instance reserves versions in blocks
   of 1000 in its store and starts after the last block, so what it puts
   next is newer than what its peers have from before.
   Each object type also has a schema version (see "Protocol versioning").
3. **Commands**: a request to one panel or to the gateway (set frequency,
   fetch procedures), with an ack and a retry.

**Frame** (≤ 1200 bytes, little-endian):

```
0  2  magic "FB"
2  1  frame version (1)       see "Protocol versioning"
3  1  header length (20)      readers skip to here; later versions add fields before it
4  1  flags (announce/command/ack/relayed; unknown bits ignored)
5  1  status                 Normal / No Computed Data / Functional Test / Failure Warning
6  4  can_id: priority(3) | label(16) | source panel address(8) | spare(2)
10 2  seq
12 2  epoch (low 16 bits of the gateway epoch the sender follows)
14 2  protocol minor          the sender's protocol 1.x
16 1  record count
17 3  reserved (0)
20 ... TLV records (tag u16, len u16), PROTOCOL.md rules
```

- **Panel address** (8 bits): up to 254 panels in a cockpit, allocated
  automatically (see "Unified panel model"). The *type* is not in the
  address, so the number of panel types is unlimited.
- **Labels** are listed in one Go table, `bus/labels.go`, and the protocol
  doc is generated from it. The starter set from revision 1 still applies:
  heartbeat, announce, GPS position, attitude, air data, nav solution,
  vertical solution, GPS steering, COM/NAV, transponder, NAV receiver,
  autopilot state, CDI source, alerts.
- **Long values.** A record's length is a u16, so a record value is at
  most 65535 bytes (`codec.MaxRecord`). The codec cuts a longer value to
  that rather than let the length wrap, so the records after it still parse.
  Object data and command frames over TCP (`bus/request.go`) can be longer.
  They go as a *long record*: consecutive records with one tag, every part
  but the last 65535 bytes long (`codec.AppendLong`, `codec.FindLong`). A
  requester says it reads them with a flag in its request (since 1.9). An
  owner sends long data under a tag of its own only to such a requester. It
  answers any other requester `UNSUPPORTED`, never with part of the data. A
  command record over 65535 bytes is refused at the sender (`ErrTooLarge`).
  Put data that large in an object.

## Unified panel model

**Every panel is the same kind of thing to the rest of the cockpit**, whether
it is a software GTN, a Pico switch panel, a legacy CSV panel, a MobiFlight
board, EFB output, or the sim connection itself. A panel is a descriptor plus
a set of labels, commands and objects on the bus. Nothing else about it is
visible, and nothing may depend on where or how it runs.

### The contract

```go
// package bus (as built; the legacy CSV transport stays in package panel)

type Panel interface {
    Descriptor() Descriptor
    // Run connects the panel to the bus through port and returns when ctx ends.
    Run(ctx context.Context, port Port) error
}

// Port is a panel's only way to reach anything: other panels, the sim, peers.
type Port interface {
    Addr() Addr
    Descriptor() Descriptor                                   // with its unit filled in
    Publish(l labels.Label, st Status, rec []byte, items ...[]byte) // signals
    Subscribe(ls ...labels.Label) <-chan Signal
    Latest(l labels.Label, src Addr) (Signal, bool)
    Command(ctx context.Context, to Selector, id labels.Cmd, rec []byte) (Result, error) // ack, retry, de-dup
    Serve(id labels.Cmd, fn func(Cmd) Result)                // commands it accepts
    Objects() Objects                                         // own, announce, fetch, downgrade
    Directory() Directory                                     // every panel, by address or role
}

// Optional, found by type assertion:
type Screen interface { Draw() image.Image }
type Input  interface { Key(name string, hold bool); Knob(name string, n int); Touch(x, y int); Drag(x, y, dx, dy int) }
```

How each kind of panel fits the contract:

| Kind | Where `Run` executes | Descriptor comes from |
|---|---|---|
| software panel (GTN, GNS, GDU) | in the instance | the Go package |
| native hardware panel (TinyGo Pico) | in a proxy in the host instance, forwarding frames over USB | the Pico, sent at identify |
| legacy CSV panel | in the CSV adapter in the host instance | a table keyed by the CSV panel name; unknown names get a generic `fshub.csv-panel` descriptor |
| adapter panel (MobiFlight, EFB out, X-Plane facade, FIX Gateway) | in the instance | the adapter |
| sim panel (`SIM#1`) | on the gateway instance only | built in |

Panels in the same instance still talk only through the `Port`. The in-process
bus delivers locally with no encoding, but follows the same rules. So a panel
behaves the same in one process, on another Pi, or on a Pico.

**The gateway becomes a panel.** The sim panel publishes the sensor labels,
serves `SIM_SET`, `SIM_INC`, `SIM_SET_STRING`, `SIM_CALC`,
`SIM_CALC_WATCH`, `NAV_SOURCE_SELECT`, `PROC_FETCH`, the EFB commands and
the instructor's `SIM_POSITION`, `SIM_PAUSE` and `SIM_FAILURE`, and owns the coupler. Winning the election
means "start the sim panel here"; losing it means "stop it". The election
logic and the sim logic stay separate.

### Descriptor

Published as an object, owned by the panel. Its hash goes in the host
instance's heartbeat, so peers fetch it only when it changes.

| Field | Example |
|---|---|
| type, type code | `garmin.gtn650`, 0x0102 |
| short name, unit | `GTN`, 1 |
| kind | software / hardware-native / hardware-csv / adapter / sim |
| implementation version | `fshub 0.14.0`, or `pico-audio 1.2.0` |
| protocol version | 1.3 |
| roles | `navigator`, `nav-source`, `crossfill:garmin.gtn` |
| publishes | labels and their maximum rates |
| subscribes | labels |
| accepts | commands |
| owns | object types and their schema versions (`fpl` v1–v2) |
| capabilities | strings such as `fpl.holds`, `xpdr.control` |

### Roles, not types

Panels find each other by **role** and **capability**, never by panel type.

- A GDU shows the flight plan of "the panel with role `nav-source` selected by
  `CDI_SOURCE`", not of "the GTN".
- The gateway couples to whichever panel is the selected nav source.
- Crossfill pairs panels that share a `crossfill:<family>` role.

So adding a new navigator (say a GNX 375 style unit) needs no change to the
GDU, the gateway or the GTN. It declares the same roles and publishes the same
labels.

### Panel registry: adding and removing panel types

```
panels/
  garmin/gtn650/      package gtn650: func init() { panel.Register(Type, New) }
  garmin/gns530/
  garmin/gdu/
  fshub/switches/     generic CSV and native switch panels
  adapters/efbout/  adapters/xplaneudp/  adapters/mobiflight/
  all/all.go          blank-imports every panel package
```

- **Adding a panel type** means:
  1. a new package under `panels/`;
  2. one line in `panels/all`;
  3. its type code, plus any new labels or commands, in the registry files.

  No other panel, the gateway or the bus code changes. If the panel needs data
  nobody publishes yet, it adds a new label, and whichever panel can produce
  it (usually the sim panel) adds a publisher. That is two small, separate
  changes.
- **Removing a panel type** means deleting the package and its `all` line.
  Its codes stay reserved in the registry forever and are never reused. Peers
  that used its labels see them go stale, which is the normal failure path,
  already handled with flags.
- **Third-party and experimental panels** use type codes and labels from the
  private range (0x8000–0xFFFF), so they never collide with official ones.

### Panel lifecycle at run time

1. **Appear**: a USB plug-in, opening a panel in the browser, a saved panel at
   start-up, or the sim panel starting on the gateway.
2. **Get an address**: the host instance proposes the panel's saved address,
   or the lowest free one, in its heartbeat. A clash goes to the lower
   instance id, and the loser picks again. This takes about a second; the
   panel may only listen until it is done.
3. **Describe**: its descriptor is announced. Peers fetch it and add the panel
   to their directory, so it shows on every instance's `/` page.
4. **Run**: publish, subscribe, serve.
5. **Leave**: on a clean exit (unplug, "Remove panel", shutdown), the host's
   next heartbeat drops it and peers mark it gone at once. On a crash, peers
   time it out after 4 s. Its address stays reserved for 10 minutes so it
   gets the same one if it comes back.

Panels are added and removed while everything runs. Nothing restarts.

## Protocol versioning and compatibility

**Goal: an fshub host or Pico firmware that is never updated keeps working
with newer hosts, and a new host keeps working with old ones.** Mixed
versions get the features they share, never breakage.

### What has a version

| Layer | Version | Changes when |
|---|---|---|
| frame | `frame version` + `header length` | The header layout changes. New fields are added *before* the header length, so old readers skip them. A new frame version is a last resort. |
| protocol | `major.minor` (starting at 1.0), in every frame (minor) and in heartbeats and descriptors (both) | **minor**: anything added (labels, commands, tags, object schemas, capabilities, flags). **major**: anything an old host would misread. |
| label record | none: append-only | A label's record only grows at the end. Missing trailing fields take documented defaults. New meaning = new tag or new label. |
| command | none: append-only | Same rule for its record. An unknown command gets ack status `UNSUPPORTED`. |
| object schema | per object type (`fpl` v1, v2, ...) | The schema changes. Owners can serve every schema version they know. |
| panel implementation | the app or firmware semver, in the descriptor | Anything. It doesn't affect compatibility; shown for support. |
| registries | the label, command, variable and panel-type tables | Entries are **only added**. A CI check compares each table against a committed lock file and fails if any existing entry changed or was removed. |

### Rules every reader follows

These are the PROTOCOL.md rules, applied everywhere:

- Skip unknown labels, tags, commands, flags and object types. Log them once
  at debug level; never treat them as errors.
- Read the fields you know from the start of a record, and ignore the rest.
- A missing field means its documented default, never garbage.
- Use **capabilities**, not version numbers, to decide whether to use a
  feature: "does the sim panel's descriptor list `cmd.nav_source_select`?",
  not "is it 1.3 or later?". Version numbers are for diagnostics and the
  major-version check.

### Rules every writer follows

- Keep publishing a label while anyone subscribes to it. Subscriptions are in
  heartbeats, so an old host's needs are visible. When a newer label replaces
  an older one, the producer publishes the old one too for as long as any
  instance subscribes to it. Demand-driven publishing already does this.
- **Object downgrade**: a fetch request says the highest schema version the
  reader knows (`fetch fpl max=v1`). The owner serves that version, leaving
  out what v1 can't express. For example, a v2 flight plan with holds is
  served to a v1 reader as v1 legs without the holds, marked `lossy`, so the
  old host shows "plan contains features not shown".
- Never send a command a target doesn't list in its descriptor. Fall back
  (for example `SIM_SET NAV_SOURCE` if `NAV_SOURCE_SELECT` is missing), or
  disable the feature in the UI with a reason.

### Major versions

We avoid them. When one is unavoidable:

- New hosts speak **both** the new major and the previous one (N and N-1) for
  at least 12 months. They answer each peer in the major that peer's
  heartbeat reports.
- Frames of an unsupported major are ignored, and the panel shows "fshub on
  <host> needs updating (protocol 1 vs 2)". It never crashes or misreads.
- Native Pico firmware states its major at identify. The host instance
  translates between the Pico's major and the network's, so an old Pico keeps
  working after every host is updated. **Legacy CSV panels are supported
  permanently** through their adapter. Their protocol is frozen, not
  versioned.

### Versions and the gateway

- Only an instance whose major matches the highest major among the cockpit's
  panels may claim the gateway. If it is older, it claims in compatibility
  mode and advertises its capabilities; newer panels then turn off the
  features that need what's missing.
- When two claims tie in the same slot, the higher protocol minor wins (more
  capabilities), then the lower instance id. "The first claim heard wins"
  still comes first, so there is still no flapping.
- The UI says which feature is limited and why, for example "VNAV coupling
  needs fshub ≥ 0.15 on the FS host".

### Testing compatibility

- **Golden corpus**: each release commits recorded frames, objects and
  descriptors under `bus/testdata/<version>/`. The current decoder must decode
  every older corpus with no errors and the expected values.
- **Forward fuzzing**: tests send frames with extra header bytes, unknown
  flags, labels, tags and commands, longer records and higher minors. Readers
  must accept them and ignore what they don't know.
- **Mixed-version integration**: CI downloads the previous two release
  binaries and runs them on one in-process network with the current build:
  election in both directions, a CSV panel, flight plan crossfill with
  downgrade, and failover.
- **TinyGo**: the Pico build is part of the same CI, so firmware and host
  can't drift apart.

## Commands issued by panels

Panels issue commands **only in response to a person** (a key, a knob, a
touch) or a rare event (an EFB request). Anything continuous, such as the nav
solution, steering or the CDI, is a **signal**, never a command.

That is why, for example, a navigator sends no "set heading bug" commands. It
publishes `GPS_STEERING`, and the gateway's coupler turns that into sim writes
locally on the FS host.

### Delivery rules

- Commands are unicast UDP to the target instance. They carry
  `{request id, gateway epoch, sender panel address, target}`. The target is a
  panel address or a role (`sim`, `nav-source`), resolved through the
  directory, so senders don't need to know which panel holds a role.
- The target acks with `{request id, status}`. The sender retries after 100 ms,
  up to 3 times.
- The target keeps the last 256 request ids. A retry of a command it has
  already carried out is acked again but **not carried out twice**. This
  matters for `SIM_INC`: one knob click must not tune twice. Request ids
  start at a random number in each process, so the commands of an instance
  that restarted are not taken for retries of its earlier ones.
- **Knob coalescing**: detents on the same knob within 30 ms are merged into
  one command with `n` steps. A fast spin becomes at most about 30 commands a
  second per knob, usually far fewer.
- Sim variables travel as a **stable 16-bit variable number** from a frozen
  table in `bus/labels`. `fs.Variable` IDs are assigned by declaration order
  (`id()`), so they shift whenever the list is edited and can't go on the
  wire. The name stays for logs and the CSV adapter.

### Catalog

**To the gateway (sim actions).** These three commands are generic, and they
are all that today's CSV panels can produce:

| Command | Fields | Issued by | Replaces / today |
|---|---|---|---|
| `SIM_SET` | var, index, float value | switch panels (lights, battery, alternator, magnetos, fuel pump, pitot heat, flaps, gear, parking brake, carb heat), AP panel (`AP_MASTER`, `AP_HEADING_HOLD`, ... `AP_FLC_HOLD`), radios (`COM_RADIO_STANDBY_SWAP`, `NAV_RADIO_STANDBY_SWAP`, `COM_RADIO_ACTIVE_TOGGLE`), GTN XPDR page (`TRANSPONDER`, `TRANSPONDER_IDENT`), throttle quadrant (`THROTTLE`, `MIXTURE`, `PROPELLER_PITCH`) | CSV `set` / `set_n`; `FSSet` in the former stand-alone unit commands |
| `SIM_INC` | var, index, signed steps (a whole number; less than one counts as one; at most 50) | knobs: `HEADING_BUG`, `AP_ALTITUDE`, `AP_VERTICAL_SPEED`, `BARO_SETTING_MB`, `NAV_OBS`, `ELEVATOR_TRIM`; GNS COM/VLOC knobs (`COM_RADIO_FREQ_WHOLE`/`_FRACT`, `NAV_RADIO_FREQ_WHOLE`/`_FRACT`); transponder digits | CSV `inc` / `inc_n`; `FSInc` in the GNS radio code |
| `SIM_SET_STRING` | var, index, string | GTN XPDR page (`TRANSPONDER_STATE`: STBY/ON/ALT) | CSV `set_s`; `FSSetString` in the former stand-alone GTN command |

**To the gateway (calculator code).** Complex aircraft keep much of their
cockpit in local variables (`L:`), panel events (`H:`) and input events
(`B:`) that no sim variable reaches. The sim panel runs gauge calculator code
(RPN) for them through the MSFS bridge (`msfs/bridge/PROTOCOL.md`,
"Calculator code"). Panels use `panels/simcalc`. With X-Plane, or MSFS
without the bridge, the sim panel answers unsupported.

| Command | Fields | Issued by | Notes |
|---|---|---|---|
| `SIM_CALC` | result kind (none, number, string), codes | MobiFlight mappings (`"calc"`, `"calc_inc"`, `"calc_dec"`); any panel through `simcalc.Exec` / `Eval` | Codes run in order in one sim frame, so a fast knob is one command. With a result kind it takes one code and the result carries its value. |
| `SIM_CALC_WATCH` | the sender's whole set of watches: id, kind, epsilon, code | panels through `simcalc.Client` | A lease: the panel sends its set every 3 s and the sim panel drops a panel's watches 10 s after its last one. A new gateway so rebuilds every watch within 3 s and holds nothing that can't be rebuilt. Panels watching the same code share one bridge watch. |

**To the gateway (avionics functions).** These have meaning beyond one sim
variable, so they are typed:

| Command | Fields | Issued by | Notes |
|---|---|---|---|
| `NAV_SOURCE_SELECT` | HSI (1/2), source: navigator panel address or VLOC | GDU CDI/source key, GNS CDI key, GTN CDI key | The gateway owns the coupler. It switches which navigator drives the sim GPS and sets `NAV_SOURCE`, then publishes `CDI_SOURCE`. This replaces the GNS's direct `FSSet(NavSource)`. |
| `PROC_FETCH` | airport ident | navigators (on the PROC page, on prefetch near an airport, on destination change) | The reply is an object (procedures for that airport), fetched over TCP. It replaces each navigator's own `simnav.Fetcher`. A few per minute at most. |
| `WAYPOINT_FIND` | ident, aircraft position (JSON) | navigators and displays, as an ident is spelled and on Enter, when their own database lacks it | The ack holds up to 12 waypoints with that ident, nearest first, or the first one that starts with it. They come from the gateway's world lists, in the simulator or in its cache. It needs only UDP, so it works before the lists have reached a host, and when they can't. |
| `EFB_ROUTE_RESPONSE` | EFB request id, route | the nav source navigator | The answer to an `EFB_ROUTE_REQUEST` event (below). |

**From the gateway to panels (events).** These are rare, so they are sent as
commands to give them an ack:

| Command | Fields | Sent to | Notes |
|---|---|---|---|
| `EFB_ROUTE_OFFER` | route, source (broadcast or query) | the nav source navigator | "Send Route To Avionics" pressed in the MSFS EFB. |
| `EFB_ROUTE_REQUEST` | EFB request id | the nav source navigator | "Sync Route From Avionics" pressed. |
| `MESSAGE` | text, severity | a panel or all | For example "Flight plan sent to EFB". |
| `SIM_CALC_VALUES` | watch id, number, string; repeated | the panel that set the watches | Changed values, and the current value of each new watch. At most one in flight per panel; changes in the meantime merge into the next, so the latest value always arrives. The panel lists it in its descriptor's accepts (`simcalc.Describe`). |

**Panel to panel.**

| Command | Fields | Issued by | Notes |
|---|---|---|---|
| `KEY` | key, press/hold | a hardware bezel (Pico) | Drives a software panel on another host: a physical GTN bezel on host A operating `GTN#1` on host B. |
| `KNOB` | knob (large/small), steps | a hardware bezel | Coalesced as above. |
| `PANEL_SETUP` | unit number, crossfill on/off, nav source default | a panel's own setup page, or the instructor | Replaces config files. |
| `FAIL` | target panel, label or "all", status (Failure Warning / No Computed Data / Normal) | instructor | Failure training. |
| `SIM_POSITION` | latitude, longitude, altitude, true heading, airspeed (0 = keep) | instructor | Moves the user aircraft, in flight. The sim panel accepts it only when its simulator can (`fs.Positioner`, capability `sim.position`), and refuses a move that would leave the aircraft below 50 kt: an airspeed under that, or "keep" while the aircraft is slower. |
| `SIM_PAUSE` | paused or resumed | instructor | Pauses the simulator. Capability `sim.pause` (`fs.Pauser`); `SIM_INFO` `Paused` shows the state. |
| `SIM_FAILURE` | failure number (`SimFailureNames`), engine number, failed or restored | instructor | Fails a system in the simulator itself, unlike `FAIL`, which flags a panel's labels. Capability `sim.failure.<name>` per failure the simulator supports (`fs.FailureSetter`); the sim panel then publishes `SIM_FAILURES`, the failures in effect. |

**Not commands:**

- Flight plan, user waypoint and setting changes are **object announces**
  (one frame per change), and peers fetch the object.
- Heartbeats, claims and USB subscriptions are bus management.

### Typical command load

| Situation | Commands per second |
|---|---|
| Cruise, hands off | 0 |
| Pilot spinning the heading bug | up to ~30 (coalesced), plus acks |
| Tuning COM on a GNS, flipping switches before take-off | 2–10 |
| Flight plan edit (several fixes) | 0 commands; 1 announce and 1 TCP fetch per peer per change |

## Traffic budget: will the network be too chatty?

**No, on a wired LAN.** On Wi-Fi it needs the measures below.

The costs per frame come from the layout above, with one fixed-layout record
per label (not one record per field). Each packet carries about 66 bytes of
Ethernet, IP and UDP overhead.

| Producer | Labels and rates | Packets/s | Bytes/s on the wire |
|---|---|---:|---:|
| Gateway | `ATTITUDE` 50 Hz, `AIR_DATA` 20, `GPS_POSITION` 10, `NAV_RECEIVER` 10, `AP_STATE` 10, `COM_NAV` 5, `XPDR` 5, misc 1 Hz | ~115 | ~13 KB |
| Each navigator | `NAV_SOLUTION` 5, `VERT_SOLUTION` 5, `GPS_STEERING` 10, alerts and announce 1 | ~22 | ~2.6 KB |
| Each GDU | `CDI_SOURCE` 5, heartbeat-level state | ~6 | ~0.7 KB |
| Each instance | heartbeat 2 Hz | 2 | ~0.6 KB |
| Each Pico | its switch state, on change plus 1 Hz | ~1–5 | ~0.1–0.5 KB |
| Commands | as above | 0–30 | ≤ 3 KB |

**Example cockpit**: FS host plus 3 Pis (4 instances), `GTN#1`, `GNS#2`,
`GDU#1`, `GDU#2`, 4 Picos. That comes to about **25 KB/s (0.2 Mbit/s) and
~250 packets/s** in total.

- Pi 3 Ethernet (100 Mbit): **0.2%** of the link. Decoding 250 small packets a
  second is well under 1% of one Pi 3 core.
- USB to a Pico: the host instance forwards only the labels that Pico
  subscribed to. An audio or radio panel needs `COM_NAV` and `AP_STATE`, about
  15 frames/s (~1.5 KB/s) over a 12 Mbit/s link.
- For comparison, X-Plane's own UDP data output is routinely run at 20–99 Hz
  per data group.

**Wi-Fi is the one real risk.** Wi-Fi sends multicast at the lowest basic
rate, often 1–6 Mbit/s and with no retransmission. At 1 Mbit/s, 250 multicast
packets a second could take up roughly a quarter of the airtime. Measures, in
the order they will be built:

1. **Only send what someone uses.** Each instance's heartbeat lists the labels
   its panels subscribe to. Producers skip labels nobody wants, apart from a
   1 Hz keep-alive. With no GDU in the cockpit, nobody needs 50 Hz
   `ATTITUDE`, and gateway traffic halves. Navigators use only
   `GPS_POSITION`, `MAG_VAR` and `AIR_DATA` (altitude).
2. **Send on change, with a ceiling and a floor.** Each label has a maximum
   rate (above), a minimum rate (1 Hz) and a deadband: attitude ±0.05°,
   position 1 m, altitude 1 ft. On the ground or parked, almost everything
   drops to 1 Hz. The exception is flight data someone uses (priority 2 and
   above): it is sent again at 2 Hz, so a short stall does not make an
   autopilot take the attitude as lost.
3. **Batch per tick.** Labels from one panel that are due in the same 20 ms
   tick go in one datagram, up to 1200 bytes. That cuts gateway packets from
   ~115/s to ~50/s.
4. **Unicast relay on Wi-Fi.** An instance whose interface is wireless asks
   the gateway for unicast delivery instead of multicast. Unicast Wi-Fi runs at
   full rate with link-layer retries. This reuses the relay that already
   exists for blocked multicast.

## Hardware panels: one protocol or two?

**Recommendation: unify on fsbus at the message level, keep separate link
layers, and keep CSV as a legacy adapter.**

### Today

A Pico sends `set_n,<var>,<idx>,<val>` and subscribes to notification
groups. That ties every hardware panel to the old `fs.Variable` names and to
the old process that holds the sim connection.

### Unified model

A hardware panel is a **panel on the bus**, just like a software panel:

- it gets a panel address and name, and publishes a descriptor (see "Unified
  panel model");
- it publishes labels (switch and encoder state, or commands);
- it subscribes to the labels it shows (annunciators, 7-segment frequencies).

The host instance is a **router**, like a CAN-to-Ethernet gateway. It forwards
frames between the USB link and the network, filtered by what the Pico
subscribed to, so a Pico never sees 50 Hz attitude it doesn't use.

| Link | Framing | Used by |
|---|---|---|
| network | UDP datagram = one frame | instances |
| USB serial (CDC) | the same frame, COBS-encoded with CRC-16 and a `0x00` delimiter. This replaces CSV, newline and crc8. | native Picos (new firmware) |
| in-process | Go channel | panels inside one instance; tests |

### Detection

The identify step in `panel/panelctxt.go` already sends `panel` and waits for
a reply. Extend it:

- a reply starting with `panel,` → **legacy CSV panel**;
- a COBS frame with magic `FB` → **native panel**.

Both kinds can run at the same time, on the same host or different hosts.

### Legacy CSV adapter (in every instance)

- `set_n` / `inc_n` / `set_s` → a `SIM_SET` / `SIM_INC` command to the
  gateway. The command carries the `fs.Variable` name and index, so nothing
  in the sim layer changes.
- `notification,<group>` → the adapter subscribes to the matching labels and
  turns them back into today's CSV notification lines (`CoreInstruments.ToMsg`
  and the others).
- Result: existing Pico firmware works **plugged into any fshub host**, not
  just the FS host.

### Why unify

- One label table describes the whole cockpit, so a hardware GTN bezel and a
  software GTN screen are interchangeable.
- Hardware panels can talk to software panels directly. For example, a
  hardware audio panel lights its COM2 annunciator from `GDU#1`, with no
  special sim variable in between.
- The instructor panel and failure injection cover hardware panels too.

### Firmware (TinyGo)

Pico firmware imports `bus/codec` and `bus/labels` directly: one source of
truth, and no copying as is done with `fs/proto.go` today. These packages must
stay free of dependencies, reflection, `fmt` and maps on the hot path, and must
encode into caller-supplied buffers without allocating. A
`tinygo build -target=pico` step in CI enforces this.

## Prior art: adopt or adapt?

Reviewed 2026-11-24. The question: should fsbus be replaced by an existing
protocol, so existing panels and tools would work with fshub directly?

| Protocol | What it is | Fit as the fshub bus | Interop value | Verdict |
|---|---|---|---|---|
| **X-Plane UDP** (`BECN`, `RREF`, `DREF`, `CMND`, `DATA`) | The sim's own API: subscribe to dataref floats, write datarefs, run commands, find X-Plane by its beacon. | Poor. It connects a client to one sim, with no peers, no panel identity, no acks (`DREF` writes are fire-and-forget) and floats only. Its vocabulary is X-Plane dataref names, which MSFS doesn't share. | Medium. Many hobby tools speak it. fshub already uses it to reach X-Plane, and already sends `BECN` and `DATA` for EFB apps (`panels/adapters/efbout`). | **Adapt.** Keep it as a sim connector. Add an optional *X-Plane UDP facade* on the gateway so X-Plane-UDP tools also work with MSFS through fshub. |
| **X-Plane Web API** (REST + WebSocket, 12.1.1+, port 8086) | A newer X-Plane interface: dataref subscriptions and commands. | Not a bus. It is a sim API. | None for panels. | **Adapt.** Consider it later for the gateway's X-Plane connector. |
| **DCS-BIOS** | DCS World cockpit export. Multicast 239.255.50.10:5010; Arduino panels on serial through a bridge. | It is the closest architecture to ours, but the state is a memory map specific to each DCS aircraft, and it targets DCS, not MSFS or X-Plane. | None for MSFS or X-Plane panels. | **Learn from it.** Multicast broke on some Windows firewall and antivirus setups, and users were sent to TCP or unicast. That confirms our unicast fallback and the installer firewall rule. |
| **CANaerospace** (free to use) / **ARINC 825** (derived from it) | Real avionics higher-layer protocols on CAN, also used to connect simulator cockpits to host computers. | Good on meaning: standard identifiers, message types, node services. But it is built around 8-byte CAN frames, so flight plans and procedures don't fit. Few hobby panels use it. | Low (a few A320-style home cockpit modules). | **Borrow.** In phase 1, check its identifier table and data types. Where one matches a signal, use its number and units, giving the "real avionics" flavour for free. Keep our framing. |
| **CAN-FiX + FIX Gateway** (MakerPlane, open, GPL v2) | An open CAN protocol for experimental-aircraft avionics. A Python data broker (FIX Gateway) feeds pyEfis displays on a Pi. | Its broker model matches our gateway, but it is built on CAN frames, and the broker is Python and needs setup. | Low to medium: pyEfis and maker avionics. | **Optional adapter later.** A FIX Gateway client could bring pyEfis displays into the cockpit. Protocol-level interop only, so the GPL code isn't linked into fshub. |
| **Cyphal** (formerly UAVCAN v1, open, MIT) | A modern CAN-like publish/subscribe protocol with services, heartbeats, plug-and-play node ids, and transports for CAN, UDP multicast and serial. | **Technically the closest match**: everything fsbus does except sim-specific objects. But there is no Go or TinyGo implementation (only C, Python and Rust libraries), the spec is large, and its UDP transport is still being argued over. | **None**: no flight sim panels speak it. | **Borrow ideas, don't adopt.** It confirms our design (heartbeat with health and mode, automatic node ids, COBS serial framing). Adopting it costs a full implementation and gains no existing panels. |
| **MobiFlight** | The biggest hobby panel ecosystem. Arduino and Pico 1 firmware with generic devices (buttons, encoders, LEDs, 7-segment displays), configured from a Windows-only Connector app. | Not a bus: it is a USB board protocol plus a Windows app that holds every mapping. | **High.** Many users already have MobiFlight boards. | **Adapter, later.** Let fshub hosts accept MobiFlight-flashed boards over USB, as the Connector does, and map their devices to fsbus commands and labels. Mapping needs a small UI, so it isn't zero-config. Plan it after native Pico panels. |
| **Air Manager / Air Player** (Sim Innovations) | Commercial instrument panels, with Air Player on a Pi. | Closed and proprietary. | None available. | **Ignore.** It is the commercial counterpart of this design. (Not re-checked in this review.) |
| **ForeFlight simulator UDP** (`XGPS`/`XATT`/`XTRAFFIC`, port 49002) and **GDL 90** (Garmin's published spec, port 4000) | How EFB apps take position, attitude and traffic from simulators and ADS-B boxes. | Not a bus. These are output formats. | **High.** ForeFlight, Garmin Pilot and others on tablets in the cockpit. | **Adapt, early.** Gateway output: `XGPS`/`XATT` once a second (alongside today's X-Plane `DATA`), then GDL 90 for traffic. Use 49002, not 4000, for sim data, because ForeFlight takes port 4000 traffic as a GDL 90 hardware device. |
| **MQTT / NATS / DDS** | General-purpose pub/sub. DDS is used in real avionics (FACE). | They need a broker (MQTT, NATS) or are heavy (DDS). No TinyGo on the Pico. No sim panels use them. | None. | **No.** |

### Conclusion

**Keep fsbus as the internal bus, and get interoperability with adapters at
the edges.** No existing protocol meets all of these at once:

- TinyGo on a Pico;
- automatic gateway election;
- flight plan objects;
- MSFS and X-Plane neutral;
- a panel ecosystem that would plug in directly.

The ones whose design fits best (Cyphal, CANaerospace) have no flight sim
panels to interoperate with. The ones with real ecosystems (MobiFlight,
X-Plane UDP, EFB formats) are sim APIs or device protocols, not peer buses.
Adapters capture their value without limiting the bus.

Adapters, in order of value against effort:

1. fshub CSV (already planned, phase 3).
2. EFB output on the gateway: `XGPS`/`XATT` and today's X-Plane `DATA`, then GDL 90 traffic.
3. X-Plane UDP facade on the gateway (`RREF`/`DREF`/`CMND` served from fsbus).
   It is for making MSFS look like X-Plane, so it does not start on port
   49000 while X-Plane runs on the same host, and stops if X-Plane starts
   later. Windows let it bind beside X-Plane, and then it answered the
   gateway's X-Plane subscriptions and took its AP writes as pilot input.
   The gateway's X-Plane link also sends to X-Plane's own address once
   X-Plane has answered its version probe, and takes `RREF` and `DATA` only
   from there, so a facade elsewhere on the LAN can't do the same. The EFB
   output broadcasts `DATA` to port 49002, where the link listens; read as
   X-Plane's, it made the heading flip to -999 even with X-Plane paused.
4. MobiFlight board host.
5. FIX Gateway bridge.

## One binary, any role

```
fshub                      # zero-config: discover, elect, host USB panels (CSV or native);
                           #   on a Pi with a screen, show the saved panel or the system screen
fshub -panel gtn625        # also run a software panel here (on this host's screen if it has one)
fshub -web :8700           # serve the browser pages on another port
fshub bus dump             # tool: watch frames, the instance table and the election
```

- **Panel registry**: see "Unified panel model". `cmd/gns` and `cmd/gtn`
  became `panels/garmin/gns530` and `panels/garmin/gtn625`, and are removed.
- **Display backends**:
  - `browser`: the HTTP server and `screen.png`, sending frames only on
    change (the page polls; `webscreen`). See the browser page below.
  - `fb`: Linux framebuffer or DRM for output and evdev for touch, so a Pi
    needs no Chromium. The renderer is already pure Go.
  - `window` (built 2026-11-28, `display/window_windows.go`; Linux
    desktops 2026-12-10, `display/x11window.go`): a panel in its own
    desktop window, drawn with plain Win32 calls on Windows and a pure-Go
    X11 client on Linux (no cgo, no new module).
    - Turning a panel on opens its window on the panel's own host, and
      closing the window turns the panel off. There is no panel that is on
      with its window closed. See "The system screen" below.
    - The window shows the panel's bezel with its keys and knobs
      (`panels/face`, below) unless "Screen only" is ticked: in the
      window's menu (its title bar icon, or a right-click anywhere in it)
      and as the panel's Bezel tick in the settings. It is off by default and saved per panel
      type; ticking it leaves the bare screen, for a monitor behind a
      hardware bezel. The panel's browser page follows the same tick
      without a reload: each frame's reply carries the size of what it
      shows (`app.SizeHeader`). Nothing opens in the browser by itself.
    - "Always on top" keeps the window above other programs' windows, so a
      panel can sit over the simulator's. It is a tick in the window's menu,
      beside the panel's switch in its host's list on the system screen,
      and in the settings (one table of the panels, with a column for each
      tick), off by default and saved per panel type. On Linux the window manager decides whether to honour it. A
      simulator in exclusive full screen can still cover the panel.
    - The screen keeps the unit's own pixel size (GTN 600 x 266, GNC 355
      600 x 195, GNS 530 320 x 234, GDU 1210 1280 x 800) with or without
      controls. The bezel is outside it, so a window opens at the screen
      plus its bezel (GTN 870 x 348, GNS 440 x 300) at 100% desktop
      scaling, and turning controls on or off grows or shrinks the window
      by the bezel only. A window the user has resized keeps its size,
      and the panel is drawn to fit it.
    - The mouse is touch. The wheel turns the knob under the pointer (the
      ring under it; Shift turns the other ring). Keyboard keys follow
      each face's `Keyboard` map (arrows turn the knobs, Enter pushes).
      F11, also in the window's menu, toggles full screen on the window's
      monitor, and Esc leaves it.
    - Where each window is, is saved per panel type, so the panels that
      are on come back there at the next start with no flag. A window
      saved on a monitor that is gone opens where Windows puts it, and a
      large panel starts within the desktop.
    - A panel with sounds (`bus.Speaker`, the GDU 1210's aural alerts,
      the G5's altitude tone) plays them while its window is open (built 2026-12-16,
      `app.windowSounds`, `sound/`): the tone and the spoken messages
      that come after the window opened, one after another. "Sound" in
      the window's menu turns them off, saved per panel type; it is on
      by default. On Windows the tone goes through winmm and the voice
      through SAPI; on Linux through the players on the PATH (paplay,
      pw-play or aplay; spd-say, espeak-ng or espeak), silent if none.
    - Not done: a window cannot show a panel that runs on another host
      (the mirror is for the Pi's screen only), and the Pi's own screen
      plays no sounds.
  - **The system screen** (built 2026-12-16, `app/sysui` draws it,
    `app/system.go` reads the bus for it): one screen, the same on every
    host, showing the whole cockpit: the simulator and whether it is
    connected, the gateway with its sensors, the bus, and a row for each
    host with the panels that are on. It is drawn in Go, opens in its own
    window at start, and is what a Pi's screen shows until a panel is
    turned on for it. Starting fshub again on the same computer raises the
    window of the one already running (`POST /system`, loopback only).
    - Each instance's cockpit panel publishes the object `host`
      (capability `host.panels`): the panel types it can run, which are
      on, and the FAILs in force on its panels. It is sent on a change and
      every 10 s, so a restarted instance is heard.
    - `PANEL_POWER`, `PANEL_RAISE` and `DEMO_AIRCRAFT`, sent to a host's
      cockpit panel, turn a panel on or off there, bring its window
      forward, or start and stop the demo aircraft. An instance without
      the capability is listed, but its panels can't be switched.
    - Sensors fail with `SIM_FAILURE`, offered only when the sim panel has
      the capability, or with `FAIL` on the panel that publishes the data.
      A panel is shown as affected when its descriptor subscribes to the
      failed data. A panel failed as a whole (`FAIL` on label 0) has a
      dark screen until it is restored.
    - Not done: the temperature probe, the magnetometer, the COM radios
      and the transponder can't fail on their own. The displays don't
      check the status of that data yet.
    - **Settings** (built 2026-12-16, `app/settings.go`, drawn by
      `app/sysui/settings.go`) replaced the browser's Flight, Setup and
      Status pages. Regrouped 2026-12-31: the
      pages of the whole cockpit come first, then a page for each host, then
      the status.
      - **Home**: the home airport, and how the navigators work together.
      - **Systems**: which panel is on which system, and which sensor each
        panel reads.
      - **Simulator**: the connection, the aircraft profile and the MSFS
        bridge.
      - **Data**: the data the panels use, with the terrain settings.
      - **Services**.
      - **A page for each host**: Display (screen, bezels, always on top),
        Controls (RealSimGear, USB devices), and Stop fshub.
      - **Status**: the hosts, everything on the bus, and each host's load
        and memory.

      Home, Systems, Data and Services edit the cockpit profile, through
      this instance's cockpit panel. What the Simulator page and the status
      say of a host comes from that host: a section of its `settings` object
      names its page (`Page`), and an older fshub shows it on the host's own
      page.
      - A host's cockpit panel publishes its settings as the object
        `settings` (capability `host.settings`) and takes `HOST_SETTING`
        with the setting's id and new value as JSON. The object says how
        each setting is shown (text, switch, choice or action), so a host
        can show and change settings it does not know. It is compared
        every 2 s and sent on a change; the load and memory figures in it
        are read every 10 s.
      - Looking at the settings never opens the terrain cache or waits
        for navigation data to load.
      - The list of an MSFS 2024 aircraft's input events, for writing an
        aircraft profile, is saved as `input-events.txt` in the profile
        folder of the gateway.
      - The browser now only shows panels: `/` links to the pages of the
        panels that are on and to the other hosts, and changes nothing. A
        host with no screen is set from another host.
    - Small pictures of another host's panels assume it serves on port
      8600.
  - `panels/face` (built 2026-11-28): a panel's bezel described in Go
    (keys, knobs, lettering, the screen's place) and drawn live with
    `gns/gfx` at the size it is shown, so it stays sharp and a pressed key
    shows. A face is scaled so its screen area is exactly the panel's own
    screen (`Face.PixelSize`): the screen is drawn without resampling and
    a touch lands on the same screen pixel as without the bezel. Clicks,
    the wheel and keyboard keys on it become the panel's own `Key` and
    `Knob` calls, with its bus command names and long presses. Each panel
    type with a bezel registers its face from its own package (GTN 625,
    GTN 635, GNC 355, GNS 530, GDU 1210, GI 275); the GNS 530's is read
    from its `layout.json`. Panels that draw their whole front (the audio
    panel, the Demo Aircraft window, the autopilots) have none. The face is
    the only drawing of a bezel: the window, the Pi and the browser all
    show it.
  - The browser page (rebuilt 2026-12-14, `app/facepage.go`): one page
    for every panel with a screen, at `/panel/<key>/`. It shows the same
    picture as the panel's window, the panel inside its face, or the
    screen alone with "screen only", and sends the pointer, the wheel and
    keyboard keys the way `display.Run` does for a window (press: Touch;
    move while pressed: Drag; let go: Release). It is for a device that
    cannot run fshub, such as a tablet or a phone, and for opening a panel
    from another computer. A new panel type gets it with no code of its
    own. A panel with sounds (`bus.Speaker`, the GDU 1210's aural
    alerts) gets a sound switch on the page. No panel has a
    page of its own: the two instructor panels that did are one panel with a
    screen now (`panels/instructor`). The per-panel
    pages with SVG bezels that came before it were removed, so a bezel is
    no longer written twice.
- **Pi**: `GOOS=linux GOARCH=arm GOARM=7`, one static binary, a systemd unit
  and a ready-made SD image. Render only on change, capped at 10–20 fps.
  Profile the map pages early on a Pi 3.

## Build plan (revised)

Each phase leaves something working.

1. **`bus` core**: TinyGo-safe frame codec (with a `tinygo build -target=pico`
   check in CI), label table and frozen sim-variable numbers, in-process and
   UDP multicast transports, heartbeat and instance table, signal staleness,
   per-label send rules (on change, max and min rate, deadband, batching),
   subscription lists in heartbeats, commands with ack, retry and
   de-duplication, and `fshub bus dump` with per-label rate and byte counters.
   Also the **panel contract** (`Panel`, `Port`, descriptor, directory,
   address allocation, role and capability lookup, the registry) and the
   **versioning machinery**: header length, protocol major.minor, registry
   lock files with the CI check, the first golden corpus (`bus/testdata/1.0/`)
   and the forward-compatibility fuzz tests. Tests run over the in-process bus
   with loss and reordering.
2. **Gateway election and the sim panel**: the follower → candidate → gateway
   state machine, epochs, step-down, and the sim panel (`SIM#1`) built on
   `msfs.NewFS2020` and `xplane.NewXplane12Handler`. The election only starts
   and stops the sim panel. The sim panel publishes sensor labels and serves
   `SIM_SET` and `SIM_INC`. Test it with fake sims that
   connect and disconnect, several instances in one test, and simulated
   network splits.
3. **Hardware panel host everywhere**: move USB enumeration and identify out
   of `controller` into every instance. Add the CSV adapter (commands to the
   gateway, labels to notifications). **Milestone: today's Picos work plugged
   into any fshub host.** TCP :8080 stays on every instance for
   `cmd/tcppanel`-style tools.
4. **Software panels on the bus**: `netSource` for GTN and GNS, the single
   coupler moved to the gateway, nav source selection. **Milestone: a GTN on
   a Pi flies the sim.**
5. **Objects and automatic pairing**: flight plan serialisation, the unit
   hooks (`OnFlightPlanChanged`, `ApplyRemoteFlightPlan`), versioned fetch,
   automatic unit numbering and crossfill pairing, nav data shared between
   peers by hash. **Milestone: GTN#1 and GNS#2 edit the same plan live.**
6. **Zero-config app and Pi**: bare `fshub` start-up, first-boot picker,
   framebuffer and evdev backend, multicast fallback and gateway relay,
   Windows installer firewall rule, Pi image.
7. **Native fsbus over USB**: COBS link, router subscription filtering, a
   TinyGo firmware library and an example Pico panel. CSV stays supported.
8. **More panels**: GDU PFD/MFD, radios, audio panel, autopilot controller,
   instructor station with failure injection.
9. **Interop adapters** (any time after phase 2; they only need the gateway
   and the bus):
   - EFB output (`XGPS`/`XATT`, GDL 90);
   - X-Plane UDP facade;
   - MobiFlight board host;
   - FIX Gateway bridge.

Phases 1–3 come first because they take the most risk out (election,
discovery, existing hardware), and they deliver value before any software
panel moves onto the network. From the first release on, the
mixed-version CI job runs the previous releases against the current build.
Release 1.0 is the compatibility baseline.

## Decisions (2026-11-24)

1. **Pico firmware is TinyGo.** There is one codec, `bus/codec`, written in Go
   and imported by both the app and the firmware. No C version. The CI build
   compiles `bus/codec` with TinyGo for the Pico target, so nothing that
   TinyGo can't handle gets in.
2. **An fshub instance must run on the FS host.** Only instances that find a
   *local* sim become candidates. Instances on other hosts never try to
   connect, they only follow. The election is still needed, because two
   instances can run on the FS host and because restarts and sim crashes must
   hand over cleanly. Remote sim connection is out of scope.
3. **Browser panels are on by default.** Every instance serves HTTP on port
   8600:
   - `/` links to the pages of the panels that are on, and to the other
     hosts (revised 2026-12-16: turning panels on and the settings moved to
     the system screen);
   - panels are not added. Every panel type with a screen or a page is
     listed on each instance and starts the first time it is opened (in a
     browser, on the host's screen, or by a bezel that drives it). It then
     stays on, across restarts, until turned off. (Revised 2026-11-26, R1:
     it was on by default everywhere, which ran every navigator on every
     instance, the gateway included.);
   - services with nothing to look at (EFB output, the X-Plane facade, the
     FIX Gateway feed) are off by default. They run only on the gateway,
     because they send the simulator's data to other programs. (Revised
     2026-12-27: their switches are in the cockpit profile, so any host
     shows and changes them, with or without a gateway, and a new gateway
     runs the same ones; `app/services.go`.);
   - every panel with a screen has one browser page, the same for every
     panel type: its face and screen as drawn in Go, the same as its
     window (revised 2026-12-14; each panel type had its own page and
     SVG bezel before).

## Revision (2026-11-26)

Status: **built, except where a phase says otherwise** (see "Build plan
for this revision": R6 is partly built, and R4 and R5 each leave one step
open). Sections 1 to 5 below are the proposal as written. Each phase's
"Built" note says where the code differs from it. This section comes from
a read-only review of the design above and the code as built. The bus model stays: one `Port`
per panel, signals, objects and commands, roles over types, append-only
registries, a gateway that holds no state. The changes are in what sits on
top of it.

Run the untested items first (multicast on a real LAN, a Raspberry Pi, a
live simulator session). The results may reorder this list.

### Goals this revision serves

- Work with both MSFS and X-Plane, with the same features where the
  simulator allows.
- Keep adding panels, to emulate different aircraft.
- Many instances, each with its own screen, all seeing the same aircraft
  data.
- A gateway that costs the simulator as little as possible, however chatty
  the panels are.
- Several panels of the same function that either cooperate or stay
  independent, by a clear rule.
- Room for heavier panels (terrain, traffic, weather, charts).
- Data from several sources: open data, the simulator, the user's files.
- Fidelity close enough for flight training.

### 1. A lean gateway

What the code does today:

| Finding | Where |
|---|---|
| Simulator subscriptions are fixed. MSFS data is requested every 4th or 8th visual frame whatever anyone needs. The subscription list in heartbeats gates network sends only, never the simulator. | `msfs/msfs.go` (`requestVarsForUserAircraf` calls) |
| The sim panel polls the handler and encodes every label at 50 Hz, wanted or not. | `panels/sim/sim.go` `Run` |
| There is no deadband. `Publish` marks a label dirty on any byte change, so float noise keeps fast labels at their maximum rate. Measure 2 of "Traffic budget" is not built. | `bus/port.go` `Publish` |
| Every panel type with a screen runs on every instance by default, the gateway included. Each navigator computes at 5 Hz, publishes a solution and joins crossfill. Four instances means four of each navigator type, all listed as nav sources. | `app/panels.go` `Enabled` |
| Writes go straight to the simulator. Knob coalescing exists only in the RealSimGear adapter. | `panels/sim/sim.go` `simSet`, `simInc` |

Changes:

- **Demand reaches the simulator.** The sim panel works out which data
  groups and rates the subscribed labels need, and subscribes to the
  simulator for those only. With no GDU in the cockpit, nothing asks the
  simulator for attitude at frame rate.
- **Publish on events.** The handler tells the sim panel when a group
  changed; the sim panel stops polling at 50 Hz.
- **Deadband per label.** Add it to the label table (attitude 0.05°,
  position 1 m, altitude 1 ft, as "Traffic budget" already says) and apply
  it in the scheduler, before the dirty flag.
- **Coalesce writes in the sim panel.** Steps to the same variable within
  30 ms merge into one write. Sets to the same variable keep only the
  latest. This protects the simulator from any panel, not just the ones
  that coalesce themselves.
- **Start a panel only when it is used.** A panel runs when a screen or a
  browser shows it, or when the cockpit profile (below) lists it. The
  instance on the FS host then runs the sim panel and little else, with no
  flag to set.

### 2. Cockpit profile: the installation

Two things are implicit today:

- **Cooperation.** There is one crossfill group, `crossfill:garmin`, with
  an on/off per panel (`panels/navbus/crossfill.go`). Nothing says which
  navigator owns COM 1, or which feeds HSI 2.
- **Sensor sources.** Panels call `Latest(label, 0)`, meaning "the newest
  value from any panel", in about 30 places. That works only while one
  panel publishes each label.

A real aircraft settles both in its installation: the wiring and the
configuration pages. fshub gets the same thing as a **cockpit profile**.

- It is a bus object, versioned like the flight plan (Lamport counter,
  instance id). Every instance keeps a copy on disk, so the gateway still
  holds nothing.
- It lists:
  - the panels in this cockpit, with their unit numbers;
  - bindings: which GPS, air data and attitude source each panel uses, and
    which COM and NAV radio each navigator owns;
  - crossfill groups, each with a mode (below);
  - the nav source for each HSI;
  - the services that are on (EFB output, FIX Gateway);
  - the home airport (Home page of the settings; YSBK until set), which every navigator looks from
    when an ident has duplicates and there is no position (`app/home.go`);
  - the terrain settings (Data page): whether tiles are downloaded, and how
    much each host keeps (`app/terrain.go`). Each host has its own tiles.
    With none in the profile the gateway puts its own there. **Clear** is not
    in the profile: it is a `HOST_SETTING` to each host on the bus, so a host
    that is off keeps its tiles.
- With no profile, fshub generates one that matches today's behaviour:
  every navigator in one group, `#1` as nav source. It stays zero-config.
- It is edited from a panel's setup page or the instructor panel, through
  `PANEL_SETUP`. No config file.

**Crossfill modes**, per group:

| Mode | Meaning |
|---|---|
| independent | Each unit keeps its own plan and is activated on its own. |
| shared plan | The units share the active plan, user waypoints and the settings a real crossfill carries. This is today's behaviour. |
| repeater | One unit shown on two screens. The second screen is a remote display and bezel, not a second unit. |

For training, the default for a group of one family follows the real
units. A mixed group (GTN with GNS) is allowed and marked as not realistic.

**Sensor panels.** Split the sim panel's output into virtual sensor panels
hosted on the gateway: `GPS#1`, `ADC#1`, `AHRS#1`, and `#2` units where the
aircraft has them. They take the simulator's values and publish the same
labels as today.

- A panel binds to a source by role and unit, from the profile. `Latest`
  with address 0 means "my bound source", not "anyone".
- Failure training becomes real: fail `AHRS#1` and the PFD flags attitude
  while the standby still works. Reversion is a change of binding.
- The cost is small. The sensor panels run in the gateway's process and
  use the in-process bus.

**Sample time.** Append the simulator's time of the sample to
`GPS_POSITION`, `ATTITUDE` and `AIR_DATA`. Today `Signal.At` is the time of
receipt, so a display cannot interpolate and two panels can disagree
slightly. This is an appended field; old readers ignore it.

### 3. Simulator neutrality

MSFS types reach above the sim panel today:

- `panels/navbus` and `gns/simnav` import `msfs`.
- `PROC_FETCH` answers with MSFS's raw facility data (JSON).
- The world airport list and `SIM_CALC` exist for MSFS only.

So a gateway on X-Plane has no procedures from the simulator and no way
into a complex aircraft. As a stopgap, each navigator's host reads the
procedures of the X-Plane installed on that host (`navdb.XPlaneCIFPDir`,
see `gns/README.md`); a navigator on a host without X-Plane still has none.

Changes:

- **A neutral facility schema.** Define fshub's own records for airports,
  navaids and procedure legs, as an object schema on the bus. The gateway
  converts to it, with one provider per simulator. Navigators stop
  importing `msfs`. The X-Plane provider reads the user's own X-Plane
  navigation data at run time and keeps it in memory, under the same
  licensing rules as today.
- **Aircraft profiles.** A data file, chosen by the aircraft title in
  `SIM_INFO`, maps neutral system labels and commands (electrical, lights,
  fuel, autopilot modes) to what that aircraft needs: an MSFS simulator
  variable, event or local variable, or an X-Plane dataref or command.
  - The gateway applies the mapping. Panels do not carry calculator code.
  - `SIM_CALC` stays as an escape hatch.
  - The frozen sim-variable table stops growing by one entry per aircraft
    switch. New systems get labels; new aircraft get profile files.
- **Capabilities.** The sim panel's descriptor already says which
  simulator it has. Add a capability for each optional service (procedures,
  airport list, traffic, calculator code), so panels gate features on those
  and not on the simulator's name.

### 4. Data services

Each instance loads its own navigation database and terrain
(`panels/navbus/env.go`). That will not stretch to terrain, charts and
weather on a Pi 3 with 1 GB of memory.

- Add data roles: `navdata`, `terrain`, `traffic`, and later `weather`. An
  instance that has the data hosts a panel with the role.
- They answer queries (by ident, nearest, by tile) through commands and
  objects. The caller keeps a small local cache.
- Sources are layered behind one interface: open data, the simulator, the
  user's files. Each item records where it came from, so a panel can show
  the source and a newer source can replace an older one.
- The cache rules in `AGENTS.md` hold. The gateway keeps the simulator's
  database on disk (`panels/sim/navcache`) and serves it record by record;
  simulator data is never copied between hosts in bulk.
- A panel with its own full data set keeps working alone. The services are
  for hosts that do not have it.

**Switches (built 2026-12-27).** The pilot can turn off a kind of data
(airports, navaids, fixes, VFR waypoints, procedures, airspace, terrain, traffic) or one
source of it, for the whole cockpit, on the Data page of the settings
(`app/data.go`). The panels run on without it.

- The switches are `data` entries of the cockpit profile: an id
  (`airports`, or `airports/simulator` for one source; `panels/data.go`)
  and on or off. No entry means on. `COCKPIT_EDIT` has the op `data`.
- Each instance applies them to the data its panels share
  (`navbus.Env.Apply`), with no restart of a panel. The database refuses
  what is off (`navdb.DB.SetAllow`), so the simulator's lists and lookups
  can't bring it back. A flight plan keeps the waypoints it has.
- The gateway shares no airspace from a file that is off, and sends
  `TRAFFIC` with no computed data while traffic is off. It says so
  because the bus sends the last frame again until there is a new one.
- Navaids come from the simulator first, then the X-Plane file on the same
  host, then OurAirports. A station that several have is one waypoint, so a
  change of a navaid source puts them together again from the sources that
  are on (`navdb.DB.AddNavaids`).
- VFR waypoints (`vfr/file`) come from a CSV file the user imports on
  this page (`app/vfrimport.go`) or puts in the config folder of a host
  (`navdb.LoadVFRFile`, `app/panels.go`). The file stays on that host. In the database they are intersections with a source of
  their own, so their switch is apart from that of the fixes.
- X-Plane's procedure files name fixes and navaids without a position. With
  either off, those procedures are not used: they would have legs missing.
- Each host reports the sources it has in its `settings` object (`Data`),
  so the page is the same on every host. A file that can't be read is a
  fault on that page. The panels start without it.
- An older fshub ignores the switches on its own host. When it edits the
  profile it drops them, and the gateway puts back those that were off.
- Each panel type names the data it uses in `panels.Info.Data`.
- The OurAirports files can be downloaded with a button on the page, on any
  host (`app/navfetch.go`). The gateway downloads, because its copy is the
  master; with no gateway, the host the button is pressed on does. The
  button is the `HOST_SETTING` `navdata:download`, and a host that takes it
  has `navFetch` in its `settings` object. The files replace the old ones
  only when all four have come and can be read. New files, downloaded or
  copied, are loaded with no restart of a panel (`navbus.Env.SetDataDir`).

### 5. Bus core scaling

Not a problem at ten panels. Measure before changing anything: add a
benchmark with 50 to 100 panels on one instance.

| Finding | Where | Likely fix |
|---|---|---|
| One mutex guards signals, peers, objects, commands and the directory. | `bus/instance.go` | Split it: signals apart from the rest. |
| `Latest(l, 0)` scans every stored signal. | `latestLocked` | One slot per label and source. |
| `Directory.Get` builds and sorts the whole list on each call. | `bus/port.go` | A directory snapshot, replaced on change. |
| The demand check scans every peer's subscriptions for each label on each tick. | `wantedLocked` | A wanted set, rebuilt when a heartbeat changes it. |
| `Publish` copies its record on every call. | `bus/port.go` | Reuse the buffer. |

The browser screen also differs from "One binary, any role": pages poll
for `screen.png` and the server hashes the frame on each poll. Server-sent
events, as designed, would remove the idle polls.

### Build plan for this revision

Each phase leaves something working and ends with a run against MSFS.
Phases R1 to R7 each get their own commits; none depends on a later one.

Rules for every phase:

- `go build ./...`, `go vet ./...` and `go test ./...` pass with no
  simulator. New behaviour is tested on the in-process bus with
  `panels/sim/simtest`.
- New labels, commands, fields and capabilities are appended. The registry
  lock and the golden corpus (`bus/testdata/1.0/`) still pass, and a new
  corpus directory records the new records.
- No new flags or modes. fshub still runs with no arguments.
- The MSFS run for the phase is recorded (see "Testing with MSFS").

#### R0. Baseline with MSFS

Nothing is rebuilt here. It gives the numbers every later phase is
compared against, and it covers the "not yet tested" list at the top.

1. Add counters to the MSFS handler: SimConnect messages received and
   sent per second, per data group. Show them on the gateway's `/` page
   and in `fshub bus dump`. (`msfs/msfs.go` `processData`, `app/web.go`,
   `bus/dump.go`.)
2. Add live tests under the `integration` build tag, next to
   `simconnect/api_test.go`: connect, read each data group, set and read
   back a harmless variable (COM standby, heading bug), fetch one airport
   facility.
3. Fly the scenario below on the as-built code. Record: simulator frame
   rate with fshub off and on, SimConnect messages per second, bus frames
   and bytes per second by label, fshub CPU on the FS host.
4. Run two instances on separate hosts on the LAN, and one Pi if there is
   one. Fix what breaks before going on.

Done when: the baseline record exists and the as-built app flies the
scenario.

#### R1. Lean gateway (section 1)

1. **Deadband.** Add a deadband to `labels.LabelInfo` as a per-label
   compare function over the decoded record (TinyGo-safe, no reflection).
   Apply it in `port.Publish` before the dirty flag. Tests: noise below
   the deadband sends at the minimum rate only; a step sends at once.
2. **Demand to the simulator.** Add an optional interface in `fs`:
   `DemandSetter.SetDemand(group, hz)`. The sim panel maps wanted labels
   to data groups and calls it when the wanted set changes.
   - `bus`: give the panel a way to learn which of its labels are wanted
     (a `Port` method, fed by the same data as `wantedLocked`).
   - `msfs`: keep one request id per data group. Re-issue
     `RequestDataOnSimObject` with a new period and interval, or
     `SIMOBJECT_PERIOD_NEVER` when nobody wants the group.
   - `xplane`: re-send `RREF` with the new frequency (0 stops it).
   - Tests: a fake that records demand; subscribe and unsubscribe a GDU
     and check the group's rate follows.
3. **Publish on events.** The handler signals the sim panel when a group
   arrives. The sim panel encodes that group's labels then, and keeps
   only a slow tick for the minimum rate.
4. **Write coalescing.** A small queue in the sim panel: steps to one
   variable within 30 ms merge; sets to one variable keep the latest.
   Tests: 20 steps in 30 ms reach the fake as one increment of 20.
5. **Panels start when used.** A screen panel runs when this host's
   screen shows it, a browser has its page open, or it is listed for this
   instance (later, by the cockpit profile). `app/panels.go`
   `syncPanels`, `app/web.go`. A panel that nobody shows stops after a
   grace time and keeps its address and unit. Navigators save and reload
   their active plan so a stop loses nothing.

**Built (2026-11-26).** Where it differs from the steps above:

- Step 2: on X-Plane no group stops below 1 Hz, because silence is how
  fshub notices X-Plane has quit. Until 2026-12-22 attitude, position and
  speeds came in X-Plane's DATA output, at a rate set in X-Plane. They are
  now asked for with RREF like the rest: 50 Hz while a panel uses them,
  1 Hz otherwise (`xplane/core.go`).
- Step 4: steps are merged so opposite steps cancel, then sent one event
  each, because simulators take one step per event. Turning a burst of
  steps into one set needs to know each variable's step size, which comes
  with aircraft profiles (R5). `SIM_INC` now means "this many steps": a
  knob that sent 3 used to move MSFS one step.
- Step 5: a panel is not stopped when nobody looks at it, because a
  navigator would lose its active plan. It starts when first opened and
  stays on until turned off. Turning the demo aircraft on opens
  its window, Demo Aircraft; the demo itself is off at every start of fshub; a RealSimGear bezel starts its navigator when the
  cockpit has none.

MSFS check: parked with no panel open, SimConnect data messages drop to
the once-a-second groups. Opening a GDU brings attitude up within a
second. Frame rate with fshub on is within noise of fshub off. A fast
heading-bug spin on a hardware knob lands on the right value.

#### R2. Sensor panels and sample time (section 2, first half)

1. Append `SimTimeMs` to `GPS_POSITION`, `ATTITUDE` and `AIR_DATA`
   (`bus/labels/records.go`, `bus/fsconv`). MSFS fills it from the
   simulator's time; a missing field means "use receive time".
2. Register panel types `fshub.gps`, `fshub.adc`, `fshub.ahrs` with roles
   `gps`, `adc`, `ahrs`. They are sim panel extensions that publish under
   their own addresses, so they start and stop with the gateway.
3. Add `navbus.Source(port, role)`: the bound source's address, `#1` by
   default. Replace each `Latest(label, 0)` for a sensor label with it
   (about 30 call sites: navigators, GDU, simple panels, adapters).
4. `FAIL` already works per panel, so the instructor panel lists the
   sensor panels with no further change. Add a GDU test: fail `AHRS#1`,
   attitude flags; air data still shows.
5. The sim panel keeps publishing the old labels itself while any
   instance with an older protocol minor subscribes (the writer rule
   above).

**Built (2026-11-26).** Protocol minor 1.1, corpus `bus/testdata/1.1/`.
Where it differs from the steps above:

- The sensors are companions of the sim panel (`bus.SimCompanions`):
  the election adds them as `sim/gps`, `sim/adc` and `sim/ahrs` and
  removes them with the sim panel.
- `SampleMs` is the gateway's clock when the simulator sent the sample
  (MSFS and X-Plane: when the core data arrived), not the simulator's own
  time. Only differences between samples of one producer mean anything.
- The sim panel stops publishing the three labels instead of publishing
  both. Older instances read them with "any source", so they get them
  from the sensors unchanged.
- Readers go through `panels/sensor` (`Latest`, `Source`). R3 sets its
  binding from the cockpit profile; until then it is unit 1.

MSFS check: GDU and navigators show the same values as before. Failing
`AHRS#1` from the instructor page flags the PFD only. The PFD moves
smoothly on a browser on another host.

#### R3. Cockpit profile (section 2, second half)

1. Define the `cockpit` object: schema v1 with the panel list, bindings,
   crossfill groups with a mode, and the nav source per HSI. Package
   `panels/cockpit` holds the type, the default profile and the merge
   rule (newest Lamport version wins, as for `fpl`).
2. Every instance keeps the newest profile in its store and announces it.
   An instance that joins adopts the newest.
3. `navbus.Crossfill` reads its group and mode from the profile in place
   of `RoleCrossfill` and the stored on/off. Modes independent and shared
   plan first.
4. The coupler takes the nav source per HSI from the profile.
   `NAV_SOURCE_SELECT` edits the profile.
5. Navigators take their COM and NAV index from the profile
   (`navbus/com.go`).
6. `navbus.Source` (R2) reads sensor bindings from the profile.
7. The Home and Systems pages of the settings, on any instance, edits the profile
   through `COCKPIT_EDIT`. The instructor panel can too.
8. Repeater mode: a second screen shows another host's panel. Add screen
   fetch for a remote panel (`Screen` over the instance's HTTP port) and
   send input with the existing `KEY`, `KNOB`, `TOUCH`, `DRAG` commands.
9. Add a check record for the crossfill behaviour of each family against
   the pilot's guides.

Tests: two navigators as independent, then shared plan; a profile edit
on one instance reaches the others and survives a restart; mixed minors
(an old instance ignores the object and behaves as today).

**Built (2026-11-26).** Where it differs from the steps above:

- The profile carries its own revision (counter, then the editing cockpit
  panel's id). A cockpit panel adopts another copy only when its revision
  is newer, so re-announcing a copy never starts another round.
- Edits are `COCKPIT_EDIT` commands (navsource, sensor, group, radio) to
  any cockpit panel, or the Home and Systems pages of the settings on any
  instance. `PANEL_SETUP` is unchanged.
- Repeater mode is not a crossfill mode. A second display of one unit is a
  mirror instead: a host with a screen can show a panel that runs on
  another host and drive it (touches and keys go as `TOUCH`, `KEY`, `KNOB`,
  `DRAG`). Frames come over HTTP from `/addr/<address>/screen.png`. A
  mirror shows the same unit, so there is no second state to keep in step.
  It assumes the other host serves on port 8600.
- The coupler follows the profile's nav source; a `NAV_SOURCE_SELECT`
  applies at once and is written to the profile, which wins again after
  3 s.
- The radio binding covers the GNC 355 and GTN 635 COM radio and the
  GNS 530 COM and VLOC. The GTN 625 has no radio.
- Check record: `gtn/checks/2026-11-26-crossfill-profile.md`. The modes
  have not been checked against the pilot's guides.

MSFS check: `GTN#1` and `GNS#2` on two hosts, switched between
independent and shared plan while flying. Change the nav source for
HSI 1 and watch the simulator's CDI follow. Kill the gateway instance and
start it again: the profile is still there.

#### R4. Neutral facility data (section 3, first half)

1. Define the neutral records in `gns/navdb` (or a new `navdata`
   package): airport, runway, frequency, navaid, procedure, leg. Version
   it as object schema `fac` v2.
2. Move the MSFS conversion (`gns/simnav`) behind the sim panel:
   `panels/sim/procs.go` serves `fac` v2, and keeps serving v1 to readers
   that ask for it.
3. Navigators read v2. Remove the `msfs` import from `panels/navbus`,
   `gns/simnav` callers and `simtest` (the fake returns neutral records).
   Add an import test like `bus/codec/imports_test.go`: nothing under
   `panels/` except `panels/sim`, and nothing under `gns/` or `gtn/`,
   imports `msfs`, `xplane` or `simconnect`. The EFB route types move to
   a neutral package the same way.
4. Add a `Facilities` interface in `fs` (airport, navaid, airport list),
   found by type assertion as today. MSFS implements it.
5. Add capabilities `nav.procs`, `nav.airport_list`, `sim.calc`,
   `sim.traffic` to the sim panel's descriptor, set from what the handler
   implements. Panels gate on these.
6. X-Plane provider: read the user's X-Plane navigation data at run time
   into memory and serve the same records. This step is tested with
   X-Plane, not MSFS, and can follow later.

**Built (2026-11-26), except step 6.** Where it differs from the steps
above:

- Steps 1 and 2: the facility structs were already fshub's own (ARINC 424
  legs in aviation units, filled by `msfs/facilities.go`), so they moved
  as they are to `fs/facility` and became the neutral schema. The JSON on
  the bus is unchanged, so `fac` stays at schema 1 and no downgrade is
  needed. `msfs` keeps type aliases. The approach and frequency type
  numbers are MSFS's; other connectors map theirs to them.
- A runway fix in a facility record is the landing threshold. The records
  travel and are cached as the simulator gave them; `gns/simnav` corrects a
  runway fix given at the runway's centre when a navigator builds the
  procedures, so records cached earlier are right too.
- Step 3: the rule covers `msfs`, `xplane` and `simconnect`
  (`fs/facility/imports_test.go`). `msfs/bridge` stays where it is: it is
  the EFB bridge's protocol, and the EFB route types it holds belong to
  MSFS's EFB.
- Airspace: the sim panel owns the object `airspace/near`, the airspaces
  within 300 NM of the aircraft from the gateway's OpenAir file (gzipped
  JSON, `airspace.Encode`), put again each 75 NM flown. A host with no
  airspace file watches it and holds it in memory only.
- Step 5: the sim panel advertises `procs.sim` only with a
  `facility.Source`, `nav.airport_list` only with a `facility.Lister`,
  `nav.waypoint_list` (object `fac/waypoints`, the enroute fixes) only
  with a `facility.WaypointLister`, `nav.navaid_list` (object
  `fac/navaids`, the VORs, NDBs and DMEs) only with a
  `facility.NavaidLister`,
  `sim.calc` only when the simulator runs calculator code, and
  `sim.traffic` only with a traffic source.
- **Step 6 not done.** An X-Plane facility provider needs parsers for
  X-Plane's CIFP and navigation data formats. With no X-Plane data on the
  development machine, its approach legs could not be checked, so it waits
  for a session with X-Plane and its data.

MSFS check: load an approach at an airport the open data lacks, on a
navigator that is not on the gateway. Fly it. The procedure matches what
the as-built code showed in R0 (same legs, same altitudes).

#### R5. Aircraft profiles (section 3, second half)

1. Define the profile file: a match on the aircraft title, then entries
   that map a neutral name to a binding. Bindings: MSFS variable, MSFS
   event, MSFS calculator code (read and write forms), X-Plane dataref,
   X-Plane command. Built-in profiles ship in the binary; user profiles
   live in the config folder.
2. The first built-in profile is "generic": every entry of today's
   frozen sim-variable table, bound exactly as `msfs/actions.go` and
   `xplane/actions.go` bind them now. Behaviour does not change.
3. Add system labels for what panels read back and cannot today:
   electrical buses, lights and switch positions. Add `SYS_SET` and
   `SYS_INC` commands that carry a neutral name id from an append-only
   table.
4. The sim panel resolves names through the active profile. It picks the
   profile when `SIM_INFO` reports a new aircraft, and watches calculator
   code through the existing `SIM_CALC_WATCH` path.
5. `SIM_SET` and `SIM_INC` keep working and resolve through the same
   profile, so CSV panels and old firmware are unaffected.
6. Write one profile for a complex MSFS aircraft that keeps its switches
   in local variables, as the proof.

Tests: a profile fixture and the fake; an unknown name answers
unsupported; a profile change re-binds watches.

**Built (2026-11-26), with these changes to the steps above:**

- Steps 2 and 5: `SIM_SET` and `SIM_INC` keep the handlers' own actions
  (`msfs/actions.go`, `xplane/actions.go`) and do not go through profiles.
  Profiles cover the new system names only, so nothing that works today
  changes. Moving the old variables onto profiles can come later, one
  variable at a time.
- Step 3: the names are `labels.SysNames` (lights, battery, avionics,
  generator, fuel pump, pitot heat, parking brake, bus volts, flaps and
  gear handles), the label is `SYS_STATE` (one item per system) and the
  commands are `SYS_SET` and `SYS_INC`.
- In MSFS, systems are read and written with calculator code, so they need
  the fshub bridge. A sim variable is `(A:...)`, a key event `(>K:...)`
  and a local variable `(L:...)` in the same file format. Without the
  bridge the sim panel does not advertise `sim.systems` and answers
  unsupported.
- In X-Plane, a binding is a dataref (read, and written unless read-only)
  and commands for on, off, up and down (`fs.DatarefIO`).
- Profiles: the built-in Generic one, plus JSON files in
  `<config>/aircraft/`. The first file whose `match` words appear in the
  aircraft title is laid over Generic. For example, a file for an aircraft
  that keeps its taxi light in a local variable:

  ```json
  {"match": ["Dakota"],
   "systems": {"LIGHT_TAXI": {"msfs": {"read": "(L:TAXI_SW)", "write": "{v} (>L:TAXI_SW)"}}}}
  ```

  (`TAXI_SW` is a placeholder name.)
- Step 6 not done: no profile for a real complex aircraft ships, because
  its local variable names have to be found and checked in MSFS. The
  Generic bindings have not been checked in MSFS or X-Plane either.
  `TestLiveSystems` checks the nav lights against a running MSFS with the
  bridge.

MSFS check: the generic profile on a default aircraft behaves as R0. The
complex-aircraft profile drives and reads back three switches that
`SIM_SET` could not reach.

#### R6. Data services (section 4)

1. Add roles `navdata`, `terrain` and `traffic`, with commands for
   lookup by ident, nearest, and tile fetch. Results that do not fit a
   datagram are objects, as `PROC_FETCH` does it.
2. `navdb.DB` and `terrain.DB` get a remote layer: local data first, then
   the service, with a bounded cache.
3. Each item carries its source (open data, simulator, user file). The
   navigator's data pages show it.
4. An instance with no local data starts at once and fills from the
   service. The bulk copy in `panels/navdata` stays for hosts that want a
   full local set.
5. Measure memory on a Pi before and after.

**Partly built (2026-11-26).** Built: steps 3 and 5.

- Step 3: every waypoint records its source (`navdb.Source`: open data,
  X-Plane fixes, simulator, demo, or made in the unit). It is not shown on
  the navigators' pages, which keep to the real units. Each instance's
  page shows waypoints by source.
- Step 5: each instance's page shows its memory use, so a Pi's numbers can
  be read off it.

Not built, and why:

- **Terrain service.** Serving terrain tiles to other hosts would
  redistribute downloaded tiles, which AGENTS.md forbids ("Data
  licensing"). Each host keeps downloading its own tiles as it flies,
  into its own size-limited cache, as now.
- **Remote nav data lookups (steps 1, 2, 4).** The navigators look
  waypoints up synchronously as the pilot types and scrolls. A lookup that
  waits on another host would stall the screen, so it needs a design with
  a local index and a background fill, not a drop-in layer. Whether a Pi 3
  needs it at all is the question step 5 now answers: first measure a Pi
  with the full OurAirports set loaded. The bulk copy (`panels/navdata`)
  stays as it is.
- **Traffic role.** Traffic already comes from the sim panel as
  `TRAFFIC`. A role adds nothing until there is a second traffic source.

MSFS check: a navigator on a host with no data files spells an airport,
loads a procedure and shows terrain, all through the gateway host.

#### R7. Bus core (section 5)

1. Add `BenchmarkInstance` with 50 and 100 panels: publish, `Latest`,
   directory lookups, one tick.
2. Fix only what the benchmark shows, in this order: directory snapshot,
   per-source signal slots, the wanted set, splitting the mutex.
3. Browser screens move to server-sent events.

**Built (2026-11-26).** `BenchmarkInstance` (`bus/bench_test.go`), one
instance, development PC:

| Per call, 100 panels | Before | After |
|---|---|---|
| Publish | 57 ns | 34 ns |
| Latest, any source | 52 ns | 76 ns |
| Directory Get | 66 µs, 814 allocations | 88 ns, none |
| Directory ByRole | 121 µs, 823 allocations | 3.4 µs, 6 |
| Tick with a heartbeat | 126 µs, 1266 allocations | 103 µs, 566 |

- The directory is now a snapshot, built again only after a change.
  Sensors, the cockpit profile and crossfill look it up several times per
  update, so this was the cost that grew with the cockpit.
- The descriptor hash in each heartbeat is computed again only when the
  unit changes.
- Not done, because the benchmark shows no need: per-source signal slots,
  a cached wanted set and a split lock. Publishing and reading values
  stay well under a microsecond at 100 panels.
- Browser screens stay on polling. A poll of an unchanged screen already
  answers 204 with no image. The cost is drawing the screen to find out,
  and server-sent events would not avoid that.
- Found while testing: a panel that picked a new address after a clash
  left the objects it owned under its old address, so readers lost them
  until its next change. They now move with it.

MSFS check: the R0 scenario again. No regressions; record the final
numbers next to the baseline.

#### Protocol minor 1.2 (GDU 1210)

Added for the GDU 1210 display (`panels/garmin/gdu1210`); corpus
`bus/testdata/1.2/`:

- `ENGINES` items grow a `Units` flag and readings in real units
  (manifold pressure, fuel flow, EGT, CHT, oil and fuel pressure). Older
  senders leave `Units` false; readers then use the 0..1 gauge positions.
- New label `AIRFRAME` (0x0470): fuel per tank, bus volts, amps and load
  factor. It feeds from the engine data group, so its demand raises that
  group's rate. The sim panel publishes it only when its handler has
  values (`fs.AirframeReporter`).
- `AP_STATE` grows the selected airspeed and the flight director state
  and bars.
- `AIRFRAME` also carries the angle of attack with the wing's stall and
  zero-lift angles, for the low-speed awareness band.

Also added, needing no version change: the GTN-family navigators publish
`VERT_SOLUTION` (their VNAV profile), and every navigator owns a second
object, `fpl.view`: the plan it shows, put from start-up. Displays read
it (`navbus.WatchPlans`); partners never load it, so the start-up `fpl`
stays a baseline that a joining navigator does not push onto the others.

#### Protocol minor 1.3 (instructor simulator controls)

Added so the instructor panel can move the aircraft and fail its
systems in the simulator; corpus `bus/testdata/1.3/`:

- Commands `SIM_POSITION` (0x0006) and `SIM_FAILURE` (0x0007), served by
  the sim panel's `Instructor` extension.
- Label `SIM_FAILURES` (0x0480): the failures in effect, sent on change
  and once a second.
- Registry `SimFailureNames`: `ENGINE` (per engine), `VACUUM`, `PITOT`,
  `STATIC`, `ELECTRICAL`. Append only, like the others.
- Handlers: the demo aircraft (all five, one engine); MSFS ("Initial
  Position" datum, `TOGGLE_*_FAILURE` events, state kept by the handler
  and cleared when a flight loads); X-Plane (a move starts a new flight
  in the air through X-Plane's web API, `POST /api/v3/flight` with
  `lle_air_start`, X-Plane 12.4 or later; the `rel_*` failure datarefs,
  read back once a second). A `VEHX` move stopped X-Plane's simulation
  for good, twice, so the link no longer uses it.
- Untested with a running simulator: the MSFS and X-Plane handlers are
  covered only by encoding tests so far.

#### Protocol minor 1.4 (fshub's own autopilot)

Added for the GFC 600 panel (`panels/garmin/gfc600`), an autopilot that
flies the aircraft through its controls instead of the simulator's
autopilot. Corpus: `bus/testdata/1.4/`.

- Label `SERVO_CMD` (0x04A0): what the engaged flight control system asks
  the servos to hold. It carries the bank and pitch, the axes to drive
  (`Axis*` bits: roll, pitch, yaw damper, pitch trim) and rate limits. It
  is resent at least 10 times a second. Every flight control system (role
  `afcs`) sends it; the servos take AP 1's active unit's (see "Avionics
  systems" below). It was first built as "only the lowest address sends";
  that rule is gone.
- Label `SERVO_STATUS` (0x04B0): what the servos are doing. It carries
  the axes driven, a fault number, the surface and trim positions, and
  the elevator load the trim has not taken.
- Label `AFCS_STATE` (0x0490): modes, references, flight director and
  alerts, for displays. The GDU 1210 shows it in place of `AP_STATE`
  when present.
- Panel type `garmin.gfc600` (0x0107, short `GFC`).
- Sim panel extension `Servo` (capability `servo`), in the default set.
  It holds the commanded attitude every 20 ms next to the simulator, at
  the simulator's data rate, so network delays stay out of the attitude
  loop. This keeps the rule that only the sim panel writes to the
  simulator.
- The servos release the controls if any of these happens:
  - `SERVO_CMD` is older than 2 s (until then they hold the last attitude
    commanded, so a short network stall does not disconnect the autopilot);
  - the simulator's own autopilot comes on (they switch it off when they
    engage);
  - pitch passes ±50° or bank passes ±75°;
  - the simulator's data stops.

  After a fault they stay off until a command with no axes arrives. They
  hold no state that can't be rebuilt, so a new gateway starts its
  integrators from zero.
- Simulator handlers move the controls through the optional
  `fs.FlightControls`:
  - the demo aircraft: a small dynamic model that takes over the axes the
    servos hold. It has no autopilot of its own, so the sim panel's
    `AFCSDisplay` extension gives it the GFC's state
    (`fs.AutopilotDisplay`) and its `AP_STATE` shows the GFC's modes. Its
    scripted HDG, NAV and ALT are a test pilot for the Demo Aircraft window,
    never an autopilot that makes the servos let go;
  - MSFS: axis and trim events;
  - X-Plane: joystick override datarefs.

  MSFS 2024 was checked live on 2026-11-28: the axis signs and a
  GFC 600 flight. That check found the MSFS core pitch had always had the
  wrong sign in `ATTITUDE`, and it is now fixed. X-Plane is not yet
  checked live.

#### Avionics systems: GPS 1, AP 1 (2026-11-28)

Several panels can do the same job: two navigators, two GFCs. A real
installation settles this by wiring: a GA aircraft has one GPS system and
one autopilot, and an airliner may have GPS 1 and GPS 2, AP 1 and AP 2,
each unit set to its system by a system ID (the SDI of ARINC 429 data).
fshub copies that, in `panels/avsys`. No new label or command, so no
protocol minor.

- **Systems.** A panel that can drive a function is a unit of one
  numbered system of it: navigators (`nav-source`) on a GPS system,
  flight control systems (`afcs`) on an AP system. Every unit is on
  system 1 unless the cockpit profile moves it (`systems` entries,
  `COCKPIT_EDIT` op `system`, and the "is" rows on each instance's
  cockpit setup). With nothing set, all panels are linked to the one
  system, as in a GA aircraft.
- **The aircraft's systems.** The sim panel lists them as capabilities,
  `sys:<function>:<n>:<modes>`, with how fshub can work with each:
  `replace` (fshub drives the device in place of the aircraft's own) or
  `sync` (fshub sends the device events and reads its state back). Today:
  GPS 1 replace on every simulator (the coupler); AP 1 replace where the
  servos can fly, plus sync where the aircraft has an autopilot of its
  own (not the demo aircraft). A sim panel that lists none is read as
  GPS 1 and AP 1, both replace.
- **The gateway picks the input.** Units always send their commands
  (`NAV_SOLUTION`, `SERVO_CMD`) and never know whether they drive the
  aircraft. For each of the aircraft's systems, the sim panel's `Avsys`
  extension takes the first unit on it to send as the active unit. It
  keeps it while it keeps sending (1 s). When it stops, the next unit
  sending takes over; a unit that comes back joins the back of the queue.
  The choice is published as the object `avsys` (system key to address)
  for pages and displays. It is kept in memory only: a new gateway
  rebuilds it from the units still sending.
- **Users of the choice.** The servos and `AFCSDisplay` take AP 1's active
  unit. The coupler couples HSI 1 to the pilot's nav source selection
  while that navigator is on the bus, else to GPS 1's active unit.
- A system the aircraft does not have (GPS 2 on an aircraft with one GPS)
  runs inside fshub only: it can be selected as the HSI's nav source, but
  it never drives the aircraft's GPS or autopilot by itself.
- **The units of a system share its state**, so any of them can be
  active. Navigators on one GPS system always share the active plan
  (`fpl`), and with it the guidance a plan load resets: OBS mode and
  course, SUSP, parallel track, CDI scale and vectors-to-final (fshub
  additions, 2026-12-01). They also share the simulator output mode and
  HSI course setting (object `gps.link`). So the last pilot input on any
  unit sets the system: the plan on one, a direct-to on another. A
  version that changed only the guidance is flagged `guidanceOnly`, and
  other GPS systems skip it. It also carries `planVersion`, the version of
  the plan it was set on: the plan and the guidance are ordered separately,
  so a plan edit and a guidance change made at the same moment on two units
  both count (2026-12-16). Crossfill's mode and the per-unit crossfill
  off now apply only between different GPS systems, and between systems
  only the plan crosses.
- **The sim's leg while coupled.** While the coupler overrides the
  simulator's GPS, the sim's own leg can't be read (`fs.GPSLeg.Hidden`),
  and the gateway sends no `SIM_GPS_LEG`. The bus keeps sending the last
  one, so the navigators that follow the sim's leg keep it, and one that
  starts takes it. Sending it as "no leg" made them drop the leg, the
  coupler let go, and the CDI showed nothing (user report, 2026-12-01). GFCs on one AP system share engagement,
  modes and references through each unit's object `afcs.settings`
  (Lamport versions, newest wins, like `fpl`). A key on any GFC shows on
  all. Each still works out its own flight director from the same
  settings and sensors. A unit that joins takes the system's state.
- **Failover.** A unit switched off cleanly stops sending; the next unit
  takes over within about a second. The servos let go and engage again
  for it, and the GFC allows them 1.5 s after a release with no fault, so
  the AP stays engaged in its modes. A unit that vanishes without a word
  makes the servos fault (stale command), which is an abnormal disconnect,
  as on a real failure.

Not done yet:

- `sync`. No panel works with the aircraft's own autopilot two ways yet.
  The GFC always replaces it. Driving the sim autopilot's modes from the
  GFC is the next step, per mode or per unit (undecided).
- COM and NAV radios were on the profile's radio binding, not on
  systems. They are systems now: see "Systems for every function" below.
- A unit that is not active still sees `SERVO_STATUS` of the servos it
  does not drive.
- A gateway from before avsys takes `SERVO_CMD` from any GFC, so two GFCs
  with such a gateway would mix their commands.

Tests: `panels/avsys` (capabilities, system numbers),
`panels/all/avsys_test.go` (AP 1 and GPS 1: first in, shared settings,
failover in flight, a restarted unit queuing behind with the system's
settings, a move to AP 2 refused: see "one system each" below). Check record:
`gtn/checks/2026-11-28-systems.md`.

#### Systems for every function, with shared state (2026-11-29)

Status: **built** (protocol minor 1.5, corpus `bus/testdata/1.5/`), on the
in-process bus with the fake simulator and the demo aircraft. Not yet run
against MSFS or X-Plane. It extends "Avionics systems" above from GPS and
AP to the radios, the transponder and the autopilot's controls, and gives
every system one rule for keeping its units the same. "Where it differs
from the proposal" at the end lists what changed while building.

What the review of the code found, and this fixes:

- The gateway picked a primary for navigators (`NAV_SOLUTION`) and for
  fshub's own autopilot (`SERVO_CMD`) only.
- `SIM_SET`, `SIM_INC` and `SIM_SET_STRING` ran for any sender. Two radio
  panels, or two navigators with a COM radio, both wrote to COM 1.
- `fshub.ap` switched the simulator's autopilot on while the GFC 600
  switched it off to fly with the servos. The servos then let go.
- The aircraft's systems were fixed at GPS 1 and AP 1 for every simulator.

**Systems.** Each of these is its own system, with its own primary:

| Function | Key | Systems today | Unit's role | Command label |
|---|---|---|---|---|
| GPS | `gps` | GPS 1 | `nav-source` | `NAV_SOLUTION` |
| Autopilot computer | `ap` | AP 1 | `afcs` | `SERVO_CMD` |
| Autopilot controls | `apc` | AP 1 controls | `ap-controller` | `AP_CMD` |
| COM radio | `com` | COM 1, COM 2 | `com` | `COM_CMD` |
| NAV radio | `nav` | NAV 1, NAV 2 | `nav` | `NAV_CMD` |
| Transponder | `xpdr` | XPDR 1 | `xpdr` | `XPDR_CMD` |
| Audio panel | `audio` | AUDIO 1 | `audio` | `AUDIO_CMD` |

The simulator handler says how many COM and NAV radios and transponders
the aircraft has (`fs.SystemsReporter`; MSFS, X-Plane and the demo
aircraft report two, two and one). The sim panel lists each system as a
`sys:` capability. A system the aircraft does not have runs inside fshub
only: its units share their state and nothing reaches the simulator.

**Membership.** Nothing is assigned automatically. Every unit is on
system 1 of its function unless the cockpit profile moves it (a `systems`
entry; a function's grid on the Systems page of the settings). The profile's older
`radios` entries are read as the COM and NAV system of a panel that has no
`systems` entry for them, so saved profiles keep their meaning. Setting a
unit's COM or NAV system replaces that binding.

The transponder, the autopilot computer and the autopilot controls have
one system each. An aircraft squawks one code and flies with one
autopilot, so a second transponder panel is a standby unit of XPDR 1, a
second GFC 600 a standby computer of AP 1, and every panel with autopilot
keys drives AP 1. The profile refuses to move such a unit
(`cockpit.MaxSystemOf`), an older profile's entry for system 2 is read as
system 1, and the settings show these functions as one-column grids.

**A panel is a set of units.** A panel with several functions is one unit
of each, with its own system number and its own primary per function:

| Panel | Units |
|---|---|
| GTN 625 | GPS, XPDR |
| GTN 635 | GPS, COM, XPDR |
| GNC 355 | GPS, COM |
| GNS 530 | GPS, COM, NAV |
| GFC 600 | AP |
| Demo Aircraft window, GDU 1210 | AP controls |
| CSV panel, X-Plane UDP facade | AP controls, COM, NAV, XPDR |
| MobiFlight board | the functions its mapping writes |
| native Pico | the function roles in its descriptor |

**The primary is the first unit in.** A unit is in while it sends its
function's command label (within 1 s for GPS and AP, 3 s for the others).
The first one in is the primary and stays so while it keeps sending. When
it stops, the next one in takes over, and a unit that comes back joins the
back of the queue. There is no command to take the primary on purpose;
switch the primary off. The sim panel's `Avsys` extension keeps the
choice and publishes it as the `avsys` object.

A gateway holds none of this. So that a new gateway keeps the same
primary, a unit that sees itself as primary in the `avsys` object sets a
primary flag in its command label (`SysPrimary`; a `Primary` field at the
end of `NAV_SOLUTION` and `SERVO_CMD`), and remembers it while there is no
gateway. A gateway takes a unit with the flag at once, and waits 1.5 s
after it starts before taking any other.

**The actuator multiplexes.** Each of the aircraft's systems has an
actuator in the sim panel (`Actuators`, next to `Servo` and `Coupler`). It
reads the command label of the system's primary only and ignores the
others. Units never know whether they drive the aircraft. Only the sim
panel writes to the simulator, as before.

**Shared state.** The units of one system show the same thing. A command
label carries the system's state and a version: a counter, then the
address of the unit where the change was made (the ordering `fpl` uses).
A change on any unit reaches the simulator through the primary:

1. The pilot sets the COM standby on the second panel of COM 1. That unit
   changes its state and raises the version.
2. Every other unit of COM 1, the primary included, sees a newer version
   and adopts the state.
3. The actuator sees the primary's version move and writes to the
   simulator.
4. The simulator's read-back (`COM_NAV`) confirms the value on every
   panel.

A swap is a new state with the two frequencies exchanged. A momentary
action with no state (transponder ident) is a count of presses in the
record, and the actuator acts on the difference, so a lost or repeated
frame never acts twice.

**Rules that stop loops.** All five hold for every function
(`panels/avsys/shared.go`):

1. Only a pilot action raises the version. Receiving a state never does.
2. A unit adopts only a strictly newer version. It ignores an equal or
   older one, so sending a copy again starts nothing.
3. The actuator writes only on a new version of the primary, only the
   fields that version changed, and of those only what the simulator does
   not already have. It never holds a value against the simulator. The
   simulators' autopilot mode events are key presses that toggle, so
   writing a mode the aircraft already has would turn it off.
4. A unit follows the simulator's read-back for every field, except the
   ones it has just changed or adopted, which it holds for a settle time
   (2 s) while the change travels to the simulator and back. Following
   never raises the version.
5. A unit that joins adopts the system's state. Its start-up state has
   version zero, which no unit adopts and no actuator acts on.

A change made in the simulator's own cockpit, or by a panel that is not a
unit, needs no special case: every unit follows the read-back (rule 4),
and nothing is written back (rule 3). When the simulator refuses a value,
the units go back to the simulator's value after the settle time, and the
actuator has written once.

Two edits to one system at the same moment: the higher version wins and
the other edit is lost, as with `fpl` today. A change relative to a state
the unit does not have yet (a knob step, a swap or a mode key before the
first read-back) is dropped.

A gateway that has just started compares the first version it sees with
the simulator itself, so a change made while there was no gateway still
arrives and one already made is not made again.

**The autopilot.** AP n has a computer and controls.

- The computer is the flight control system on AP n (a GFC 600; the first
  in flies the servos, as before) or, with none, the aircraft's own
  autopilot. The demo aircraft's test pilot counts as its own autopilot.
- The controls (`apc`) are the panels with the mode keys, the heading bug
  and the selected altitude, vertical speed and airspeed. Their units
  share one state (`AP_CMD`) and the first in is the primary.
- Whoever is the computer takes the primary's modes, once per change. The
  gateway's actuator presses the aircraft's own autopilot keys. A GFC
  flying AP n presses its own keys instead (`takeControls`), and the
  gateway then leaves the aircraft's autopilot alone, so a controller no
  longer makes the servos let go.
- The references are always the aircraft's: the gateway writes them
  whoever flies.
- The controls show the modes of whoever flies: `AFCS_STATE` of AP n's
  active unit, else `AP_STATE`.

The computers of one AP system share their settings whatever their type
(2026-12-31): label `AP_SHARED`, `avsys.APShare`. It keeps the shared-state
rules, with these differences:

- The primary also raises the version when it changes a mode by itself: a
  capture, a disconnect. A standby never does, and what it senses changes
  nothing, so a stalled host can't switch off the autopilot that flies.
- Types differ in modes. The primary takes what it has of a change and sends
  back what it does, and the others show that.
- Every unit sends the system's settings with their version, not only the
  unit they were set on. So a unit that joins gets them from any other. It is
  a label, not an object, so settings never outlive the units: an autopilot
  that starts alone starts off.
- The heading bug and selected altitude stay the aircraft's.

GFCs on one AP system still share `afcs.settings` with each other, armed
modes included, and navigators on one
GPS system still share `fpl`. They stay objects, because a plan does not
fit a signal. Their version bookkeeping is `avsys.ObjectShare`, the same
rules 1, 2 and 5.

**One helper.** The rules live in `panels/avsys`:

- `Shared` and `ObjectShare`: the rules themselves.
- `Unit`: one panel's membership of a system: `Edit` for a pilot's
  change, `Tick` to adopt, follow and send.
- `Controls`: what panels use. A panel calls `Set`, `Inc`, `SetString`
  and `Toggle` with a simulator variable name, or hands it a raw SIM_*
  command with `Take`. A variable of a system the panel is a unit of
  becomes a change to that system's state; any other variable goes to the
  sim panel as a command. So a panel written against simulator variables
  is a proper unit without knowing the rules.
- `Follower`: the consumer's side (an actuator, the GFC): one change per
  new version of the primary.

**Writes that bypass a system.** The sim panel refuses `SIM_SET`,
`SIM_INC` and `SIM_SET_STRING` (status `REFUSED`) when the sender is a
unit of the system the variable belongs to (`avsys.VarFunction`). For a
radio the index must name the sender's own system: index 0 is "the radio
the audio panel has selected" and stays a plain write. A panel that is no
unit of the function, and a write to another system's radio, go through
as the pilot's hand in the simulator. Switches, lights and levers belong
to no system and stay on plain `SIM_SET`.

**Older versions.** A panel with a gateway from before protocol 1.5 sees
no `sys:` capability for its function and sends SIM_* commands as before
(`Unit.Direct`). A panel from before 1.5 has no function role, so a new
gateway takes its writes as the pilot's hand.

Tests (`panels/all/systems_test.go`, `panels/avsys/shared_test.go`):

| Case | Test |
|---|---|
| Two units, first in drives; an edit on the second reaches the simulator once; a refused value; a change made in the simulator; the primary switched off | `TestComSystemSharedState` |
| The aircraft takes the changes and every panel agrees | `TestComSystemOnTheDemoAircraft` |
| A gateway failover keeps the primary | `TestPrimarySurvivesGatewayFailover` |
| NAV, transponder, one ident; a panel primary of one function and not of another | `TestNavAndXpdrSystems` |
| COM 2 apart from COM 1; a system the aircraft lacks | `TestIndependentComSystems`, `TestSystemTheAircraftLacks` |
| Two autopilot controllers on the demo aircraft | `TestAPControlsOnTheDemoAircraft` |
| A controller with a GFC: no fight, no loop | `TestAPControlsWithAFlightControlSystem` |
| Autopilots of one and of two types: joining, keys on any, failover, no loop | `panels/all/apshare_test.go` |
| A unit's direct write refused | `TestUnitMayNotBypassItsSystem` |
| A CSV panel as a unit | `TestCSVPanelIsAUnit` |
| The rules alone: no loop, joining, two edits at once, following | `TestSharedNoLoop` and the other `TestShared*` |

Where it differs from the proposal:

- **Changes made in the simulator.** The proposal had the actuator
  publish them with a new version. Built: the units follow the read-back
  themselves (rule 4). Nothing extra travels, and a panel that is not a
  unit is handled the same way.
- **The autopilot.** The proposal made `fshub.ap` a unit of AP 1 beside
  the GFC. With "first in is the primary" a controller started first would
  have locked the GFC out. Built: the controls are their own function, and
  the computer takes them.
- **The OBS** is not in `NAV_CMD`. It is the HSI's, and stays `NAV_OBS`.
- **COM knob steps** are 25 kHz channels, as the simulators' step events
  are. An 8.33 kHz channel goes in by a direct set (the GTN's keypad).
  The stepping fallback of `navbus/com.go` is used only with an older
  gateway.
- **CSV panels and the X-Plane UDP facade** are units of every function,
  because they can write any variable. The Systems page of the settings leaves
  them out of its grids while they are on system 1, even as the primary:
  they have no display or state of their own, and listed they filled
  every grid.

Not done, or not checked:

- No run with MSFS or X-Plane. `NAV_RADIO_STANDBY_SET` is new: the MSFS
  events (`NAV1_STBY_SET_HZ`, `NAV2_STBY_SET_HZ`) and the X-Plane dataref
  write have not been checked against a simulator.
- No simulator handler reports a second GPS, so GPS 2 still runs inside
  fshub only. There is no AP 2: an aircraft has one autopilot.
- The handlers report two COM and two NAV radios for every aircraft. An
  aircraft with one COM ignores the COM 2 writes.
- A unit that is not the primary gets no sign of it on its screen. It
  does not need one: its changes reach the simulator through the primary.
- The baro setting and the OBS belong to no system. (The audio panel became
  one with protocol 1.11.)

#### Shared avionics state: the invariants (2026-12-31)

The panels work the aircraft's avionics together, from any host. These
rules hold for every state that more than one panel can show or change. A
new function must keep all of them; the code is in `panels/avsys`.

**Who owns the state**

1. *One owner for each value.* It is the aircraft when the simulator has the
   value (radios, transponder, heading bug, selected altitude), else the
   system's units together (autopilot modes, the flight plan). Never both.
   Sensor data has one source, and no panel changes it.
2. *A value is in one place on the bus.* An autopilot's shared settings leave
   out the heading bug, as `AP_STATE` has it.
3. *The gateway holds no state of its own.* A new gateway rebuilds everything
   from the simulator and the units.

**How a change travels**

4. *Any unit can change the system*, whether or not it is the primary, and
   the change shows on every unit.
5. *Only a new input raises the version*: a pilot's action on any unit, or a
   mode change the primary's computer makes itself (a capture, a disconnect).
   Receiving, following and joining never do.
6. *The newest version wins, the same on every unit*: the counter, then the
   address or instance of the sender. Equal or older versions do nothing.
7. *An input the pilot just made is never overwritten by an older one* that
   arrives late.
8. *The units come to rest.* After one input, the versions and the writes to
   the simulator stop.

**Joining and leaving**

9. *A unit that joins takes the system's state.* Its start-up state has no
   version and is never adopted.
10. *The state outlives the unit it was set on*: any unit left can give it to
    one that joins.
11. *The state does not outlive the units.* A copy left in a cache is never
    adopted, so an autopilot can't engage from an old one.

**Who reaches the aircraft**

12. *One writer.* Only the sim panel writes to the simulator, and for each
    system it takes one unit, the primary.
13. *Only the gateway chooses the primary*, and publishes the choice (`avsys`).
    Units always send, and never work it out for themselves. The first unit in
    is the primary. For the autopilot, the unit the pilot switches on is.
14. *The primary changes only when it stops sending or leaves*, or, for the
    autopilot, when the pilot switches another on while none flies. Never in
    flight by a key. When the primary leaves, the next has the same state, so the
    aircraft flies on.
15. *A standby can't disturb the aircraft except by a pilot's action on it.*
    What it senses itself, or a stall of its host, changes nothing.
16. *One autopilot flies.* Either the servos (the primary flight control
    system) or the simulator's own autopilot. When the servos engage they
    switch the simulator's off; when the pilot switches the simulator's on, the
    servos let go.

**Units of different types**

17. *A unit takes what it has of the state*, and leaves the rest as it was.
18. *The primary has the last word* on what the system does. The others show
    that, not what they asked for.

**How the shared code keeps rules 9 to 11 and 15** (2026-12-31; a panel adds
nothing of its own):

- *Handing on.* A shared object (`fpl`, `gps.link`, `afcs.settings`) is owned
  by the unit the state was set on. When that unit goes, every unit that took
  the state from it puts it as its own object, with the version the state had
  (`relay` in the object, `avsys.ObjectShare` `Orphaned` and `HandOn`). None has
  to be chosen, as they all send the same version, and no unit that has the
  state loads it again. Older hosts do not know `relay`: they load the same
  state once more.
- *Leaving.* The bus forgets the objects of a panel that left, of one that
  started again at the same address, and of an fshub that started again. A
  panel that starts to watch gets only the objects of panels on the bus. After
  a host was away, its objects are fetched again.
- *Standby.* `avsys.APShare.FlownBy` says whether another unit flies, and
  keeps the last answer while the gateway is away. A standby runs no monitor
  and changes no mode, so one that lost the network, and its sensors with it,
  does not switch the autopilot off when it is back, and flies on if it then
  has to take over.

**A new autopilot type** gets all of this from the shared code. It must:

1. have the AP role and publish `SERVO_CMD`, `AFCS_STATE` and `AP_SHARED`
   (`avsys.APShare` `Describe` and `Tick`);
2. implement `avsys.APUnit`: its settings out, the system's settings in, and
   a count of the controls worked, which is how a pilot's action is told from
   the unit's own changes;
3. ask `APShare.FlownBy` each step, and as a standby change nothing by
   itself;
4. never look at another unit's type, or decide whether it is the primary;
5. have a line in `apFlyHDG` (`panels/all/outlive_test.go`).
   `TestEveryAutopilotShares` fails until it has, and then runs every pair of
   types through the same steps: share, lose the network, take over, hand on,
   and start off after all have gone.

Not kept: when a network splits into two parts that each have a gateway, each
part has its own primary. When they join, the newest input wins, also when it
was a disconnect in the part without the aircraft.
**The primary autopilot** (user decision, 2026-12-31). With a GFC 600 and a
System 50 on AP 1, first in made the order in which the hosts start decide
which one flies. Now the one switched on does:

- `AP_SHARED` carries `Engaged`: the version that switched the autopilot on,
  and so the unit. The gateway's arbiter (`panels/sim/avsys.go`) makes that unit
  the primary when the version is new and the present primary flies nothing.
  The old primary waits up to 1 s for that before it answers for itself.
- Switched on means on when it was off, or AP pressed on one unit while
  another is on in STB. A mode key in STB engages the unit that is on.
- A control head (a Honeycomb Bravo) is no autopilot. Its AP key works the
  primary: the autopilot switched on last, or the first one in.
- When the primary leaves, the next in line takes over in the same modes. The
  old one, back, does not get its place back until it is switched on.
- A gateway from before 1.13 keeps first in.

#### Protocol minor 1.6 (GPS integrity)

Added so a navigator can downgrade an approach it can no longer assure
(`gns/nav/integrity.go`, `gns/checks/2026-11-29-integrity.md`); corpus
`bus/testdata/1.6/`:

- `GPS_POSITION` grows `Integrity` (flags: reported, SBAS in use) and
  the horizontal and vertical protection levels in metres. An older sender
  leaves the flags zero, and readers then do not monitor integrity.
- `SimFailureNames` grows `GPS_SBAS` and `GPS_INTEGRITY`. They are
  failures of the gateway's GPS sensor panel, not of the simulator, so the
  sim panel offers them on every simulator (capabilities
  `sim.failure.gps_sbas` and `sim.failure.gps_integrity`) and keeps them
  itself. They are lost when the gateway moves, as the simulator's own
  failures are.

**GPS altitude (2026-12-22, no new minor).** `GPS_POSITION` `AltFt` is the
GPS altitude: true feet above mean sea level (MSFS `PLANE ALTITUDE`, X-Plane
`elevation`). `AIR_DATA` `AltIndFt` is the altimeter's. Gateways before this
sent the altimeter's in both on MSFS, and the true altitude in both on
X-Plane. The record is the same, so older and newer instances work
together; with an older gateway the readers get the old values. Terrain,
traffic, synthetic vision, airspace and the GPS glidepath use the GPS
altitude; charted and selected altitudes use the altimeter
(`gns/checks/2026-12-22-gps-altitude.md`).

**Controls a simulator lacks (2026-12-22, no new minor).** `SIM_SET`,
`SIM_INC` and `SIM_SET_STRING` answer `UNSUPPORTED` when the simulator link
has no action for the variable, with the reason as text. Gateways before
this answered OK and did nothing. `docs/simulator-controls.md` lists what
each link can do; a test writes it from the action tables. An `OK` means
the command went to the simulator, not that the aircraft obeyed it.

#### Protocol minor 1.7 (pause)

Added so the instructor can pause the simulator beside moving the
aircraft; corpus `bus/testdata/1.7/`:

- Command `SIM_PAUSE` (0x0008): paused or resumed. The sim panel serves it
  when its simulator can (`fs.Pauser`, capability `sim.pause`), and then
  sets `Paused` in `SIM_INFO`, which no sender filled before.
- Handlers: the demo aircraft (its clock stops); MSFS (`PAUSE_SET`, state
  from the `Pause` system event); X-Plane (`pause_on` and `pause_off`,
  state from `sim/time/paused`).
- A move (`SIM_POSITION`) now also sets the heading indicator to the
  compass: MSFS sends `HEADING_GYRO_SET`, X-Plane zeroes the
  `dg_drift_*` datarefs. Before, a directional gyro kept the heading it had
  before the move (seen in the FS2024 PA28: 111° out).
- The sim panel refuses a `SIM_POSITION` that would leave the aircraft
  below 50 kt in the air. A move of an aircraft MSFS held at 0 kt, with
  "keep the airspeed", stalled it at 23,600 ft.
- Checked live on FS2024 on 2026-12-01 (`msfs/instructor_live_test.go`):
  pause and resume, and the heading indicator after a 90° turn. The
  X-Plane handlers are covered only by building so far.

#### Protocol minor 1.8 (hand flying)

Added so the flight test panel (`panels/flightctl`) flies the aircraft by
hand instead of through autopilot modes; corpus `bus/testdata/1.8/`:

- Label `STICK` (0x04D0): the hand controls. It carries the axes held
  (`AxisRoll`, `AxisPitch`), a bank to hold and an elevator position,
  -1..1. It is resent at least 10 times a second. A record with no axes
  lets go.
- The sim panel's `Servo` extension (new capability `stick`) applies the
  newest fresh `STICK` while the autopilot's `SERVO_CMD` drives no axis.
  A held bank becomes a roll command for the servo loop, which holds it
  (at most 45°). A held pitch puts the elevator where the stick says. The
  extension gives the controls back when the stick lets go or is older
  than 500 ms. The autopilot comes first: while it drives any axis, the
  stick is ignored.
- The flight test panel no longer has HDG, NAV and ALT buttons or the
  altitude UP and DN. It is still a unit of the AP controls, for its
  heading bug knob and its AP DISENGAGE button. While an autopilot is
  engaged (`AP_STATE` master, or `AFCS_STATE` AP), its stick is off and
  lets go of anything it held; AP DISENGAGE clears the AP master bit of
  the AP controls, as any autopilot head does.
- The demo aircraft holds the altitude it is at when the dynamic model
  gives the pitch axis back (after LEVEL, or an autopilot disconnect).
  Before, it went back to the last selected altitude.
- Since 2026-12-29 the flight test panel is the Demo Aircraft window. It
  shows the demo aircraft from outside and works with the demo aircraft
  only (capability `sim.DEMO`), so `STICK` no longer flies MSFS or
  X-Plane. Its type (`fshub.flightctl`), its short name (`FLT`) and
  `STICK` are as they were. Its stick takes the aircraft from the demo's own
  pilot; only fshub's autopilot keeps it
  ([check record](../panels/flightctl/checks/2026-12-29-demo-aircraft-window.md)).
- Since 1.12 `STICK` can also hold a pitch attitude (`PitchHold`,
  `PitchDeg`), through the servos' pitch axis with autotrim, and the window
  uses that instead of the elevator position. See minor 1.12.
- Since 2026-12-30 the window has cloud, with a slider for its base. The
  cloud is only in the window that sets it: nothing goes on the bus, and
  two windows can differ
  ([check record](../panels/flightctl/checks/2026-12-30-cloud-and-runways.md)).
- Not yet tried on MSFS or X-Plane. Two flight test panels holding the
  stick at once fight: the newest record wins each time.

#### Protocol minor 1.10 (turn rate ahead)

Added so an autopilot rolls into a fly-by arc on time; corpus
`bus/testdata/1.10/`:

- `GPS_STEERING` grows two fields at its end: `TurnRateOK` and
  `TurnRateDegS`. The rate is the turn rate of the steered path 2 s
  ahead of the aircraft for a 15° arc (half the roll-in at 5°/s, plus half
  a second), positive to the right (`Solution.SteerRate`, `gns/nav`). It
  is given on straight legs (0) and in fly-by turns. In holds, procedure
  turns, DME arcs and the turn onto a direct-to, `TurnRateOK` is false.
- The GFC 600 commands the bank of that rate when it is given, and
  otherwise takes it from how fast the steering course turns, as before.
  Taking it from the course, it rolled in after the arc had started. It
  then ran 0.03 NM wide of the arc at its standard-rate bank limit, and
  went 12 degrees past the final course (X-Plane, YSBK, 2026-12-06).
- An older navigator sends no rate (`TurnRateOK` decodes as false); an
  older GFC ignores it.

#### Protocol minor 1.11 (audio panel)

Added for the GMA 340 (`docs/gma340-design.md`); corpus
`bus/testdata/1.11/`:

- `AUDIO_CMD` (0x0360): what an audio panel wants: the COM radio to talk on,
  the receivers heard, marker mutes, sensitivity, power, and the lights no
  simulator has. Its units are the system AUDIO 1.
- `AUDIO` (0x0370), from the sim panel: the simulator's audio panel, the
  markers received, and whether the pilot transmits.
- The sim panel lists AUDIO 1 only when its simulator handler can set the
  audio panel (`fs.AudioPanel`). `ComName` in `COM_NAV` now follows the
  simulator's transmitter.
- With an older gateway the panel works its lights, but nothing reaches the
  simulator.

#### Protocol minor 1.12 (hand flying by angle)

Added so the Demo Aircraft window's stick holds a pitch angle; corpus
`bus/testdata/1.12/`:

- `STICK` grows two fields at its end: `PitchHold` and `PitchDeg`, the
  pitch attitude to hold. The sim panel's servos fly it as they fly an
  autopilot's, with autotrim (at most 30°). It replaces the elevator position
  in the same record, which let the pitch and the climb wander as the speed
  changed.
- `PitchHold` is not a bit of `Axes`: with an older gateway the stick
  banks, and the pitch does nothing.

#### Protocol minor 1.13 (shared autopilot settings)

Added so that all the autopilots of AP 1 show and do the same (user report,
2026-12-31: a System 50 switched on on a second host did not show that the
first was on); corpus `bus/testdata/1.13/`:

- `AP_SHARED` (0x04E0), from every flight control system: the engaged modes
  (`APMode*` bits), standby, REV and GPSS, the turn knob, the altitude, vertical
  speed and airspeed held, the version, and the version that switched the autopilot on
  (`Engaged`), which chooses the primary.
- A flight control system from before it sends none and takes none: update
  every host that runs one.

### Testing with MSFS

**Automated, with MSFS running** (`go test -tags integration ./...`):

| Test | Checks |
|---|---|
| connect | `msfs.NewFS2020` opens and reports FS2020 or FS2024. |
| data groups | Every group arrives within 2 s of being demanded, and stops when demand is dropped (R1). |
| write and read back | COM standby, heading bug, NAV OBS: set, read the new value, restore the old one. |
| facility | One airport and one navaid fetch; the airport list on MSFS 2024. |
| calculator code | With the bridge installed: evaluate, execute, watch. Skipped without it. |
| gateway | A whole instance with the sim panel: a second in-process instance sees sensor labels and gets a `SIM_SET` through. |

These tests restore what they change and never move the aircraft. They
are skipped by the normal `go test ./...`, so CI stays simulator-free.

**The flight scenario** (manual, about 20 minutes, the same every phase):

1. MSFS 2024, a default piston single, parked at an airport with an RNAV
   approach. fshub on the FS host; a second instance on another host with
   a GTN; a GDU in a browser.
2. Parked: check radios, transponder, lights and the avionics switch
   from a panel, and that each reads back.
3. Enter a flight plan on `GTN#1`. Take off. Engage the autopilot in NAV
   and confirm the simulator follows the navigator.
4. Direct-to a fix, then load and activate the approach. Fly it to
   minimums on the autopilot.
5. During cruise: spin the heading bug and altitude select quickly; tune
   COM 1; restart the second instance; restart the gateway instance.
6. Pause, change the time of day and move the aircraft with the
   simulator's map. Panels must follow without stale data.

**What to record each time**, in `docs/checks/YYYY-MM-DD-msfs-<phase>.md`
(the check-record layout from `AGENTS.md`):

- simulator frame rate with fshub off and on (MSFS developer mode FPS
  display, same spot, same weather);
- SimConnect messages per second in and out, parked and in cruise;
- bus frames and bytes per second by label (`fshub bus dump`);
- fshub CPU and memory on each host;
- what matched, what differed, what was not tested.

**Pass rule.** A phase is done when the unit tests, the integration
tests and the flight scenario pass, and the frame rate and SimConnect
load are no worse than the previous record.

**Not covered by MSFS runs:** X-Plane parity (R1 demand, R4 step 6, R5
bindings) needs the same scenario on X-Plane 12, under the `xplane` build
tag. Do that at the end of R1, R4 and R5.
