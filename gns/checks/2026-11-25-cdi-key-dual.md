# Check record: CDI key with two navigators (2026-11-25)

## Sources

- GNS 530W Pilot's Guide, CDI key: the key selects whether GPS or VLOC drives
  this unit's own CDI/HSI output. It does not choose between navigators.
- Typical dual-navigator installations: a separate GPS1/GPS2 source switch,
  or a PFD's CDI/NAV source softkey, chooses which navigator drives the HSI
  and the autopilot.
- Not observed on the trainer: the trainer has only one unit and no HSI
  source switch.

## Evidence

- `TestRemoteGNSRadiosAndCDI` (`panels/all`): a GTN and a GNS on the bus.
  - With the GTN selected as the nav source, the GNS CDI key switches the GNS
    to VLOC, and CDI_SOURCE stays on the GTN, on GPS.
  - After the source switch selects the GNS, the CDI key moves the HSI to
    NAV1 (CDI_SOURCE VLOC, source the GNS).
- Run with `-race`. No manual run in the simulator yet.

| Behaviour | Source | Test |
|---|---|---|
| CDI key toggles this unit's CDI between GPS and VLOC | PG, CDI key | `gns/unit` vloc tests |
| CDI key does not take the HSI from another navigator | PG, CDI key; installation practice | `TestRemoteGNSRadiosAndCDI` |
| CDI key on the selected navigator moves the HSI to VLOC | PG, CDI key | `TestRemoteGNSRadiosAndCDI` |
| With no CDI_SOURCE yet, the CDI key behaves as for the selected navigator | single-unit installation | not tested separately |

## Differences and not done

- A GNS that is not the selected source shows VLOC on its own screen
  (Default NAV CDI), but no second HSI shows its output: fshub has one HSI.
- The GDU's source label is still the only cockpit source switch. A hardware
  GPS1/GPS2 switch is not mapped yet.
- Not flown in MSFS or X-Plane with two navigators.
