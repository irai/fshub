# Check record: identifier and name entry (2026-11-24)

**Sources.** GNS 400W/500W Trainer (G530SIM.exe, 530W, database 0711),
parked at YSBK, driven by posted mouse messages on the bezel keys and knobs;
the display was captured after every click. Fields tried: the Direct-To
ident and facility name, the FPL and Trip Planning WAYPOINT INFORMATION
pop-ups. 500W Pilot's Guide (190-00357-00 Rev B) section 1 for the general
knob use. No trainer files or binaries were opened. Screenshots stay outside
the repo.

**Evidence.** `go test ./gns/unit` with the new `TestIdentWheel` and
`TestSearchWheel`; existing spelling tests (`spell` helper, facility and
city search) updated to click one character at a time as on the trainer.

## Trainer observations

- **Wheel order.** The small right knob steps A … Z, 0 … 9, blank, A …;
  anticlockwise the same in reverse, so one click back from a blank gives 9.
  Seen at every position of the ident field and in the facility name field.
- **First click on a blank ident**, either direction, enters "YM" with the
  cursor still on the first character, and Spell'N'Find completes it like
  any spelling (the YM VOR, Zhonghe, China). The next click gives "Z"; turning
  back to "Y" later gives the Y VOR (an exact match), not YM. YM is the ICAO
  region of the Sydney area (Melbourne FIR), so the seed is the region of
  the present position, not just a letter. The same in the Direct-To page,
  the FPL pop-up and the Trip Planning pop-up, every time a blank field opens.
- **Blank in the first position** shows as a "+" in the cursor cell; the
  field then matches nothing.
- **Large knob** moves the cursor over all five positions, blank ones
  included, and stops at the fifth. Spelling a character after a blank
  leaves a gap ("Y_9", no match). Turning the gap position back to blank
  gives the completion of the characters before it again.
- **Completion.** Each click replaces the characters after the cursor with
  the completion of the characters up to it ("YW" + O → YWOL with the cursor
  on O); no match leaves the spelled characters only ("YSA", "YGL" exact).
- **Facility name field**: the first click only opens the field (blank cell
  under the cursor); the wheel is the same (A–Z, 0–9, blank; no hyphen or
  other punctuation); the large knob moves over blank positions.
- CLR in the Direct-To ident clears it to blank.

| Behaviour | Source | Test |
|---|---|---|
| Wheel A–Z, 0–9, blank, wraps | trainer | `TestIdentWheel` |
| First click on blank ident enters the ICAO region ("YM"), cursor stays | trainer | `TestIdentWheel`, `TestTrainerObservations` |
| Blank first position drawn "+" | trainer | (drawing, `drawIdent`) |
| Large knob over blanks, stops at the fifth position | trainer | `TestIdentWheel` |
| Gap kept, matches nothing; blank at cursor ends the ident | trainer | `TestIdentWheel` |
| Facility/city: first click opens blank, same wheel, cursor over blanks | trainer | `TestSearchWheel`, `TestAirportSearchByNameAndCity` |
| User waypoint name: same wheel with blank | trainer wheel (name field itself not tried) | — |

## Changes

- `gns/unit/edit.go`: shared wheel (`wheelIndex`, `wheelTurn`) with the
  blank slot; region seed (`seedIdent`: the ICAO region of the nearest
  intersection from `earth_fix.dat`, else the first letter of the nearest
  airport); cursor moves over all five positions; gaps kept.
- `gns/unit/aptproc.go`: facility/city search uses the same wheel (the
  hyphen is gone), opens blank on the first click, cursor over blanks.
- `gns/unit/userwpt.go`: name entry uses the same wheel.

## Differs or not checked

- The region seed needs region codes: OurAirports data alone has none, so
  without `earth_fix.dat` we fall back to the nearest airport's first letter.
- Which "YM" Spell'N'Find picks depends on the database (the trainer has a
  YM VOR in China; the open data may not).
- FPL comment line and user waypoint name wheels were not tried on the
  trainer; the comment keeps " / -".
- Whether the trainer's "+" is a blank or a real character could not be
  told apart: both match nothing.
