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
- **Empty plan cursor on the comment line**, and comment editing.
- **Direct-To window fields.** Trainer cursor order: ident → facility name →
  city → FPL → NRST → **CRS** (editable course to the waypoint) → Activate?.
  Facility/city spelling and the CRS field are not modelled; FPL and NRST
  open list pop-ups on the trainer (ours step through in place).
- **Menu cursor memory**: the trainer reopens a menu on the item last executed
  on that page; ours starts on the first available item.
- **Activate Approach?** stayed greyed on the trainer with RNAV 11C loaded at
  YSBK while parked there (ours allows it). Cause not established.
- **Not modelled options** (greyed here, live on the trainer): Change Fields?,
  Restore Defaults?. Crossfill?, Closest Point of FPL? and Parallel Track?
  were greyed on the trainer too in this state.
- **Third FPL column** (labelled ALT) repeated the DIS value; not drawn.
- Approach transitions list marks IAFs ("CN IA", "SBKWB IA"); ours lists names only.
