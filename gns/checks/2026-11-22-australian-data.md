# Check record — Australian open data vs the trainer (2026-11-22)

**Data.** OurAirports (downloaded 2026-11-22), X-Plane 12 `earth_fix.dat`
(cycle 2406) from the user's install, 86 SRTM 3" tiles (SE QLD, NSW, ACT, VIC).
Loads 297,379 waypoints in ~0.3 s. The trainer uses its 2007 Jeppesen
database (cycle 0711), so differences in content are expected.

## Nearest airports at YSBK

| Trainer (2007 data) | Ours (OurAirports 2026) |
|---|---|
| YSBK 0.0, twr 123.600, 4642 ft | YSBK 0.3, twr 132.800, 4644 ft |
| YSHW 4.6, mul 126.700, 2200 ft | YXLL 3.3 (helipad), YXAU 4.6 (helipad), YSHW 4.8 ctaf 124.550 |
| YHOX 6.9 | (Hoxton Park closed 2008; in OurAirports as "closed", not loaded) |
| YWST 7.4 (Westmead helipad, GPS approach, 100 ft) | YFHO, YRSH ... (newer helipads) |

Both include heliports: the difference is database age and content, not logic.

## Map clutter — fixed

With real data the Map page at 15 NM was unreadable (hundreds of Sydney
terminal fixes). The trainer's **Map Setup > Waypoint** defaults (read from its
screen) limit each symbol type by map range:

| Active FPL | Large APT | Medium APT | Small APT | INT | NDB | VOR | USER |
|---|---|---|---|---|---|---|---|
| 2000 NM | 150 | 50 | 20 | 10 | 10 | 150 | 150 |

Map group defaults: North up, Auto Zoom Off, Land Data On, Aviation Data On,
Wind Vector On.

Ours now applies the same limits on the Map, Default NAV and Terrain maps
(`mapMaxRangeNM`, test `TestMapWaypointRanges`); heliports and seaplane bases
count as small airports. Map Setup itself (changing the limits) is not yet
implemented.

## Not compared

Terrain colours against the trainer's terrain page (needs a flight near the
Blue Mountains); base map (land data) is not implemented.
