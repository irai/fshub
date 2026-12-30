# RealSimGear serial protocol

RealSimGear makes hardware bezels (GNS530, GTN, G1000 and others) that
connect over USB. This document records the protocol the units send, and
how fshub uses it.

Everything here was observed on the user's own RealSimGear GNS530 gen4 on
2026-11-24, by listening to its serial port while pressing each control.
Nothing was disassembled or read from RealSimGear software. Other models
are expected to use the same message format with other control names. Check
each model by capturing it before adding it.

## Device

| Item | Value |
|---|---|
| USB vendor id | `32B6` (RealSimGear) |
| USB product id | `0802` for the GNS530 gen4 |
| USB interface | composite device; CDC serial on interface 0 |
| USB description | `RealSimGear GNS530 gen4` |
| USB serial number | the same as the serial number in the identification line |
| Line settings | 115200 8N1, DTR and RTS on. The baud rate does not matter on USB CDC. |
| Firmware seen | `4.2.7-g4` |

Only one program can have the port open. If RealSimGear's own connector
has it, any other open fails with "access denied".

## Framing

- ASCII text, one message per line. Each line ends with `\n` (no `\r`).
- The unit sends without being asked. No host message was needed, and no
  host-to-unit message is known yet.
- The first byte of a line often arrives in its own USB read, and the rest
  about 2 ms later. A reader must buffer until `\n`.
- Lines that a reader does not know should be skipped, so newer firmware
  keeps working.

## Messages

| Form | Meaning |
|---|---|
| `\####<fields>#/` | Identification, sent every 3 s and as soon as the port is opened. |
| `BTN_<name>=1` | Button `<name>` pressed. |
| `BTN_<name>=0` | Button `<name>` released. |
| `ENC_<name>_UP` | Knob `<name>` turned one detent clockwise. |
| `ENC_<name>_DN` | Knob `<name>` turned one detent anticlockwise. |

`<name>` is upper case with underscores, for example `COM_FF` or
`FMS_INNER`. A name can itself contain underscores, so a knob name is
everything between `ENC_` and the final `_UP` or `_DN`.

### Identification line

```
\####RealSimGear#RealSimGear-GNS530#1#4.2.7-g4#0226140420#/
```

Split the text between `\####` and `#/` on `#`:

| Field | Example | Meaning (inferred) |
|---|---|---|
| 1 | `RealSimGear` | vendor |
| 2 | `RealSimGear-GNS530` | model: says which control map applies |
| 3 | `1` | unit number (likely GPS 1 or 2) |
| 4 | `4.2.7-g4` | firmware version |
| 5 | `0226140420` | serial number |

### Buttons

A button sends a press and a release. There is no long-press message: the
host times holds from the two. A normal press lasted about 200 ms.

### Knobs

A knob sends one message per detent and no value. At normal speed there
were 200 to 300 ms between detents. No acceleration was seen, so the host
may add its own.

## GNS530 control map

Model field `RealSimGear-GNS530`.

### Buttons

| Message | GNS 530 control | `gns/unit` key |
|---|---|---|
| `BTN_COM_FF` | COM flip-flop | `KeyCOMFlip` |
| `BTN_NAV_FF` | VLOC flip-flop | `KeyVLOCFlip` |
| `BTN_NAV_COM_TOG` | left small knob push (PUSH C/V) | `KeyLeftPush` |
| `BTN_FMS` | right small knob push (PUSH CRSR) | `KeyRightPush` |
| `BTN_ZOOM_UP` | RNG key, upper half | `KeyRNGUp` |
| `BTN_ZOOM_DN` | RNG key, lower half | `KeyRNGDown` |
| `BTN_DIRECT` | Direct-to | `KeyDirect` |
| `BTN_MENU` | MENU | `KeyMENU` |
| `BTN_CLR` | CLR | `KeyCLR` |
| `BTN_ENT` | ENT | `KeyENT` |
| `BTN_CDI` | CDI | `KeyCDI` |
| `BTN_OBS` | OBS | `KeyOBS` |
| `BTN_MSG` | MSG | `KeyMSG` |
| `BTN_FPL` | FPL | `KeyFPL` |
| `BTN_VNAV` | VNAV | `KeyVNAV` |
| `BTN_PROC` | PROC | `KeyPROC` |

The RNG rows assume `ZOOM_UP` is the upper half of the rocker (zoom out).

### Knobs

| Message | GNS 530 control | `gns/unit` knob |
|---|---|---|
| `ENC_COM_OUTER_UP` / `_DN` | left large knob | `LeftOuter` |
| `ENC_COM_INNER_UP` / `_DN` | left small knob | `LeftInner` |
| `ENC_FMS_OUTER_UP` / `_DN` | right large knob | `RightOuter` |
| `ENC_FMS_INNER_UP` / `_DN` | right small knob | `RightInner` |

### Not seen

The COM power/volume knob, the VLOC volume knob and their pushes sent
nothing during two captures. They may be wired only to the unit's own
power, or not reported at all.

The fixture `panels/adapters/realsimgear/testdata/gns530-gen4.txt` holds
one of each message, with the serial number replaced.

## How fshub uses it

The adapter is `panels/adapters/realsimgear` (panel type
`adapter.realsimgear`, short name `RSG`, code `0x0405`). The app hosts it
in `app/realsimgear.go`.

- **Detection.** Every 5 s the app lists USB serial ports and picks those
  with vendor id `32B6`. It does not open a port to see it, so a unit is
  listed even when it is turned off or another program has it.
- **Settings.** A RealSimGear section appears under Controls on the host's settings page only
  when a unit is plugged in. Each unit has a switch. Units are on by
  default, so no setting is needed. The choice is saved per unit, by USB
  serial number, as `realsimgear.<serial>` in the instance's settings.
- **Turning a unit off** removes it from the bus and closes its port at
  once, so RealSimGear's own connector can use it.
- **Capture.** For a unit that is on, the app opens the port and waits up
  to 4 s for the identification line. If the port is in use, it tries
  again quietly every 5 s and shows "waiting" in the settings.
- **Driving the navigator.** The bezel sends `KEY` and `KNOB` commands to a
  panel with the `keys.gns530` capability. It picks the one whose unit
  number matches the bezel's (`GNS#1` for unit 1), else the lowest unit. It
  chooses again for every command, so it follows the GNS to another host.
- **Holds.** A button sends `KEY` when released. If it is held for 1 s, it
  sends `KEY` with hold instead, and the release sends nothing. This
  matches the GNS 530's face.
- **Knob coalescing.** Detents less than 30 ms apart go out as one `KNOB`
  command with a step count.
- Commands go out in order on one goroutine.

## Adding a model

1. Capture the unit: open its port at 115200 and log every line while
   pressing each control in a known order.
2. Add a `Model` to `realsimgear.Models`, keyed by the identification
   line's model field, with the capability of the panel it drives and its
   button and knob names.
3. Add a fixture under `testdata/` and a test that every control maps.
4. Add its control map to this document.
