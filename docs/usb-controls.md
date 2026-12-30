# USB control devices

Throttle quadrants, switch boxes and other units that Windows sees as a game
controller. fshub reads them and does what the settings say for each control.
The first one is the Honeycomb Bravo.

## What fshub can't do

A RealSimGear bezel is a serial port, and only one program can have it. A
game controller is not like that: every program can read it at the same
time. fshub can't take it from the simulator, so:

- every control starts with its usual action: what it is labelled for;
- a control does that **and** whatever the simulator has assigned to it.
  Clear it in the simulator if both act, or set it to **Not used** in
  fshub, which then does nothing with it;
- fshub never reads or changes the simulator's own control settings.

## In the settings

A device plugged in has its own section on its host's page, under Controls.
The switch is always there. Click **Buttons and switches** to open the rest:

- **Use this device in fshub** turns the whole device on or off. Off, fshub
  closes it, turns its lights off and does nothing with its controls. The
  actions are kept for when it is turned on again;
- **Last control used** names the control you just worked, so you can find
  it in the list;
- **Lights show the aircraft** turns fshub's use of the lights on or off;
- **Use all** gives every control its usual action, and **Clear all** sets
  them all to **Not used**;
- each control has a list of actions. Only actions that suit it are listed:
  a switch can't be a heading knob.

A switch does nothing when fshub starts or the device is plugged in. It acts
when it is moved.

A knob turned fast changes the heading, course and altitude five steps a
detent.

## How it works

| Part | What |
|---|---|
| `hid` | Finds, reads and writes USB game controllers, always shared. Windows only: on Linux no device is found. |
| `panels/adapters/usbcontrol` | The panel type `adapter.usbcontrol` (short name `USB`, code `0x0406`). `Devices` are the models, `Actions` what a control can do. |
| `app/usbcontrol.go` | Looks for devices every 5 s, keeps them on the bus, and makes their settings. |

- A device is a unit of the systems its actions change (`avsys.Controls`),
  and of no others. An action that adds a system makes the panel join the bus
  again.
- Autopilot actions work the controls of AP 1. That is the GFC 600 or the
  System 50 when it runs, else the aircraft's own autopilot. The way there is
  the same with X-Plane, MSFS and the demo aircraft: the device's panel sends
  to the bus, and the gateway to the simulator that is running.
- The demo aircraft does not read the device, as X-Plane and MSFS do. A
  control set to Not used does nothing there.
- The choices are saved by model and USB serial number, as
  `usbcontrol.<model>.<serial>.do.<control>`.

## Adding a device

1. Find its USB vendor and product id, and record what it sends:

   ```powershell
   $env:HID_CAPTURE="294b:1901"; $env:HID_SECONDS="60"; go test ./hid -run TestLiveCapture -v
   ```

   Work each control in a known order while it runs.
2. Add a `Device` to `usbcontrol.Devices`: where its buttons start in the
   report, its controls, and the usual action of each. See `bravo.go`.
3. If it has lights, write its `Lights` function.
4. Add an action to `usbcontrol.Actions` if it needs a new one. Never change
   the meaning of an id: ids are in people's settings.
5. Add its control map to this document.

The settings need no change.

## Honeycomb Bravo

USB id `294B:1901`. The input report is 19 bytes:

| Bytes | What |
|---|---|
| 0 | report id, 0 |
| 1 to 12 | six levers, two bytes each, low byte first |
| 13 to 18 | 48 buttons, one bit each, button 1 in the lowest bit of byte 13 |

It sends a report about once a second when nothing moves.

Recorded on the user's own unit on 2026-12-30.

| Control | Buttons | Usual action |
|---|---|---|
| HDG, NAV, APR | 1, 2, 3 | the mode |
| REV | 4 | none: fshub has no back course command |
| ALT, VS, IAS | 5, 6, 7 | the mode |
| AUTOPILOT | 8 | autopilot on or off |
| Knob | 13 clockwise, 14 anticlockwise | what the selector says |
| Flaps lever | 15 down, 16 up | flaps one step |
| Selector at IAS, CRS, HDG, VS, ALT | 17, 18, 19, 20, 21, held | which knob it is |
| Trim wheel | 22 nose down, 23 nose up, once a detent | elevator trim |
| Gear lever | 31 up, 32 down, held | landing gear |
| Switches 1 to 7 | 34/35 to 46/47, up (on)/down (off), held | battery, alternator, avionics, fuel pump, landing, nav lights, strobes |

The feature report sets the lights: the report id, then four bytes with a
bit for each light (`bravoLights`). Lit one by one
and checked by eye on the same unit (`TestLiveLights`). fshub lights
the autopilot modes, the gear, the fuel pump and the parking brake. The
warning lights stay off, because fshub has no sure source for them.

Not tried with a simulator yet.
