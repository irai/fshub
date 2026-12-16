# GMA 340 audio panel: design

Status: **built** (2026-12-16), tested without a simulator. The MSFS and
X-Plane sides have not been tried live: see "To check in the running
simulators". "Where it differs from the proposal" lists what changed while
building.

The GMA 340 (`garmin.gma340`) replaced the placeholder `fshub.audio` panel.
It selects the COM radio the pilot talks on, and which radios, idents and
marker tones the pilot hears. The simulator makes the sound. fshub sets the
simulator's audio panel and plays no audio itself.

## Sources

- *GMA 340 Pilot's Manual*, Garmin, 2001, cited as "PG" with its page
  number. It was read as web text, with the front panel figure (PG 2).
- *GMA 340 Installation Manual*, 190-00149-01 Rev L, cited as "IM". Only a
  page summary was read.
- X-Plane: `DataRefs.txt` and `Commands.txt` of the installed X-Plane 12.
- MSFS: the SDK's radio navigation event and variable pages (2020 edition).
  The MSFS 2024 pages could not be read.

## What was wrong before

`COM_RADIO_ACTIVE_TOGGLE` never reached the simulator. `SetComRadio`, in
both `msfs/events.go` and `xplane/xplane.go`, only changed a field in fshub's
memory. The audio panel's light moved, but the simulator went on
transmitting on the radio it had. `COM_NAV`'s `ComName` reported the same
field, so a change made in the simulator's cockpit never showed.

The new handler code fixes both. `ComName` now follows the simulator's
transmitter, and radio index 0 means the radio the simulator transmits on.

## Controls

| Control | Behaviour | Source | In fshub |
|---|---|---|---|
| COM1, COM2, COM3 MIC | Selects the radio to talk on. Its audio is always heard. | PG 4 | Simulator |
| COM1, COM2, COM3 | Adds or removes the radio's audio. It stays on whichever MIC is selected. | PG 4 | Simulator |
| COM 1/2 | Split COM: pilot on COM 1, copilot on COM 2. A second press cancels. | PG 4 | Light only |
| NAV1, NAV2, DME, ADF | Ident audio on or off | PG 5 | Simulator |
| MKR | Marker audio, see below | PG 8 | Simulator |
| SENS | Marker sensitivity; the HI or LO light shows it | PG 8 | Simulator |
| Marker lamps | Blue outer, amber middle, white airway/inner. Not affected by the audio selection. | PG 8 | From the simulator |
| SPKR, PA | Cabin speaker and passenger address | PG 5 | Light only |
| PILOT, CREW | Intercom isolation. No light means ALL. | PG 6 | Light only |
| TEST | Lights every lamp | PG 3, IM 18 | Panel only |
| Left small knob | Power, then pilot intercom volume | PG 4, 6 | Power works; volume is drawn only |
| Other knob rings | Intercom volume and squelch | PG 6 | Drawn only |

- **Transmitting**: the selected MIC light blinks about once a second while
  the microphone is keyed (PG 4). MSFS reports this (`PILOT TRANSMITTING`).
  No X-Plane dataref for it has been found, so there the light stays steady.
- **MKR pressed with a marker signal**: mutes the tone and the light stays
  on. The mute ends when the signal does (PG 8).
- **MKR pressed with no signal**: deselects marker audio (PG 8).
- **Power off**: the pilot is connected to COM 1 (PG 4). All lights go out.
- **COM3**: fshub's simulator handlers reach two COM radios. The COM3 keys
  light, but the actuator writes nothing for them and leaves the simulator
  on its last radio.

## Layout

One wide front, about 5 to 1, in the order of the guide's figure (PG 2). The
panel draws its whole front, as the GFC 600 does, because `panels/face` keys
have no lights.

```
 (A)(O)(M)   MKR    COM1    COM2    COM3     o   NAV1   NAV2  DME    ADF    TEST
  ( o )      HI LO  COM1    COM2    COM3     o   COM    SPKR         PILOT  ( o )
  PILOT      SENS   MIC     MIC     MIC          1/2    PA           CREW   COPILOT
```

Every key but SENS and TEST has a green light. No Garmin artwork, logo or
font is used.
## Bus

Audio becomes a function in `panels/avsys`, so two audio panels agree with
each other and only the primary drives the simulator.

| Item | Value |
|---|---|
| Function, role | `audio`, system AUDIO 1 only |
| Panel type | `0x010E garmin.gma340`, short name `GMA` |
| Command label | `0x0360 AUDIO_CMD`: what the panel wants |
| Read-back label | `0x0370 AUDIO`: what the simulator has |
| Protocol | minor 1.11, with corpus `bus/testdata/1.11/` |

`AUDIO_CMD` holds `Mic` (1 to 3), `Listen` (bits for COM1-3, NAV1-2, DME,
ADF1-2, MKR), `Mutes`, `ICS`, `Switches` (off, high sensitivity, split,
speaker, PA), then the version and flags every system command has.

