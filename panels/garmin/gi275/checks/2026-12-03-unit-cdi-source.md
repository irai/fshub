# Check record: GI 275 CDI source for the unit (2026-12-03)

## Sources

- The real unit, as described by the user (a GI 275 pilot): the CDI
  source is set once for the unit. VOR selected on the CDI page shows on
  every other page until it is changed again on any page. Each touch of
  the CDI button steps to the next nav source.
- GI 275 Pilot's Guide, 190-02246-01 Rev. T, 2-16 (CDI Source).
- No trainer exists for the GI 275.

## Evidence

- `go test ./panels/garmin/gi275/`: `TestOneCDISource` (the ADI's CDI,
  its NAV Options and the CDI button show the one source), `TestNav`
  (the ADI draws the unit's GPS source in magenta with its glidepath).
- `go test ./panels/all/`: `TestGI275CDIButtonSteps`, on the in-process
  bus with a GTN 625 and a GNS 530, both on GPS 1: three touches of the
  CDI button give VLOC, GPS, VLOC.
- Not run in the app with a simulator.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| One CDI source for the unit, shown on the ADI, HSI, HSI Map and CDI pages | Real unit (user) | `TestOneCDISource` |
| A source set on one page stays on the others until changed | Real unit (user) | `TestOneCDISource` |
| Each touch of the CDI button steps to the next source | Real unit (user) | `TestGI275CDIButtonSteps` |
| CDI Source in the ADI's NAV Options changes the same source | Real unit (user), GI 275 PG 2-16 | `TestOneCDISource` |

## What differs or is not done

- The cause of the three touches: the button stepped through every
  navigator, each shown as "GPS1". Navigators on one GPS system are now
  one source (`efis.CDIOptions`), named by the system's number
  ("GPS1", "GPS2").
- The ADI's own CDI Source setting in the crew profile (`adiCDI`) is
  gone; a saved one is ignored.
- With Standby SYNC > CDI Source off, the one source is the unit's own
  instead of the system's (unchanged).
- The GDU 1210's CDI key steps the same way (`efis.CDIOptions`); it has
  no bus test of its own.
