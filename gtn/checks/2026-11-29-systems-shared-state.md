# Check record: systems for every function, with shared state (2026-11-29)

## Sources

- No pilot's guide section covers this: it is how an installation wires
  its units, and how fshub keeps several panels on one radio, transponder
  or autopilot the same. The model follows `2026-11-28-systems.md`: units
  numbered by system, as the SDI of ARINC 429 data tells them apart.
- GTN 6XX/7XX Pilot's Guide: the COM standby and flip-flop, the XPDR
  code, mode and IDENT. Nothing in how one unit behaves changed; what
  changed is where its changes go. Not re-read for this.
- GFC 600 Pilot's Guide (190-01488-00 Rev H): the GMC 605 keys (AP, FD,
  HDG, NAV, APR, ALT, VS, IAS) that a control head's modes are mapped to.
  Not re-read for this.
- Trainer: not run.

## Evidence

- `panels/avsys`: `TestVersionOrder`, `TestSharedNoLoop`, `TestSharedJoin`,
  `TestSharedSimultaneous`, `TestSharedFollow`, `TestObjectShare`.
- `panels/all` (`systems_test.go`): `TestComSystemSharedState`,
  `TestComSystemOnTheDemoAircraft`, `TestPrimarySurvivesGatewayFailover`,
  `TestNavAndXpdrSystems`, `TestIndependentComSystems`,
  `TestSystemTheAircraftLacks`, `TestAPControlsOnTheDemoAircraft`,
  `TestAPControlsWithAFlightControlSystem`,
  `TestUnitMayNotBypassItsSystem`, `TestCSVPanelIsAUnit`.
- Changed to the new behaviour: `TestRemoteGNSRadiosAndCDI`,
  `TestRealSimGearBezel`, `TestXPlaneFacade`, `TestMobiFlightBoard`,
  `TestDisplaysControllersAndInstructor`.
- `bus/labels`: the golden corpus `bus/testdata/1.5/` and the registry
  lock.
- Manual: none. No run with MSFS or X-Plane.

| Behaviour | Source | Test |
|---|---|---|
| A panel with a COM radio, a NAV radio or an XPDR page is a unit of COM 1, NAV 1 or XPDR 1 unless the profile moves it | installation model | `TestComSystemSharedState`, `TestIndependentComSystems` |
| The first unit in is its system's primary; a later unit is not | design | `TestComSystemSharedState` |
| Tuning any unit shows on every unit of the system | design | `TestComSystemSharedState`, `TestComSystemOnTheDemoAircraft` |
| A change reaches the simulator once, through the primary | design | `TestComSystemSharedState` (count of writes) |
| A value the simulator does not take: the units return to the simulator's value, and it is written once | design | `TestComSystemSharedState` |
| A change made in the simulator shows on every unit and is not written back | design | `TestComSystemSharedState` |
| The primary switched off: the next unit takes over | design | `TestComSystemSharedState` |
| A new gateway keeps the primary | design | `TestPrimarySurvivesGatewayFailover` |
| NAV swap and 50 kHz steps; transponder code, mode and digits | simulators' step sizes | `TestNavAndXpdrSystems` |
| IDENT pressed once idents once, whichever unit it is pressed on | GTN PG (IDENT) | `TestNavAndXpdrSystems` |
| A panel is the primary of one function and not of another | design | `TestNavAndXpdrSystems` |
| A unit on COM 2 tunes COM 2 and leaves COM 1 alone | installation model | `TestIndependentComSystems` |
| A system the aircraft lacks works between its units and never reaches the simulator | design | `TestSystemTheAircraftLacks` |
| Two autopilot controllers show the same modes and references; a key on either reaches the aircraft's autopilot once | design | `TestAPControlsOnTheDemoAircraft` |
| With a GFC on AP 1, a controller's key is the GFC's key, the controller shows the GFC's modes, and the aircraft's own autopilot is not written | GFC PG (keys), design | `TestAPControlsWithAFlightControlSystem` |
| The heading bug set on a controller is the aircraft's, with or without a GFC | GFC PG 2.3 (the bug is the PFD's) | both AP tests |
| A unit that writes its own system's variable directly is refused | design | `TestUnitMayNotBypassItsSystem` |
| A CSV panel's set and inc lines change its system's state | design | `TestCSVPanelIsAUnit` |

## Differs or not done

- Not run with MSFS or X-Plane. The new `NAV_RADIO_STANDBY_SET` (MSFS
  `NAV1_STBY_SET_HZ` and `NAV2_STBY_SET_HZ`, X-Plane
  `nav1_standby_frequency_hz` written in units of 10 kHz) has not been
  checked against a simulator.
- A COM knob step on a unit is one 25 kHz channel, as the simulators'
  step events are. The real GTN and GNS step 8.33 kHz channels when set
  to that spacing; here an 8.33 kHz channel goes in from the keypad.
- A unit that is not the primary shows no sign of it. On a real dual
  installation each unit has its own radio; several heads on one radio
  is fshub's model for a cockpit that mixes panels.
- Two changes to one system at the same moment: the newer wins and the
  other is lost.
- A control head's FLC key is the GFC's IAS key. The head's VS knob sets
  the aircraft's selected vertical speed; it does not turn the GFC's
  wheel.
- The handlers report two COM and two NAV radios for every aircraft.
