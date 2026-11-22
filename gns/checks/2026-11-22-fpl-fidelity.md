# Check record — flight plan editing, Direct-To and procedures vs the trainer (2026-11-22)

**Method.** Trainer (G530SIM.exe, 530W, database 0711) driven by posted mouse
messages and screen grabs, as in `2026-11-22-trainer-comparison.md`. Aircraft
parked at YSBK, ground speed 0. Only the running program's behaviour and
screen were observed; screenshots stay outside the repo. Our side is
`TestFPLTrainerFlows`, `TestBuildFlightPlan` and `TestProcPage` (`gns/unit`).

Route: YSBK → YSCN (233°, 16.5 NM) → YWOL (158°, 31.6 NM); YSHW inserted later.

## Trainer behaviour and what changed here

| Flow | Trainer | Ours before | Now |
|---|---|---|---|
| Menu title | "PAGE MENU" on every page | page-specific titles | "PAGE MENU" |
| FPL menu | 15 options in a fixed order; ones that do not apply are **greyed and skipped**, not hidden; 11 visible with a scroll bar | 4–9 options, hidden when unavailable, "Store Flight Plan?" | same list and order, greyed items, scrolling; "Copy Flight Plan?" |
| Delete Flight Plan | "DELETE FLIGHT PLAN" window, "Delete all waypoints in flight plan.", Yes? or No? (Yes first); cursor off afterwards | "Delete flight plan?" list | trainer window, cursor off |
| CLR on a waypoint | "REMOVE WAYPOINT" window with the ident, Yes? or No?; cursor stays on that row | "Remove X?" list | trainer window |
| Activate Leg (FPL MENU) | "ACTIVATE LEG" window: "Fly Leg", FROM → TO (magenta arrow), Activate?; then back to the NAV page | activated at once, FPL page stayed | confirmation, back to the page under FPL |
| Cursor on (FPL) | plan with ≥ 2 waypoints: first waypoint; 1 waypoint: first empty row; empty plan: the comment field | always first empty row | ≥ 2 → first waypoint, else empty row (comment field: see open items) |
| FPL comment line | "FIRST / LAST"; one waypoint "_____ / YSBK"; approach loaded → last is the approach airport ("YSBK / YSBK") | first/last of all waypoints | trainer rules |
| FPL rows | legs already flown blank (`___`); active row: course being flown and distance **from the aircraft** (YWOL 158°, 39.4 NM after Activate Leg at YSBK); later rows leg course/length | every row from plan geometry | trainer rules |
| Direct-To a plan waypoint | comment line unchanged; earlier rows blank; target row shows the direct course and distance (182°, 39.4) with a magenta marker | header "D> YWOL", plan geometry | trainer rules |
| Direct-To off the plan | header "D→ YHOX" (magenta); every row blank, no leg bracket | header D> for any direct-to | only off-plan |
| D→ from FPL with the cursor on a waypoint | Direct-To window with that waypoint, FPL field = it, cursor already on **Activate?** (D→ ENT) | cursor on ident | cursor on Activate? |
| D→ from the NAV page | active waypoint, cursor on the ident (D→ ENT ENT flies direct from present position) | same | same |
| D→ pressed again on the Direct-To page ("direct-direct-activate") | waypoint in the active plan: "ACTIVATE LEG" Fly Leg PREV → WPT, ENT flies the plan leg; waypoint not in the plan: cursor back to the ident | reopened the Direct-To page | trainer behaviour |
| Procedure Load? | FPL page shown, procedure under a cyan title row ("Approach RNAV 11C", "Enroute" above the en-route part); IAF/FAF/MAP tagged IA/FA/MA in small magenta | closed back to the previous page; no titles or tags | FPL page, title rows, tags |
| Insert before a waypoint | new waypoint goes in front of the highlighted one; cursor stays on that one | same | same |

## Seen, not changed (open)

- **Leg re-selection after an edit on the ground.** With leg YSCN→YWOL active
  (aircraft parked at YSBK), inserting YSHW before YWOL made YSBK→YSCN active
  again; cancelling a direct-to also resumed at the first leg. The pilot
  guide says Activate Leg picks a leg "even if it isn't the closest", i.e. the
  unit normally picks the closest leg. Ours keeps the active leg index. Needs
  an in-flight edit to tell "closest leg" from "first leg on the ground".
- **In flight (second session, 231 kt, autopilot NAV):** after Activate Leg
  YSCN→YSHW while still on the first leg the trainer showed **SUSP**; removing
  YSCN (the FROM waypoint) then made YSHW→SBKWB active and SUSP cleared.
  The aircraft kept moving during the edits, so this does not separate a
  "closest leg" rule from ordinary sequencing. Still open; ours keeps the
  active leg index.
- **Closest Point of FPL?** (enabled on the trainer once airborne / with an
  approach loaded) and **Parallel Track?**: now built from the guide, see
  2026-11-23-guide-features.md (when the trainer enables them is still to
  compare). Cancel Direct-To now resumes on the closest leg (guide).
- **Third FPL column**: the trainer labels it "ALT" and repeats the leg
  distance; its SELECT FIELD TYPE list for that column offers CUM, DIS, DTK,
  ESA, ETA, ETE (the first two columns: no ESA). Ours defaults to CUM (pilot
  guide) and offers the same lists.

## Fixed in the second round

| Item | Trainer | Now |
|---|---|---|
| Empty plan | cursor on the comment line; the first small-knob click clears it and spells it | same; comment kept with the plan and in the catalog file |
| Change Fields? | cursor on the column titles; small knob opens SELECT FIELD TYPE (CUM, DIS, DTK, [ESA], ETA, ETE) | same; Restore Defaults? resets DTK/DIS/CUM |
| Menu memory | a PAGE MENU reopens on the item last highlighted while the page stays up; reopening FPL starts afresh | same |
| Direct-To fields | ident → facility → city → FPL → NRST → CRS → Activate?; FPL/NRST open list pop-ups; facility/city spell by name; CRS editable | same (CRS: small knob 1°, large 10°; flies the course line into the waypoint) |
| Activate Approach? / Vectors-To-Final? | greyed while parked, selectable in flight | greyed below 30 kt ground speed; the cursor skips them |
| Approach transitions | IAF transitions tagged "IA" | same |

`TestFPLCommentLine`, `TestFPLChangeFields`, `TestDirectToFieldsAndCourse`,
`TestProcActivateNeedsFlight` cover these.