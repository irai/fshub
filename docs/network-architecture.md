# fshub network architecture

Status: built (all nine phases of the build plan, 2026-11-24). The design
below is kept as written; "Implementation status" lists where the code
differs and what has not been tested on real hardware.

## Implementation status

| Phase | Where | Notes |
|---|---|---|
| 1 bus core | `bus/codec`, `bus/labels`, `bus` | Registry lock and golden corpus enforced by tests. The panel contract is in package `bus` (not a new `panel` package; `panel/` stays the legacy CSV transport). |
| 2 gateway | `bus/election.go`, `panels/sim` | Claim races are ranked by protocol minor, then instance id (see step 5). |
| 3 hardware host | `panels/csvpanel` | Every instance hosts USB serial and TCP :8080 CSV panels. |
| 4 software panels | `panels/garmin/*`, `panels/navbus`, `panels/sim/coupler.go` | The coupler and `PROC_FETCH` are extensions of the sim panel. Procedures travel as the simulator's raw facility data (JSON object), and each navigator builds them with its own waypoints. |
| 5 objects | `gns/nav/shared.go`, `panels/navbus/crossfill.go`, `panels/navdata` | Plan changes are detected by comparing a snapshot each update instead of a hook in every editing page. GTN and GNS share one crossfill group (`crossfill:garmin`). Nav data sharing covers the OurAirports CSVs only. |
| 6 zero-config, Pi | `app`, `display`, `bus/fallback.go`, `install/` | Bare `fshub` runs the app. Old CSV panels are detected and work in it, so the pre-network hub command was removed. Install scripts are provided, not an SD image. |
| 7 native USB | `firmware/fsbuspico`, `firmware/pico`, `panels/native` | A native Pico is recognised by its identify answer (protocol `fsbus-1.0`), not by frame magic. |
| 8 more panels | `panels/gdu`, `panels/simple`, `panels/instructor` | |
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
| `controller` connects to the sim *and* accepts panels on TCP :8080 and USB serial. Panels must connect to that one process. | Split it in two. **Accepting panels** (USB enumeration, identify, CSV) goes into every instance, as the hardware panel host. **The sim connection** becomes the gateway role, held by one instance. |
| Pico panels speak CSV over USB serial with a crc8 check (`panel/serial.go`), sending `set_n`, `inc_n`, `set_s` and subscribing to `notification` groups. | They keep working unchanged through a CSV adapter in the host instance (see "Hardware panels"). Later, a native fsbus link over the same USB cable. |
| `cmd/gns` and `cmd/gtn` each open their own sim connection and their own `link.Coupler`. | Software panels read the bus through a `netSource` that implements the existing `Source` interface. Only the gateway writes GPS output to the sim. |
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
| What a Pi shows | On first boot with a screen and no panel chosen, a full-screen picker: "This screen is a GTN 650 / GNS 530 / GDU…". The choice is saved on the device. With one known screen size, the likely choice is pre-selected. |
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
- An instance that hears nothing from a peer for 2 s marks it gone, along with
  all its panels. Consumers flag those panels' data as failed.
- **Fallback when multicast is blocked**: an instance that has heard no
  heartbeats for 5 s, while the OS reports a usable network, sends a UDP
  broadcast "who's there" to 255.255.255.255:4570. Any instance that answers
  is added as a unicast peer. The gateway then **relays** bus frames to its
  unicast peers. Users never see this.
- Windows: the installer adds the firewall rule for UDP 4570 and the TCP
  service port. This is the one thing that would otherwise trip users up.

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
   connected, from the highest epoch heard, refreshed within the last 1.5 s.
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

- No gateway heartbeat for 1.5 s → the gateway is lost. Start again at step 3.
- The gateway reports `sim disconnected` for more than 5 s (the sim was closed
  or crashed) → run the election again. The old gateway keeps trying as well,
  and the first to reconnect wins as usual.
- A gateway that loses the sim steps down by itself after 5 s.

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

