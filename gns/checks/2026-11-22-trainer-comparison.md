# Check record — side by side with the Windows trainer (2026-11-22)

**Method.** The GNS 400W/500W Trainer (G530SIM.exe, 530W unit, database
cycle 0711) was run on the same machine and driven by posting mouse messages
to its window (bezel keys and knob arrows); the 320 x 234 display child
window was captured from screen pixels. Only the running program's
behaviour and screen were observed. No trainer code or data files were read.
Trainer screenshots are kept out of the repo (they show Garmin/Jeppesen
content); this record describes them in words.

**Scenario.** Aircraft parked at YSBK (the trainer's start position), ground
speed 0, track 347°M; Direct-To YSCN spelled with the knobs; then WPT, NRST,
AUX, FPL pages. The same scenario in our build is `TestTrainerScenarioYSBK`
(`GNS_SCREENSHOTS=<dir> go test -run TestTrainerScenarioYSBK ./gns/unit`).

## Matches

| Behaviour | Trainer | Ours |
|---|---|---|
| Display size | 320 x 234 child window | 320 x 234 |
| Power-up | database page (ENT) → instrument panel self-test (ENT) → **Map page** | starts on Map page (startup pages not modelled) |
| Direct-To flow | ident blank, spell with knobs, ENT highlights "Activate?", ENT activates | same |
| Spell'N'Find | exact short idents win ("YS" → YS NDB, "YSC" → YSC VOR); no match → details blank | same |
| Blank character, first click | "A" | "A" |
| YSCN position / elevation | S 34°02.42' E150°41.23', 230 ft | same (demo data) |
| Flight phase after Direct-To YSCN (16.5 NM) | TERM | TERM |
| Distance YSBK→YSCN | 16.5 NM | 16.5 NM |
| NRST APT ordering / distances | YSBK 0.0, YSHW 4.6, YHOX 6.9, YWST 7.4 | YSBK 0.0, YSHW 4.6 (YHOX, YWST not in demo data) |
| Bearing to own airport | 000° | 000° (fixed this round) |
| WPT APT page default | active waypoint (YSCN) | active waypoint |
| Direct-To returns to | Default NAV (the page it was pressed on) | page it was pressed on |

## Fixed this round

- **Default NAV fields**: trainer factory set is DIS, BRG, DTK across the top
  and GS, TRK either side of the CDI (label above value). The pilot guide's
  DTK/DIS/GS/ETE text does not match this software; the trainer wins.
- **CDI**: cyan box, two dots each side, green TO/FROM triangle as the needle.
- **Distance format**: one decimal below 100 NM ("16.5nm", "0.0nm").
- **Ground speed**: one decimal below 100 kt ("0.0kt").
- **Lat/lon format**: `S 34°02.42'` / `E150°41.23'` (2-decimal minutes).
- **Start page**: Map page after power-up.
- **Blank ident first click**: trainer jumps to "Y" (parked at YSBK), not "A".
  We seed with the first letter of the nearest airport. *Hypothesis* — the
  real rule may be the last-used ident or the region; re-test at a non-Y airport.
- **Colours**: labels cyan, values green, cursor green fill, titles white,
  active frequency white / standby cyan, MSG black on yellow.

## Still different (recorded, not yet changed)

- **Magnetic variation**: our demo uses 12.8°E everywhere; the trainer's
  bearings are ~1° higher at Sydney (233° vs our 232°). Real data (OurAirports
  navaid variation) or a magnetic model would close this.
- **Panel style**: trainer pages sit on a blue background with cyan-outlined
  boxes (Direct-To and WPT pages are boxed sections: "IDENT, FACILITY & CITY",
  "POSITION", "CRS"/"ELEV"/"FUEL"); the left COM/VLOC/ident windows are blue
  boxes. Ours is black with lines.
- **Fonts**: trainer uses a bold proportional font with large frequency digits
  and small stacked unit suffixes (ⁿₘ, °ₘ, ᶠₜ). Ours is a 7x13 bitmap font.
- **Left column**: about 64 px wide (ours 80); the third window shows the tuned
  localizer ("Loc IKS / YSSY / ILS 16R").
- **Default NAV map**: has a cyan compass arc with heading labels; the range
  stepped from 15 to 20 NM on its own after Direct-To (auto-zoom behaviour to
  investigate). Declutter level shown next to range ("15nm -2").
- **Active-leg line**: "D→" symbol in magenta, ident in large green.
- **Region field**: trainer shows the country ("AUSTRALIA"); we show ISO region ("AU-NSW").
- **NRST APT rows**: two lines per airport — ident, symbol, BRG, DIS, approach
  type (RNA/VFR/GPS); then best comm frequency (twr/mul) and runway length.
  Ours is one line without approach type or frequency.
- **FPL page**: plan number box ("00"), header shows the active leg
  ("D→ YSCN"), and an ALT column. Ours has no number box or ALT column.
- **Page counts**: NAV 5, WPT 11, AUX 4 (AUX 1 is "Flight Planning" with Fuel,
  Trip, Density Alt/TAS/Winds, Scheduler, Crossfill), NRST 9. Ours: 3, 6, 1, 4.
- **Direct-To page**: FPL and NRST shown as boxed fields; region/country at
  top right; facility name and city both shown.

## Not compared yet

Flight-plan entry and sequencing in flight, OBS/SUSP, CDI scaling changes in
flight, turn advisories, MENU contents, COM/VLOC tuning, message list. These
need the trainer's speed lever set (ground speed control) and a flight plan.
