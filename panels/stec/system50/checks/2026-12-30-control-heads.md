# Check record: autopilot buttons on other panels (2026-12-30)

## Sources

- User report: the autopilot buttons of a Honeycomb Bravo did nothing with
  the demo aircraft. The System 50 was running, and it took no commands from
  control heads.
- S-TEC System Forty / Fifty Pilot's Operating Handbook: 1.4.1 (ON/OFF, the
  knob's push, NAV, APR), 1.4.2 (ALT).

## Evidence

- `go test ./panels/all -run TestBravoWorks`: a Bravo's button reports to the
  autopilot, on the in-process bus with the demo aircraft.
- Not yet checked with the real Bravo, X-Plane or MSFS.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| AP switches on in STB, and off from a mode | POH 1.4.1 | `TestBravoWorksTheSTEC50` |
| No mode button does anything with the AP off | POH 1.4.1 | `TestBravoWorksTheSTEC50` |
| HDG and STB alternate; from NAV, HDG goes to HDG | POH 1.4.1 | `TestBravoWorksTheSTEC50` |
| ALT alternates, with a roll mode engaged | POH 1.4.2 | `TestBravoWorksTheSTEC50` |
| It starts off, whatever the heads asked for before | user request 2026-12-22 | `TestBravoWorksTheSTEC50` |
| AP works again after it was switched off at the unit | user report | `TestBravoWorksTheSTEC50`, `TestBravoWorksTheGFC600` |

## Differs or not done

- In STB the heads see AP off, so AP pressed again leaves it on.
- FD, VS and IAS do nothing: the unit has none.