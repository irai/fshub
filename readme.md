
# FS Hub

FS Hub is a Go package that provides a set of functions for interacting with Flight Simulator. It includes functions for controlling various aspects of the simulator such as the alternator, heading bug, altitude, flaps, spoiler, and magnetos.

## Installation

To install FS Hub, you can use `go get`:

```bash
go get github.com/yourusername/fshub
```

```golang
import "github.com/yourusername/fshub"

// Turn off the alternator
err := fshub.FSAlternatorOff()
if err != nil {
    log.Fatal(err)
}

// Set the heading bug to a specific value
err = fshub.FSSetHeadingBug(90.0)
if err != nil {
    log.Fatal(err)
}

// Increase the heading bug by a specific value
err = fshub.FSIncHeadingBug(10.0)
if err != nil {
    log.Fatal(err)
}

// Decrease the altitude
err = fshub.FSDecAltitude()
if err != nil {
    log.Fatal(err)
}

// Increase the altitude
err = fshub.FSIncAltitude()
if err != nil {
    log.Fatal(err)
}

// Set the flaps to a specific position
err = fshub.FSSetFlaps(0.5)
if err != nil {
    log.Fatal(err)
}

// Set the spoiler to a specific value
err = fshub.FSSetSpoiler(1.0)
if err != nil {
    log.Fatal(err)
}

// Turn off the magnetos
err = fshub.FSMagsOff()
if err != nil {
    log.Fatal(err)
}

// Turn on the right magneto
err = fshub.FSRightMagON()
if err != nil {
    log.Fatal(err)
}

// Turn on the left magneto
err = fshub.FSLeftMagON()
if err != nil {
    log.Fatal(err)
}
```
