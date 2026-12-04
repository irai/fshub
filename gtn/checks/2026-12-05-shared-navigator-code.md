# Check record: code shared with the GNS unit (2026-12-05)

The GTN unit now uses the same shared code as the GNS unit for user
waypoints, the catalog, formatters, frequencies, terrain alerts, map
projections, the PROC airport, EFB routes, airspace messages, the vertical
calculator and the nearest lists. The full record, with what changed for the
GTN and why, is `gns/checks/2026-12-05-shared-navigator-code.md`.

Changes a GTN pilot can see:

- Airspace messages are not given within 30 NM of the airport of a loaded
  approach (taken from the GNS guide; the GTN guide was not checked).
- An airspace message repeats only when the condition is more urgent than
  the most urgent one announced for that airspace.
- The terrain alert inhibit near an airport measures from the present
  position.
