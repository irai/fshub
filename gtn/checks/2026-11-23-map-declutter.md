# Check record: map declutter (2026-11-23)

**Problem:** with the full OurAirports data, the Map around Sydney was
crowded with dozens of small airports and heliports and overlapping
labels (seen at 15 NM).

**Sources:** GTN 625/635/650 Pilot's Guide, 8.1.2.2 (Map Setup, Aviation:
the range choices per feature, and heliports optional) and 8.1.4 (Map
Detail, table 8-18).

**Evidence:**

- `go test ./gtn/...`, including `mapsetup_test.go`.
- A run with the OurAirports data, terrain and the sample airspace, same
  position and range as before. At 15 NM the map now shows YSSY, YSBK,
  YWBN, YSCN, YSWS and YWIO, the airspace and the route. At 7.5 NM it adds
  the nearby navaids.

## What changed

| Behaviour | Source | Test |
|---|---|---|
| Map Setup (Map Menu > Map Setup): Airport, Intersection, NDB, VOR and User Wpt ranges from the guide's choices, and Heliports On/Off (off by default) | PG 8.1.2.2 | `TestMapSetupPage` |
| Map Detail 0–3 (Map Menu): 1 drops small airports and heliports, 2 drops navaids, intersections, user waypoints and Class B/C/D airspace, 3 leaves only the flight plan | PG table 8-18 | `TestMapShownRules` |
| Closed airports are never drawn | ours | `TestMapShownRules` |
| Small airports are shown only within a third of the airport range (16.7 NM at the default 50 NM) | ours (heuristic) | `TestMapShownRules` |
| Symbols and labels are placed most important first: flight plan waypoints, then large airports, VORs, medium, small, NDBs, intersections, user waypoints. A symbol on top of another, or a label overlapping another, is left out | ours | `TestMapDeclutterLabels` |
| Flight plan and direct-to waypoints always show, even with their kind off | ours | `TestMapDeclutterLabels` |

## Not matched to the trainer

The guide's text loses its bold defaults, so the default ranges (airports
50, VOR 50, NDB 7.5, intersections 4, user waypoints 25 NM) are ours. The
Map Detail control is a key that steps through 0–3; the unit has a slider.
The small-airport range and the label placement rules are our own, not
observed on the trainer.
