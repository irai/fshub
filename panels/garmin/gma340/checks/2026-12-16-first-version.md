# Check record: GMA 340 audio panel (2026-12-16)

## Sources

- *GMA 340 Pilot's Manual*, Garmin, 2001, cited as "PG" with its page
  number. Read as web text, and its front panel figure (PG 2) as a web page.
  Summarised in our own words; nothing is copied.
- *GMA 340 Installation Manual*, 190-00149-01 Rev L, cited as "IM": a page
  summary only.
- No trainer was observed.

## Evidence

- Tests, all without a simulator:
  - `panels/garmin/gma340`: `TestPress`, `TestLights`, `TestLayout`,
    `TestKnobDrag`, `TestDraw`.
  - `panels/all` (`audio_test.go`), over the in-process bus with the fake
    simulator and the demo aircraft.
  - `msfs` and `xplane` (`audio_test.go`): reading the variables and
    datarefs. `TestNamesExist` finds every dataref in the `DataRefs.txt` of
    the installed X-Plane 12.
- Two faults put in on purpose (the panel following its MIC radio's audio
  key; `AUDIO` without the muted override) each made these tests fail.
- Seen running in a browser, on the gateway with the demo aircraft, on the
  in-process bus: COM 2 audio, COM 2 MIC, COM 1 MIC, NAV 1, MKR, SENS, a
  marker muted and the mute ending, power off and on. This run found that a
  drag stopped turning a knob when the pointer left it; that is fixed.
- **Not tried with MSFS or X-Plane.**

## What matches

| Behaviour | Source | Test |
|---|---|---|
| A MIC key selects the radio to talk on; its audio is always heard | PG 4 | `TestPress`, `TestAudioMicAndListen` |
| A radio added with its audio key stays on whichever MIC is selected | PG 4 | `TestAudioMicAndListen` |
| The MIC light blinks about once a second while transmitting | PG 4 | `TestLights` |
| Split COM: pilot on COM 1; a second press ends it | PG 4 | `TestPress` |
| Off connects the pilot to COM 1; all lights out | PG 4 | `TestAudioPower`, `TestLights` |
| NAV, DME and ADF keys switch ident audio | PG 5 | `TestPress` |
| PILOT and CREW isolate; neither lit is ALL | PG 6 | `TestPress` |
| MKR with a signal mutes the tone until the signal ends, the light stays on | PG 8 | `TestMarkerMute` |
| MKR without a signal deselects | PG 8 | `TestPress` |
| SENS switches between HI and LO, with a light for each | PG 8 | `TestPress`, `TestLights` |
| Marker lamps: blue outer, amber middle, white airway and inner, whatever is selected | PG 8 | `TestLights` |
| The order of the controls | PG 2 figure | By eye |

## What differs or is our own choice

- The audio key of the MIC radio does nothing. The guide says the radio is
  always heard, not what its key does then.
- A MIC key ends split COM. The guide gives only the second press.
- The selections are kept through power off and on. The guide text does not
  say.
- TEST lights the lamps for 2 s after a press, not while held.
- The intercom, speaker, PA and split keys work their lights only.
- The volume and squelch knobs are drawn only. The photocell does not dim
  the lights.

## To check in a running simulator

- MSFS: whether `MARKER_BEACON_SENSITIVITY_HIGH` sets or toggles; whether
  `ADF SOUND:1` is the right index; that the ten variables arrive as one
  block. DME has no read-back.
- X-Plane: whether `audio_selection_com_auto` keeps a COM radio on after its
  audio is switched off; DME on the NAV receivers.
- Both: aircraft with their own audio panel code may ignore these controls.
