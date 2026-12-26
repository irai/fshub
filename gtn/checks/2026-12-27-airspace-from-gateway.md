# Check record: airspace on hosts without an airspace file (2026-12-27)

Airspace was drawn only on a host with an OpenAir file, in practice the one
with X-Plane. A GTN on a Raspberry Pi showed none. The gateway now sends the
airspace around the aircraft to every host that has no file. This covers the
GTN 625, GTN 635, GNC 355, GNS 530, G1000, GDU 1210 and GI 275.

**Sources**: no change to how airspace is drawn or announced; see
`2026-11-23-system-xpdr-terrain-airspace-catalog.md`.

**Evidence**: the tests below. X-Plane's own file, passed through the bus
encoding and drawn on a GTN 635 near Bankstown. Not yet tried on a Raspberry
Pi.

| Behaviour | Source | Test |
|---|---|---|
| Hosts that are not the gateway get the airspace around the aircraft, whatever panel they show, and more as it moves on | fshub | `TestAirspaceReachesOtherHosts` |
| A host with a file of its own keeps using it | fshub | `TestAirspaceReachesOtherHosts` |
| Class, limits, frequency, agency and boundary survive the encoding; an airspace already known is not announced again | fshub | `TestEncodeDecode` |
| New data leaves the Map Menu's Airspace key as the pilot left it | fshub | `TestAirspaceUpdateKeepsSettings` |

Limits: the gateway needs a file (X-Plane installed on it, or `-airspace`).
A map panned more than about 225 NM from the aircraft can miss airspace.
