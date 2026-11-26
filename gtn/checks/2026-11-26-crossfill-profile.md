# Check record: crossfill and radios from the cockpit profile (2026-11-26)

## Sources

- GTN 625/635/650 Pilot's Guide, crossfill section, and GNC 355 Pilot's
  Guide, COM section: **not re-read for this change.** The behaviour below
  is what fshub did before (crossfill always on between Garmin-style
  navigators), now made a setting. Checking each mode against the guide is
  still to do (see the last section).
- Trainer: not run for this change.

## Evidence

- `panels/cockpit`: `TestProfileDefaults`, `TestProfileApply`,
  `TestProfileReplicates` (an edit on one instance reaches the others; a
  restarted instance keeps its saved profile and catches up).
- `panels/all`: `TestProfileCrossfillMode` (GTN#1 and GNS#1 on two hosts:
  independent, then shared again), `TestProfileNavSource` (the coupler
  follows the profile's nav source), `TestProfileCOM2` (a navigator bound to
  COM 2 reads and tunes COM 2), and the existing `TestCrossfillGTNandGNS`.
- `app`: `TestCockpitSetup` (the cockpit page edits the profile).
- Manual: none with a simulator yet.

| Behaviour | Source | Test |
|---|---|---|
| With no profile, all Garmin-style navigators share the active plan, as before | fshub behaviour before this change | `TestCrossfillGTNandGNS` |
| Independent mode: an edit on one navigator does not change the other | profile setting | `TestProfileCrossfillMode` |
| Back to shared: the next edit crossfills again | profile setting | `TestProfileCrossfillMode` |
| The per-unit crossfill off (`PANEL_SETUP`) still works inside a shared group | earlier phase 5 behaviour | `TestCrossfillGTNandGNS` |
| The nav source for HSI 1 is kept in the profile, so a new gateway couples to the same navigator | profile setting | `TestProfileNavSource` |
| A navigator with a COM radio tunes COM 1 unless the profile says COM 2 | profile setting | `TestProfileCOM2` |
| The GNS 530 COM and VLOC knobs tune the profile's COM and NAV radios | profile setting | not tested |

## Differs or not done

- The modes are fshub settings, not a reproduction of each unit's own
  crossfill page. The real GTN has a crossfill on/off setting on its own
  setup pages, and the GNS 530W is not a crossfill unit in the same way.
  Mixed GTN/GNS sharing remains an fshub convenience. Each family's real
  behaviour needs checking against its pilot's guide before the default
  per family changes.
- What crossfill carries beyond the active plan (user waypoints, stored
  plans, settings) is not covered.
- No live run in MSFS.
