# Check record: Engine Menu pages (2026-11-29)

## Sources

- G500/G600 TXi Pilot's Guide, 190-01717-10 Rev. T:
  - 9-38 to 9-40: Engine Temperature Menu, lean assist alerts (degrees
    from peak, ROP/LOP type; entering degrees enables the alert; the
    delta shows black on white for 5 s; Reset Lean asks to confirm);
  - 9-83 to 9-88: fuel computer values and controls, Sync From Gauges,
    Fuel Computer Setup (Full and Tab Capacity, Fuel Computer Sync Pilot
    Control/Disabled, Aircraft Weight Enabled/Disabled), fuel range rings
    (outer yellow ring at the endurance range, inner dashed green ring at
    the reserve), zero fuel weight;
  - 9-100: engine advisories.
- TXi trainer v3.85 (restarted by the user; its two start-up pages were
  acknowledged with Continue), observed on screen:
  - Engine Menu: Fuel Computer, Engine & Flight Hours, Zero Fuel Weight
    (_____ LB), Advisories, Engine Temperature; Back from each page
    returns to it;
  - Fuel Computer: EST Fuel Remaining (0 GAL, cyan) and Calibrate FFLOW
    (grey) keys over a table of framed rows, six shown: Total Fuel
    Quantity, Fuel Used, Range, Endurance (HH+MM), Fuel at DEST,
    Endurance at DEST, then Efficiency, EST Current Weight, EST Weight at
    DEST; Down moves three rows to the end; a Setup key in the Menu key's
    place; the table opens at its top;
  - Fuel Computer Setup: Full Capacity _____, Tab Capacity _____, Fuel
    Computer Sync Pilot Control, a Total Fuel Quantity box (48 GAL,
    Avgas), Aircraft Weight Enabled;
  - EST Fuel Remaining keypad: "Fuel Remaining" over the value in GAL,
    Backspace, Sync From Gauges 48 GAL, digits, Cancel in the Back key's
    place, Setup, Enter at the right of the foot;
  - Engine and Flight Hours: Hobbs, Flight and Tach Hours rows (0.0);
  - Zero Fuel Weight: an "Enter Value" keypad in LB;
  - Advisories: High CHT 390°F, Low Oil TEMP 75°F, High Oil TEMP 200°F,
    Low BAT Voltage 12.0 V, High BAT Voltage 15.0 V, CHT Cooling Rate
    180°F/MIN, EGT DIFF 180°F; each an on/off key (all off) and a value
    key opening an "Enter Value" keypad; three rows, Down moves two;
  - Engine Temperature Menu: Reset Lean, Reset Normalize (asks "Reset
    normalized temperature baseline?" with OK and Cancel), Display Detail
    (a toggle: Show Hottest/Show All), Lean Assist Alerts, Lean Source
    (a list: Primary EGT, EGT - First Peak, EGT - All Peaks), FF Peak
    (on);
  - Lean Assist Alerts: Alert 1 and 2 (grey), Degrees ___°F (the keypad
    shows -1 while unset), Type Rich of Peak (a toggle with Lean of Peak).
  Everything changed was set back: Display Detail Show Hottest, Alert 1
  Rich of Peak; Reset Normalize was cancelled. The trainer was left on
  the MFD Home page.

## Evidence

- `go test ./panels/garmin/gdu1210/`: TestEngineMenuTree drives every
  page by touch (keypads, Setup, scrolls, toggles, Cancel);
  TestFuelComputer checks endurance, range, efficiency, fuel at the
  destination, weight and three seconds of burn; TestEngineAdvisory
  raises, acknowledges and clears High CHT; TestEngineScreens renders the
  pages and checks both fuel range rings draw.
- The PNGs compared side by side with the trainer captures.

| Behaviour | Source | Test |
|---|---|---|
| Engine Menu keys and pages | trainer | TestEngineMenuTree, TestEngineScreens |
| EST Fuel Remaining keypad, Sync From Gauges | trainer, PG 9-84, 9-86 | TestEngineMenuTree |
| Fuel computer values | PG 9-83 | TestFuelComputer |
| Fuel table scrolls three rows; opens at the top | trainer | TestEngineMenuTree |
| Fuel Computer Setup | trainer, PG 9-85 | TestEngineMenuTree |
| Hours | trainer, PG section 9 (EIS fields) | TestFuelComputer |
| Zero fuel weight needs Aircraft Weight | PG 9-88 | TestEngineMenuTree |
| Advisory limits, on/off, scroll two rows | trainer, PG 9-100 | TestEngineMenuTree |
| Advisory key, acknowledged by touching it | PG 9-100 | TestEngineAdvisory |
| Lean alert degrees enable it; Type toggles | trainer, PG 9-40 | TestEngineMenuTree |
| Fuel range rings yellow and dashed green | PG 9-84 | TestEngineScreens |

## Differs or not done yet

- Not built: Calibrate FFLOW's page, the Full and Tab preset keys on the
  fuel keypad, zero fuel weight presets, Reset Normalize, Display Detail,
  Lean Source and FF Peak (one EGT and CHT, no normalized view), the EGT
  DIFF advisory. Those keys are grey.
- The Fuel Computer Sync and Aircraft Weight keys toggle; whether the
  trainer opens a list for them was not observed.
- The advisory list's layout and the Reset Lean question's wording are
  our own; the trainer had no active engine advisory, and Reset Lean was
  not pressed (it would have reset the trainer's lean state).
- The fuel computer, hours and acknowledgements start at zero on each
  start of fshub.