`AUDIO` holds `Mic`, `Listen`, `Known` (bits for the sources this simulator
reports) and `State` (sensitivity, markers received, muted, transmitting).

The settings no simulator has (split, speaker, PA, `ICS`) travel in
`AUDIO_CMD`, so a second panel shows the same lights.
### Rules this function adds

1. **Heard = `Listen` plus the MIC radio.** The panel keeps the two apart.
   With COM1 MIC selected and COM2 added, choosing COM2 MIC and then COM1 MIC
   leaves COM2 on, as on the unit. The actuator writes the heard set.
2. **Following the simulator**: a panel takes `Mic` and the other bits from
   `AUDIO`, but never the `Listen` bit of the MIC radio. The simulator shows
   that radio as heard either way.
3. **MIC first.** A simulator may change its receivers when the transmitter
   moves. The actuator writes the transmitter, then the receivers.
4. **Mute is a count of presses**, like the transponder ident, so a repeated
   frame never mutes twice. The gateway turns the marker sound off
   and turns it on again when the signal ends. That second write has no new
   version behind it: it is the one exception to "write on a new version
   only". While muted, `AUDIO` still reports MKR as selected.
5. **Power off** makes the actuator select COM 1 alone. Closing the panel or
   losing its host writes nothing.

## Simulator mapping

| Function | MSFS | X-Plane 12 (`sim/cockpit2/radios/actuators/`) |
|---|---|---|
| MIC | `PILOT_TRANSMITTER_SET` (0, 1) | `audio_com_selection` (6, 7) |
| COM audio | `COM1_RECEIVE_SELECT`, `COM2_...` | `audio_selection_com1`, `_com2` |
| NAV ident | `RADIO_VOR1_IDENT_SET`, `VOR2` | `audio_selection_nav1`, `_nav2` |
| DME ident | `RADIO_DME1_IDENT_SET` | `audio_dme_enabled` |
| ADF ident | `RADIO_ADF_IDENT_SET` | `audio_selection_adf1` |
| Marker audio | `MARKER_SOUND_TOGGLE`, only when it differs | `audio_marker_enabled` |
| Marker mute | sound off, then on | sound off, then on |
| Sensitivity | `MARKER_BEACON_SENSITIVITY_HIGH`, only when it differs | `marker_sens` (0 high, 1 low) |
| Marker signal | `MARKER BEACON STATE` | `sim/cockpit2/radios/indicators/over_outer_marker`, ... |

A handler offers this through a new optional interface, `fs.AudioPanel`, in
the way `fs.Pauser` works. The sim panel lists the `sys:audio:1:sync`
capability only when the handler has it. Without it the panel still lights
and shares its state. The demo aircraft implements it in memory.

To check in the running simulators:

- MSFS: `MARKER_SOUND_SET` is documented as unused, so the toggle is needed.
  The sensitivity event has no description and may be a toggle. No variable
  for DME sound was found, so DME may have no read-back.
- X-Plane: whether `audio_selection_com_auto` needs setting, and how DME on
  the NAV receivers (`audio_selection_dme1`) relates to `audio_dme_enabled`.
- Both: aircraft with their own audio panel code may ignore these controls.

## Where it differs from the proposal

- **Layout**: the proposal's order was a sketch. The figure has MKR and SENS
  left of the COM keys, and COM 1/2 under NAV 1.
- **Marker mute** works the same way for both simulators, so the handlers
  have no mute call. X-Plane's mute command is not used.
- **Marker sensitivity** in X-Plane is a dataref, which can be read back,
  and not the two commands.
- **Split COM** also puts the MIC on COM 1, where the guide has the pilot.
- **COM_RADIO_ACTIVE_TOGGLE** from an audio panel becomes a MIC change. From
  any other panel it is the pilot's hand in the simulator, and the audio
  panels follow.

Tests (`panels/all/audio_test.go`):

| Case | Test |
|---|---|
| A MIC press writes once and the writes stop; COM 2 stays on; COM 3 | `TestAudioMicAndListen` |
| A change made in the simulator shows and is not written back | `TestAudioFollowsTheSimulator` |
| Two panels agree; the second takes over | `TestTwoAudioPanels` |
| A mute ends with the signal, and MKR stays selected | `TestMarkerMute` |
| Power off and on | `TestAudioPower` |
| The panel on the gateway itself; a toggle from another panel | `TestAudioPanelOnTheGateway`, `TestAudioOnTheDemoAircraft` |

## Open points

- The guide text read says nothing about what the unit remembers at power
  up. Built: it keeps its last selections while fshub runs.
- The GMA 340 Dual ADF has two ADF keys and no split COM. This is the
  standard model, with one ADF key.
- A Pico panel sending the same key names.
