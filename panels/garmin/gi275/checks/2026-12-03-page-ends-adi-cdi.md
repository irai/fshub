# Check record: GI 275 page ring ends and the ADI's CDI source (2026-12-03)

## Sources

- The real unit, as described by the user (a GI 275 pilot): the Large
  knob does not wrap round the pages. At the first or last page a further
  turn is taken but goes nowhere, and a half circle flashes at the left or
  right edge of the screen; the pilot then turns the other way. Garmin has
  no PC trainer for the GI 275.
- GI 275 Pilot's Guide, 190-02246-01 Rev. T ("GI 275 PG"), section 2-16
  (NAV Options: CDI Source selects the ADI CDI's source, a GPS or a
  VOR/LOC).

## Evidence

- `go test ./panels/garmin/gi275/`: `TestPageRing` (stops at both ends,
  the side of the mark, the mark drawn and gone after 1.2 s), `TestNav`
  (GPS1 in magenta with its glidepath, no deviation without a navigator),
  `TestADICDISource` (a push and the knob step the source; the crew
  profile keeps it).
- Screenshots with `GI_SCREENSHOTS`: `gi275-page-end.png` (the mark on the
  right of the Fuel page) and `gi275-adi-gps1.png` (the ADI with GPS1),
  looked at.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| The Large knob stops at the first and last pages; it does not wrap | Real unit (user) | `TestPageRing` |
| A turn past the end flashes a half circle at that side of the screen | Real unit (user) | `TestPageRing` |
| A rapid counter-clockwise turn still goes to the ADI | GI 275 PG 1.4 | `TestPageRing` |
| NAV > CDI Source picks the ADI CDI's source: VOR1/LOC1 or GPS1, and GPS2 with a second navigator | GI 275 PG 2-16 | `TestADICDISource` |
| On a GPS source the ADI's CDI shows the navigator's deviation, TO/FROM and course in magenta, and the VDI its glidepath or VNAV path | GI 275 PG 2-16, 2-17 | `TestNav` |

## What differs or is not done

- The mark's size, colour, flash rate (200 ms on, 200 ms off) and length
  (1.2 s) are ours: the description gives none of them.
- Superseded by `2026-12-03-unit-cdi-source.md`: the CDI source is now
  one for the unit, on every page.
- The ADI's CDI source is the ADI display's own choice. It does not change
  the HSI's CDI source, which couples the autopilot. Whether the real unit
  links the two is not checked.
- There is no VOR2/LOC2: fshub reads one NAV receiver.
