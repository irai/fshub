
# FS Hub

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
