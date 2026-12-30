# Check record: VFR waypoints (2026-12-30)

The navigators find VFR waypoints from a file the user supplies
(`navdb.LoadVFRFile`; see "VFR waypoints" in `gns/README.md`). This covers the
GTN and GNC units, the GNS 530 and the G1000, which share the database.

**Sources**: no change to what the pilot sees in the guides. The best match
beside the entry is as the trainer shows it; only where it comes from is new.

**Evidence**: the tests below, and a load of the user's own file (not in the
repository).

| Behaviour | Source | Test |
|---|---|---|
| A VFR waypoint is found by its code and shows its name | fshub | `TestLoadVFRFile`, `TestKeypadVFRWaypoint` |
| It takes the place of the same fix of another source, not of a navaid | fshub | `TestLoadVFRFile` |
| Its switch is apart from that of the fixes | fshub | `TestVFRWaypointSwitch` |
| A new, changed or removed file is taken with no restart | fshub | `TestVFRFile` |
| A file is imported from the Data page; a bad one changes nothing | fshub | `TestVFRImport` |

Limits:

- It is drawn with the intersection symbol, and is among the nearest
  intersections. Real units may use another symbol: not checked.
- Only the host that has the file finds the codes.
