# Check record: waypoint lookup at the gateway (2026-12-26)

A navigator on another host looks an ident up at the gateway when its own
database lacks it. This covers the GTN and GNC units, the GNS 530 and the
G1000, which share the database (`gns/navdb`).

**Sources**: no change to what the pilot sees in the guides. The best match
beside the entry is as the trainer shows it; only where it comes from is new.

**Evidence**: the tests below. A lookup of PRT, SITS and YORG in the lists of
a real gateway cache (not in the repository). Not yet tried on a Raspberry Pi.

| Behaviour | Source | Test |
|---|---|---|
| A fix the unit lacks shows as the best match while it is typed, and Enter puts it in the flight plan | trainer (best match) | `TestKeypadGatewayFix` |
| A host that never gets the gateway's lists finds fixes and airports as they are spelled and on Enter | fshub | `TestWaypointFoundAtGateway` |
| An exact ident comes before a longer one; duplicates come nearest first | trainer (best match) | `TestWaypointIndex` |
| Each ident is asked once in 30 seconds, or 2 seconds after a failure | fshub | `TestFinder` |
| Descriptors and lists arrive when the gateway's firewall drops incoming TCP | fshub | `TestRequestsWithIncomingTCPBlocked` |

Limits:

- Enter waits up to 1.5 seconds for the gateway, then for the airport's
  record as before.
- The gateway's waypoint list does not say what kind a waypoint is, so a VOR
  or NDB found this way is an intersection, with no frequency.
- An ident the unit's own database already has is not asked for, even if the
  gateway has a nearer one of the same name. The lists bring that one when
  they arrive.