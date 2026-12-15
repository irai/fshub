# GMA 340 audio panel (`garmin.gma340`)

A GMA 340-style audio panel. It selects the COM radio the pilot talks on,
and which radios, idents and marker tones the pilot hears. The simulator
makes the sound: fshub sets the simulator's audio panel and plays nothing
itself.

Sources (clean-room rules, see `gns/README.md`):

- *GMA 340 Pilot's Manual*, Garmin, 2001 ("PG", with its page number), read
  as web text, with the front panel figure on its page 2.
- *GMA 340 Installation Manual*, 190-00149-01 Rev L ("IM"), as a page
  summary only.
- No trainer was observed. The front is our own drawing.

The design, and how the two simulators are driven, is in
[docs/gma340-design.md](../../../docs/gma340-design.md).

## Controls

Click or touch a key. Drag a knob, or turn the mouse wheel over it; with
shift, the wheel turns the large ring.

| Control | Key name | What it does |
|---|---|---|
| COM 1, 2, 3 MIC | `COM1MIC`... | The radio to talk on. It is always heard. |
| COM 1, 2, 3 | `COM1`... | Adds or removes that radio's audio. It stays on when the MIC moves. |
| COM 1/2 | `COM12` | Split COM. Light only; it puts the MIC on COM 1. |
| NAV 1, NAV 2, DME, ADF | `NAV1`, `NAV2`, `DME`, `ADF` | Ident audio. |
| MKR/MUTE | `MKR` | Marker audio. Over a marker it mutes the tone until the signal ends. |
| SENS | `SENS` | Marker sensitivity, HI or LO. |
| SPKR, PA | `SPKR`, `PA` | Light only. |
| PILOT, CREW | `PILOT`, `CREW` | Intercom isolation. Light only. |
| TEST | `TEST` | All lights on for 2 s. |
| Left small knob | knob `PILOT` | Turned fully down: off, with the pilot on COM 1 alone. Its volume is drawn only. |
| Other knobs | `PILOT_OUTER`, `COPILOT`, `COPILOT_OUTER` | Drawn only. Tap the right small knob to pull it out (passenger volume). |

The marker lamps show the simulator's marker receiver, whatever is selected.
The MIC light blinks while the pilot transmits, where the simulator reports
it (MSFS only).

"Light only" means the simulators have nothing to drive. Two audio panels
still show the same lights.

## In the code

- `gma340.go`: the panel, its keys and its knobs. `press` is the whole key
  logic, without a bus.
- `draw.go`: the front. `lookOf` works out every light.
- The panel is a unit of AUDIO 1. The shared state is in
  `panels/avsys/audio.go`, and the gateway's side in `panels/sim/audio.go`.

Set `GMA_SCREENSHOTS` to a folder to save pictures of the front from
`go test ./panels/garmin/gma340`.

## Not done

- The photocell is drawn only: the lights do not dim.
- COM 3 lights, but the simulator handlers reach two COM radios. The
  simulator stays on the radio it had.
- The GMA 340 Dual ADF model (two ADF keys, no split COM).
