# Check record — first slice (2026-11-22)

Build compared against: Garmin 500W pilot guide (190-00357-00 Rev B) and
500W quick reference (190-00357-01 Rev B). **Not yet compared side by side
with the running Windows trainer** — see "Not checked" below.

Evidence: `go test ./gns/...` (all passing), screenshots from
`GNS_SCREENSHOTS=<dir> go test -run TestRenderAllPages ./gns/unit`, and a manual
run of `go run ./cmd/gns` in a browser (Direct-To via NRST field, ENT/ENT,
demo aircraft couples and CDI senses correctly).

## Matches the guide (verified by tests)

| Behaviour | Source | Test |
|---|---|---|
| Large right knob selects NAV/WPT/AUX/NRST, small knob selects page | QRH p.7 | `TestPageNavigation` |
| CLR held returns to Default NAV page from anywhere | QRH p.3 | `TestPageNavigation` |
| Direct-To: enter ident with knobs, ENT, ENT activates | QRH p.12 | `TestDirectToBySpelling` |
| Spell'N'Find completes the ident as it is spelled | QRH p.11 | `TestDirectToBySpelling` |
| Direct-To preselects the waypoint under the cursor (NRST list) | QRH p.12 | `TestDirectToFromNearest` |
| Flight plan: add waypoints with knobs+ENT, inserted before the highlighted row | QRH p.14 | `TestBuildFlightPlan` |
| Remove waypoint: CLR, "Yes?", ENT | QRH p.14 | `TestBuildFlightPlan` |
| Delete flight plan via MENU, confirm | QRH p.14 | `TestBuildFlightPlan` |
| Left knobs tune standby MHz/kHz; push toggles COM/VLOC; flip-flop swaps | QRH p.6 | `TestRadios` |
| COM flip-flop held selects 121.500 | QRH p.6 | `TestRadios` |
| ENT on an airport frequency loads the standby field (auto-tune) | QRH p.11 | `TestRadios` |
| OBS key sets OBS mode, annunciated above the key; no sequencing | QRH p.4 | `TestOBSAndSuspend`, `TestOBSKeyAnnunciation` |
| CDI full scale 2.0 NM ENR, 1.0 NM TERM (30 NM from departure / 31 NM to destination), manual scale if smaller | QRH p.17, PG p.30 | `TestCDIDeflection`, `TestDestDistanceAndTERM` |
| Automatic leg sequencing; continues the plan after Direct-To a plan waypoint | PG p.31 | `TestPlanSequencing`, `TestDirectToPlanWaypointContinuesPlan` |
| Waypoint alerts / turn advisories in the lower-right field | QRH p.16 | `TestPlanSequencing` (alert count) |
| Default NAV fields: 13 selectable items; Restore Defaults (factory set superseded by the trainer: DIS/BRG/DTK/GS/TRK — see 2026-11-22-trainer-comparison.md) | PG p.31–32 | rendered; no dedicated test yet |
| Destination data blank until a destination is selected | PG p.32 | `itemValue` |
| Default NAV look-ahead 5–200 NM in nine steps; Map 23 ranges | PG p.31, p.34 | ranges tables |
| Screen 320 x 234 | QRH p.1 | `TestRenderAllPages` |

## Not checked yet (needs the running trainer)

- Exact page layouts, fonts, colours, symbols: current screens are legible
  approximations, not matched to the trainer.
- Power-up sequence (database pages, self-test page) — skipped; unit starts on Default NAV.
- Ident entry details: blank/underscore handling, what happens on ENT with no match
  (we keep the old value / post "Waypoint not found").
- Turn-anticipation distance and alert timing (we use standard-rate radius and 10 s).
- Map page orientation default (we use North Up) and declutter levels.
- MSG behaviour beyond a simple list.

## Not implemented

PROC (approaches/departures/arrivals), VNAV, Terrain, airspace, base map,
flight plan catalog, AUX utilities beyond CDI scale, 430W layout,
ESA/MSA/FLOW/VSR data items, OBS course from external HSI.

## Known limits

- MSFS does not report magnetic variation through fshub; the runner takes it
  from the nearest navaid in the database (0 with no data nearby).
- Radio sync with the simulator is by increment/swap events; frequencies
  shown are read back from the simulator every 200 ms.
