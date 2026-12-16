# Check record: Pilot's Guide Rev. M and installation settings (2026-12-15)

## Sources

- G5 Electronic Flight Instrument Pilot's Guide for Certified Aircraft,
  190-01112-12 Rev. M (October 2026, software 8.70), read as text from
  garmin.com. Its record of revisions lists audio alert additions (GFC 500
  only), Heading Bug Auto Sync Mode and ESP updates since Rev. L.
- G5 Electronic Flight Instrument Part 23 AML STC Installation Manual,
  190-01112-10 Rev. 32 (June 2026), read as text: the configuration pages
  (section 6.3) and the settings for an attitude indicator (5.3.1) and a
  DG/HSI (5.9.2).
- No trainer: Garmin has none for the G5. The figures could not be viewed.

## Evidence

- `go test ./panels/garmin/g5/`: TestMenu, TestInstallOptions, TestCDI,
  TestTone, TestAutoSync, TestSaved, TestPower, TestAutoOff, TestScreens.
- The PNGs those tests save (`G5_SCREENSHOTS`) were looked at: HDG SYNC,
  the standard rate marks, hPa units and the hidden ground speed.
- A live run on an isolated instance with the demo aircraft (below).

## What matches

| Behaviour | Source | Test |
|---|---|---|
| The ADI's HSI page is disabled by default; the HSI starts on it | IM 5.3.1, 5.9.2 | TestMenu |
| Setup holds Bearing Pointer 1 and 2, from the HSI page's menu | PG 2.2.1.1 | TestMenu |
| Pressure units are an installer setting | IM 6.3.6 Units | TestInstallOptions |
| Standard Turn Roll Reference marks at standard rate bank | IM 5.3.1 Attitude | TestInstallOptions (PNG) |
| GPS Data Field hidden removes the ground speed | IM 5.3.1 GPS | TestInstallOptions |
| The PFD CDI is above the slip/skid ball, hidden when deviation is invalid | PG 2.3.1 | TestCDI |
| Rate of turn triangles at standard rate | PG 2.1 item list | TestScreens (PNG) |
| Altitude alert tone, installation dependent | PG 2.1.3.2 | TestTone |
| Heading Bug Auto Sync: hold on Heading with the AP in GPS/VOR/LOC/BC; SYNC and HDG SYNC; ends on a turn, AP off or a non-nav mode | PG 3.3.5.2.1 | TestAutoSync |
| Automatic Power Off On Ground Only | IM 5.3.1 Battery | TestAutoOff |
| The unit turns on when power is applied | PG 1.3 | TestPower |
| Face 3.42 x 3.60 in | IM 1.7.1 | panels/face tests |

## What differs or is not done

- "On the ground" for Automatic Power Off is fshub's: airspeed under 30 kt.
- The configuration mode (knob held at power on) is not built; options
  stand for it.
- ESP's pitch engagement limits and chevrons are not drawn: fshub's
  autopilots have no ESP, and the menu item only shows the roll limits.
- The GFC 500 aural notes of Rev. M are not built.
- Auto Sync sends the bug through the AP 1 controls when it is a degree or
  more off the heading, checked four times a second; the guide does not say
  how often the real unit updates it.
