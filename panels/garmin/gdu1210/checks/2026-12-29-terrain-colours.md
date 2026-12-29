# Check record: terrain colours and the 3D view (2026-12-29)

The user found the trainer's terrain much better to look at. This changes
the colours of the topographic maps and how synthetic vision (SVT) and the
Demo Aircraft window draw the ground (`gns/terrain/relief`, `efis`). The
earlier record is `2026-12-15-terrain-rendering.md`.

## Sources

- TXi trainer, on the ground, PFD with a 200 NM HSI map, looked at and its
  colours measured on the screen. Only the left third of its screen could be
  seen. Land is tan to brown with strong hill shading, green only in a
  narrow band at the coast, and the sea is one flat navy blue (0, 0, 131).
  Its SVT ground, flat and low, is a muted green (61, 115, 91).
- TXi Pilot's Guide, 190-01717-10 Rev. T: 4-13 (SVT), section 5 (map
  topographic shading).

## Evidence

- `go build ./...`, `go vet ./...`, `go test ./...`.
- Screens drawn before and after over real terrain tiles, round Innsbruck
  and Sydney: SVT level, banked, high and at the coast, the map at 20 and
  80 NM, the HSI map, and the Demo Aircraft window.

| Behaviour | Source | Test |
|---|---|---|
| Maps: green coast, tan hills, brown mountains, navy sea | trainer | looked at |
| The sea is flat, without the sea bed's relief | trainer | `TestHillShade` |
| SVT: low ground muted green, higher ground in the maps' colours | trainer (low ground); ours (the rest) | looked at |

These are our own, to make the ground easier to read:

- Steep slopes keep their detail instead of going all black or all light;
  hollows are darker and crests lighter; shade is a little blue
  (`TestLight`).
- Ground that comes out from behind a hill has its own colour at once. It
  was mixed with the hill's, which showed as blocks along the ridges
  (`TestGroundBehindAHill`). The view also takes 180 steps in place of 110.
- Terrain fades into the haze, wholly at 25 NM, so it has no edge there.
- Map idents, legs and range rings have a thin dark edge, to stay clear on
  the brighter ground.

## Frame time

`BenchmarkTerrain`, home page with SVT, GDU 1210 at 1x, i7-13700K: 6.3 ms a
frame before and 8.5 ms after in cruise, 10.3 ms and 13.7 ms with nothing
kept. The Demo Aircraft scene over flat ground is unchanged (3.4 ms).

## What differs or is not done

- The trainer's SVT was not seen over hills, so its colours on high ground
  are not compared.
- Land below sea level is drawn as sea, on the maps now as in SVT before.
- The hill shapes are as fine as the data (about 90 m), so ground close to
  the aircraft looks smooth.
- Not timed on a Raspberry Pi.
- The GNS and GTN terrain pages keep their red and yellow.
