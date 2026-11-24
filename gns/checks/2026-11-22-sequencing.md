# Check record — flight plan sequencing in flight vs the trainer (2026-11-22)

**Method.** Trainer (G530SIM.exe, 530W) driven by posted mouse messages, as in
`2026-11-22-trainer-comparison.md`. Flight plan entered with the knobs on the
FPL page; ground speed lever set to 317 kt; trainer autopilot in NAV mode;
Default NAV page recorded at 1 frame per second for 600 s (frames kept outside
the repo). Changes in the alert field, leg line and flight-phase box were
located by frame hashing, then read by eye.

**Route.** YSBK → YSCN (233°M, 16.5 NM) → YWOL (158°M, 31.6 NM): a 75° left
turn at YSCN. Our equivalent is `TestFlightLogYSBK` (`gns/nav`), run with
`GNS_FLIGHTLOG=1` for a per-second log.

## Trainer observations

| Event | Trainer (317 kt) |
|---|---|
| "Left to 158° in 10 sec" first shown | DIS 5.41 NM to YSCN, then counts down 1 s at a time |
| "Left to 158° now" | at ~4.5 NM (between 4.53 and 4.45), shown ~6 s |
| DTK field | switches to 158° at turn start, while YSCN is still the active waypoint |
| Map | dashed magenta arc drawn for the turn |
| Active leg YSBK→YSCN becomes YSCN→YWOL | between t=188 and t=192 s, YSCN ~1.4 NM away and nearly abeam (BRG to YSCN swinging past 279°): the turn bisector |
| Flight phase | TERM throughout (never ENR), although YWOL is 32 NM away just after sequencing |
| "Arriving at waypoint" (last waypoint) | from 0.93 NM (~10 s) until 0.06 NM |
| After passing the last waypoint | FROM flag, DTK kept, no sequencing |
| Map range | auto-changed 15→20→10→5→10 NM during the flight |

Implied turn radius: lead 4.5 NM over a 75° turn → r = 4.5 / tan 37.5° ≈ 5.9 NM.
The pilot guide FAQ (p. 220) states transitions use a "nominal 15° bank angle
(with the ability to increase the bank angle up to 30°)", a 10 s waypoint alert,
a "now" advisory at turn start, and a TO/FROM flip at the turn midpoint. A 15°
bank at 317 kt gives r = 5.5 NM — consistent within ~7%.

### FPL page entry (seen while building the route)

- With the cursor active, it sits on the first empty row after the last waypoint.
- Turning the small knob opens a **WAYPOINT INFORMATION** pop-up (ident,
  facility, city, position, "PRESS ENT TO ACCEPT"); one ENT inserts the waypoint
  and moves the cursor to the next empty row.
- Spell'N'Find completes the ident as soon as it is unique ("YWO" → YWOL), so
  the next knob turn starts from the completed letter.
- With two waypoints the plan starts navigating immediately (leg arrow drawn).
- The header shows "FIRST / LAST"; the third column, labelled ALT, repeated the
  leg distance (meaning unclear).

## Ours before → after

| Event | Ours before | Ours now | Trainer |
|---|---|---|---|
| 10 s alert | 2.12 NM, "in 10s" | 5.02 NM, "in 10 sec" | 5.41 NM, "in 10 sec" |
| Turn start / "now" | none; sequenced at 1.24 NM | 4.14 NM, "Left to 158° now", 6 s | ~4.5 NM, ~6 s |
| DTK at turn start | stayed 232° until sequencing | 158° | 158° |
| Sequencing point | turn start (1.24 NM) | bisector, 1.39 NM | bisector, ~1.4 NM |
| Phase after sequencing | ENR for 18 s | TERM | TERM |

Changes made (`gns/nav/turn.go`):
- Turn radius from a 15° bank (up to 30° when legs are short), replacing the
  standard-rate radius.
- At the turn point DTK shows the next leg, XTK/CDI follow the arc, and a new
  `Solution.SteerMag` gives the arc tangent for autopilots (the demo aircraft uses it).
- Sequencing at the bisector; arc guidance continues until roll-out.
- Alert wording "in N sec" and "now"; "now" shown 6 s.
- TERM within 30 NM of the departure airport on any leg.

`TestFlightLogYSBK` now asserts the trainer numbers (within 10%) and that the
phase stays TERM.

## Still different / open

- **Resolved 2026-11-24** (2026-11-24-turns-and-distances.md): the 150 kt
  run shows "now" leads the 15° arc by 4 s; the arc itself was right.
- **Turn start ~0.35 NM later than the trainer** at 317 kt (4.14 vs ~4.5 NM).
  Either the trainer's effective bank is ~14°, or it adds a few seconds of
  roll-in. A second run at another speed (e.g. 150 kt) would separate the two
  (radius scales with V², a roll-in lead with V).
- Turn arc not drawn on our maps.
- Map auto-range not implemented.
- FPL entry is in-row on ours; the trainer uses a WAYPOINT INFORMATION pop-up and
  puts the cursor on the first empty row.
- "Next DTK" wording for small course changes and the "Steep turn ahead"
  message are not verified.
