# Check record: duplicate idents (2026-12-31)

Which waypoint an entered ident means when several have it. This covers the
GTN and GNC units, the GNS 530 and the G1000, which share the lookup.

**Sources**: no change to what the pilot sees in the guides. The nearest of
duplicates was already the rule in fshub; what a real unit does with no
position was not checked.

**What was wrong**: with no position from the simulator, "nearest" was measured
from latitude 0, longitude 0, so `PSP` gave Palm Springs and `PRT` Porto in a
cockpit near Sydney. The GNS 530 took the first in its list, near or not, also
in flight.

**Evidence**: the tests below. The fault was seen on a running fshub with no
position (`PRT` gave Porto on the GTN 635).

| Behaviour | Source | Test |
|---|---|---|
| The nearest to the position, then to the last position | fshub | `TestKeypadDuplicateNoPosition`, `TestLookupRef` |
| With no position yet, the nearest to the last waypoint of the plan | fshub | `TestLookupRef` |
| Then the nearest to the home airport, else the user's VFR waypoint | fshub | `TestFindHome` |
| The GNS 530 takes the nearest too | fshub | `TestSpellDuplicate` |
| The home airport is set on any host, for all | fshub | `TestHomeAirport`, `TestHomeAirportKept` |

The home airport is Bankstown (YSBK) until the user changes or clears it.

Not done: a list of the duplicates to choose from. The units take the nearest.
