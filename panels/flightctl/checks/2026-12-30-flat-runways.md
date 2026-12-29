# Check record: flat runways and their signs (2026-12-30)

The Demo Aircraft window (`panels/flightctl`). No avionics behaviour changed.

## Sources

- The user's report, with a picture of Sydney (YSSY): the runways' length and
  placement look wrong, they go up and down over the terrain, and the signs
  are on the wrong side of the runway.
- The gateway's cache of the MSFS 2024 database and the terrain tiles on the
  development machine, read on 2026-12-30.

## What was wrong

- The runway data was right: 16R/34L is 13,001 ft long, 07/25 8,301 ft and
  16L/34R 7,999 ft, and the ends were where the data puts them.
- The terrain data is a radar survey with buildings and noise in it. Along
  07/25 it goes from -6 to 240 ft, at an airport 21 ft above the sea. The
  runway was drawn on that.
- The picture had the same number of pixels for each degree, as a flight
  display has. That bends straight lines, so a long runway was curved.
- The sign stood over the far end of the runway: "07" was at the end where
  25 is painted.

## What changed

- The ground under an airport's runways is one plane, fitted to most of the
  terrain along them, so that a building or a hole hardly moves it. It goes
  300 ft past the runways and meets the terrain in another 1200 ft
  (`panels/garmin/efis/level.go`).
- The view is a camera's (`relief.View.Focal`): a straight line on the ground
  is straight. The flight displays keep theirs.
- The sign is at the end the aircraft would land on. It stands on a post over
  a runway that runs across the picture, and beside one that runs up it.

| Behaviour | Source | Test |
|---|---|---|
| A runway is straight from end to end and level across, at the height of most of the ground | request | `TestRunwaysAreFlat` |
| The ground meets it with no step; away from the runways it is unchanged, and the sea stays the sea | design | `TestRunwaysAreFlat` |
| A straight line on the ground is straight, and the terrain and the points drawn on it agree | request | `TestTerrainAndPointsAgree` (`efis`) |
| The sign is at the landing end and off the runway | request | `TestSignBox` |

## Evidence

- The tests above, and pictures of Sydney from the user's position, on final
  for 34L at 3.2 and 0.45 NM, and for 07 at 1.6 NM.
- 8.2 ms a frame over real terrain heights, near airports or away from them:
  the level ground adds nothing to be measured.
- Not tried on a Raspberry Pi.

## Differs or not done

- All the runways of an airport share one plane, with a slope of 2 % at most.
  A runway with a hump or a dip is drawn without it.
- The height comes from the terrain, not from surveyed thresholds, so it can
  be some feet off.
- The bumps of the terrain data further from the runways are still there.
- The synthetic vision of the flight displays drew its runways through the
  airport's reference point. It now shares this code
  ([record](../../garmin/g1000/checks/2026-12-30-svt-runways.md)).
