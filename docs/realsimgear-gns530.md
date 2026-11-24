# RealSimGear GNS530 serial protocol

This records what a RealSimGear GNS530 gen4 sends on USB. It was observed on
the user's own unit on 2026-11-24 by listening to the serial port. Nothing
was disassembled or read from RealSimGear software.

## Device

| Item | Value |
|---|---|
| USB ID | VID `32B6`, PID `0802` (composite device, CDC serial on interface 0) |
| USB description | `RealSimGear GNS530 gen4` |
| Port on the test machine | COM4 |
| Line settings | 115200 8N1, DTR and RTS on. The baud rate does not matter on USB CDC. |
| Firmware seen | `4.2.7-g4` |

The panel scanner in `panel/serial.go` never opens this port, because it
opens only Pico ports (VID `2E8A`).

## Framing

- ASCII text. Each message ends with `\n` (no `\r`).
- The first byte of a message often arrives in its own USB read, and the
  rest arrives about 2 ms later. A reader must buffer until `\n`.
- The device sends without being asked. No host message was needed.

## Identification line

The device sends this every 3 seconds:

```
\####RealSimGear#RealSimGear-GNS530#1#4.2.7-g4#0226140420#/
```

The fields between `#` separators:

| Field | Value | Meaning (inferred) |
|---|---|---|
| 1 | `RealSimGear` | vendor |
| 2 | `RealSimGear-GNS530` | model |
| 3 | `1` | unit number (likely GPS 1 or 2) |
| 4 | `4.2.7-g4` | firmware version |
| 5 | `0226140420` | serial number, the same as the USB serial number |

The line starts with `\####` and ends with `#/`. The model field tells a 530
from other RealSimGear units.

## Buttons

A button sends `BTN_<name>=1` when pressed and `BTN_<name>=0` when released.
A normal press lasted about 200 ms. The device sends no separate long-press
message, so the host times holds itself (COM flip hold for 121.500, CLR hold
for the default NAV page).

| Message | GNS 530 control | `gns/unit` key |
|---|---|---|
| `BTN_COM_FF` | COM flip-flop | `KeyCOMFlip` |
| `BTN_NAV_FF` | VLOC flip-flop | `KeyVLOCFlip` |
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
| `BTN_NAV_COM_TOG` | left small knob push (PUSH C/V) | `KeyLeftPush` |
| `BTN_FMS` | right small knob push (PUSH CRSR) | `KeyRightPush` |

The RNG rows assume `ZOOM_UP` is the upper half of the rocker (zoom out).
Check this against the unit's map once it is wired up.

## Knobs

A knob sends one message per detent and has no `=` value. `UP` is clockwise
and `DN` is anticlockwise.

| Message | GNS 530 control | `gns/unit` knob |
|---|---|---|
| `ENC_COM_OUTER_UP` / `_DN` | left large knob | `LeftOuter` |
| `ENC_COM_INNER_UP` / `_DN` | left small knob | `LeftInner` |
| `ENC_FMS_OUTER_UP` / `_DN` | right large knob | `RightOuter` |
| `ENC_FMS_INNER_UP` / `_DN` | right small knob | `RightInner` |

At normal turning speed there were 200 to 300 ms between detents. No
acceleration was seen in the messages, so the host may add its own.

## Not captured yet

These controls exist on the 530 but sent nothing during the captures:

- COM power/volume knob and its push (squelch);
- VLOC volume knob and its push (ident).

They may be wired only to the unit's own power, or not reported at all.

It is also not known whether the device accepts any message from the host
(for example a backlight level). Capture these before relying on them.

## Handling it in fshub

The adapter is `panels/adapters/realsimgear` (panel type
`adapter.realsimgear`, short name `RSG`). The app hosts it in
`app/realsimgear.go`.

- Every 5 s the app looks for USB serial ports with VID `32B6`. It opens
  each one and waits up to 4 s for the identification line. The unit sent
  it as soon as the port was opened. No setting is needed.
- If RealSimGear's own connector has the port open, the open fails and the
  app tries again quietly. The two programs never share the port.
- The bezel sends `KEY` and `KNOB` commands to a panel with the
  `keys.gns530` capability. It picks the one whose unit number matches the
  bezel's (`GNS#1` for unit 1), else the lowest unit. It chooses again for
  every command, so it follows the GNS if the GNS moves to another host.
- A button sends `KEY` when released. If it is held for 1 s, it sends `KEY`
  with hold instead, and the release sends nothing. This matches the
  browser bezel.
- Knob detents less than 30 ms apart go out as one `KNOB` command with a
  step count.
- Commands go out in order on one goroutine.