So a failover costs one missed second, with no data to migrate. Keep it that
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
`SIM_CALC_WATCH`, `NAV_SOURCE_SELECT`, `PROC_FETCH` and the EFB commands,
and owns the coupler. Winning the election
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
   time it out after 2 s. Its address stays reserved for 10 minutes so it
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
  matters for `SIM_INC`: one knob click must not tune twice.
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
| `SIM_SET` | var, index, float value | switch panels (lights, battery, alternator, magnetos, fuel pump, pitot heat, flaps, gear, parking brake, carb heat), AP panel (`AP_MASTER`, `AP_HEADING_HOLD`, ... `AP_FLC_HOLD`), radios (`COM_RADIO_STANDBY_SWAP`, `NAV_RADIO_STANDBY_SWAP`, `COM_RADIO_ACTIVE_TOGGLE`), GTN XPDR page (`TRANSPONDER`, `TRANSPONDER_IDENT`), throttle quadrant (`THROTTLE`, `MIXTURE`, `PROPELLER_PITCH`) | CSV `set` / `set_n`; `FSSet` in `cmd/gtn/source.go` and `cmd/gns/source.go` |
| `SIM_INC` | var, index, signed steps | knobs: `HEADING_BUG`, `AP_ALTITUDE`, `AP_VERTICAL_SPEED`, `BARO_SETTING_MB`, `NAV_OBS`, `ELEVATOR_TRIM`; GNS COM/VLOC knobs (`COM_RADIO_FREQ_WHOLE`/`_FRACT`, `NAV_RADIO_FREQ_WHOLE`/`_FRACT`); transponder digits | CSV `inc` / `inc_n`; `FSInc` in the GNS radio code |
| `SIM_SET_STRING` | var, index, string | GTN XPDR page (`TRANSPONDER_STATE`: STBY/ON/ALT) | CSV `set_s`; `FSSetString` in `cmd/gtn/source.go` |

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
   drops to 1 Hz.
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
- The instructor station and failure injection cover hardware panels too.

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
| **X-Plane UDP** (`BECN`, `RREF`, `DREF`, `CMND`, `DATA`) | The sim's own API: subscribe to dataref floats, write datarefs, run commands, find X-Plane by its beacon. | Poor. It connects a client to one sim, with no peers, no panel identity, no acks (`DREF` writes are fire-and-forget) and floats only. Its vocabulary is X-Plane dataref names, which MSFS doesn't share. | Medium. Many hobby tools speak it. fshub already uses it to reach X-Plane, and already sends `BECN` and `DATA` for EFB apps (`controller.broadcastPlanePos`). | **Adapt.** Keep it as a sim connector. Add an optional *X-Plane UDP facade* on the gateway so X-Plane-UDP tools also work with MSFS through fshub. |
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
4. MobiFlight board host.
5. FIX Gateway bridge.

## One binary, any role

```
fshub                      # zero-config: discover, elect, host USB panels (CSV or native);
                           #   on a Pi with a screen, show the saved panel or the first-boot picker
fshub -panel gtn625        # also run a software panel here (on this host's screen if it has one)
fshub -web :8700           # serve the browser pages on another port
fshub bus dump             # tool: watch frames, the instance table and the election
```

- **Panel registry**: see "Unified panel model". `cmd/gns` and `cmd/gtn`
  become `panels/garmin/gns530` and `panels/garmin/gtn650`.
- **Display backends**:
  - `browser`: today's HTTP server and `screen.png`, sending frames only on
    change via server-sent events.
  - `fb`: Linux framebuffer or DRM for output and evdev for touch, so a Pi
    needs no Chromium. The renderer is already pure Go.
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
   - `/` has three parts: the panels on this instance, the services, and
     every panel on the bus (with a link to the instance that hosts each
     one);
   - panels are not added. Every panel type with a screen or a page is on
     by default and runs on each instance. Each one can be turned off or on
     for that instance, and the choice is kept across restarts;
   - services with nothing to look at (EFB output, the X-Plane facade, the
     FIX Gateway feed) are off by default and are turned on the same way.
     They run only on the gateway, because they send the simulator's data
     to other programs. Other instances link to the gateway's page.
