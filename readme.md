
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

## The Go package

FS Hub is a Go package that provides a set of functions for interacting with Flight Simulator. It includes functions for controlling various aspects of the simulator such as the alternator, heading bug, altitude, flaps, spoiler, and magnetos.

## Installation

To install FS Hub, you can use `go get`:

```bash
go get github.com/irai/fshub
```

```golang
import "github.com/irai/fshub"

h:= fs.NewFS2020()

// Turn off the alternator
if err := h.FSSet(fs.Alternator, 0, 1); err != nil{
    log.Fatal(err)
}

// Set the heading bug to 90 degrees
if err := h.FSet(fs.InstrumentHeadingBug, 0, 90); err != nil {
    log.Fatal(err)
}

// Increase the heading bug 
if err := h.FSInc(fs.InstrumentHeadingBug, 0, +1); err != nil {
    log.Fatal(error)
}


// Set the flaps to detent 1
err = h.FSSet(fs.ControlFlaps, 0, 1)

// Set engine 1 trottle to 30%
err = h.FSSet(fs.EngineThrottle, 1, 30)


```
