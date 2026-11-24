# Check record: turns, distances and an approach (2026-11-24)

**Sources.** GNS 400W/500W Trainer (G530SIM.exe, 530W, database 0711),
driven by posted mouse messages; Default NAV page recorded at one frame a
second, changes found by frame hashing and read by eye. Trainer autopilot in
NAV, no wind, speed lever at 150 kt. 500W Pilot's Guide (190-00357-00 Rev B)
appendix C (turn anticipation FAQ) and section 12 messages. No trainer files
or binaries were opened; screenshots stay outside the repo, and no trainer
procedure data is committed (the tests use made-up geometry and the
fictional KXMP data).

Flights:

1. YSBK → YSCN → YWOL → YGLB at 150 kt: 75° left turn at YSCN, 83° right
   turn at YWOL (the 317 kt run is in 2026-11-22-sequencing.md).
2. Direct YSSY, PROC ILS 34L via the SY transition, activated in flight:
   direct SY (IAF) → D178N (178° radial, 14 DME) → 16 DME arc → D163P →
   SOSIJ → FF34L (FAF) → RW34L (MAP). The trainer's FPL page lists the arc as
   "dme arc  SY  16.0" and D163P as 088° 4.2 NM; the database has no missed
   approach legs for it. YSSY has only ILS and VOR approaches in this
   database, no RNAV ones.
3. AUX Trip Planning point to point YSSY → YPPH, and the positions of YSBK,
   YSCN, YWOL, YGLB read from WAYPOINT INFORMATION windows.

**Evidence.** `go test ./gns/...`: new `TestTurnTiming150`,
`TestBigTurnLead`, geo distance cases; `TestFlightLogYSBK` and `TestDMEArc`
updated.

## Fly-by turns

| Event (150 kt) | YSCN, 75° left | YWOL, 83° right | SY, 158° right |
|---|---|---|---|
| First countdown | "in 10 sec" at 1.52 NM | "in 11 sec" at 1.69 | "in 10 sec" at 3.20 |
| "now" shown | 1.11–1.07 NM → 0.91 (6 s) | 1.24 → 1.03 (6 s) | ~2.79 → 2.54 |
| DTK switches to the next leg | 0.95–0.91 NM | 1.11–1.07 | 2.54–2.49 |
| Arc start, 15° bank (ours) | 0.94 | 1.08 | 6.28 uncapped |
| Sequenced (TO waypoint changes) | 0.33 NM | 0.41 | 2.08 |
| Bisector of our arc | 0.32 | 0.41 | 2.06 with a 2.5 NM lead |

- DTK switches and the waypoint sequences exactly where a 15° bank arc puts
  them. At 317 kt the same holds (2026-11-22 record).
- "now" comes **4 s before** the arc starts at both 150 and 317 kt and lasts
  about 6 s; the countdown counts to "now". Our earlier code showed "now" at
  the arc start, which looked like a 0.35 NM late turn at 317 kt.
- The countdown's first value was 10 or 11 (11 when the time left was 10.6
  or 11.0 s, none at 11.1 s): the window is about 11 s, rounded up.
- The 158° turn started one minute (2.5 NM) out instead of 6.3 NM, and the
  sequencing point (2.08 NM) is the bisector of an arc tangent to both legs
  with that lead. "now" led the DTK switch by about 7 s there, not 4.

## Waypoints flown without anticipation

| Waypoint | Why | Trainer |
|---|---|---|
| D178N (90° left onto the arc) | fix before a DME arc | "Next DTK 088° in 11 sec" at 0.46 NM, counting to the fix; sequenced on passing it |
| D163P (98° left off the arc) | end of the arc | "Next DTK 335° in 10 sec", sequenced on passing |
| SOSIJ (1°), FF34L (1°) | course legs | "Next DTK 334° in 10 sec", "Next DTK 335° in 11 sec" |
| RW34L (MAP) | missed approach point | "Arriving at waypoint" from 0.44 NM (10.6 s) to 0.07 NM; then SUSP, FROM flag, DIS counting up |

After D178N and D163P the aircraft overshot, and the CDI showed the
cross-track as a number with an arrow ("2.0 →") until it was within full
scale (TERM, 1.0 NM: "1.3 →" was still a number, about 1.0 NM showed the
needle at the edge). The number and arrow sit on the side the needle would
be pegged, replacing that side's two dots; the TO/FROM triangle stays in
the centre.

## DME arc and approach mode

- On the arc leg DIS is the distance along the path: 6.16 NM at D178N, which
  is 2 NM in to the arc plus its 4.2 NM; then the arc distance left.
- DTK on the arc is the tangent at the aircraft (088° falling to 085°).
- TERM until SOSIJ; **LNAV** from the moment FF34L (FAF) was the TO waypoint
  and through the MAP, although the approach is an ILS ("GPS guidance is for
  monitoring only").

## Distances

| Pair | Trainer | WGS-84 | Sphere (ours before) |
|---|---|---|---|
| YSSY → YPPH | 1773 NM | 1773.25 | 1769.55 |
| YWOL → YGLB (trainer positions) | 54.6 | 54.62 | 54.52 |
| YSCN → YWOL (trainer positions) | 31.6 | 31.60 | 31.67 |
| YSBK → YSCN (trainer positions) | 16.5 | 16.55 | 16.53 |

The trainer measures on the WGS-84 ellipsoid. The 16.55 case suggests the
display may truncate rather than round, but the positions are only good to
0.01' (±0.005 NM), so this is not settled; ours still rounds.

The leg courses give the trainer's magnetic variation at Sydney as
12.4°–12.6° E (233° for 245.1° true, 158° for 170.8° true, 241° for 253.9°
true). The demo data uses 12.8° E; that is data, not changed.

## Changes

| Behaviour | Source | Test |
|---|---|---|
| "now" leads the arc by 1 s + bank ÷ 5°/s (4 s for a 15° arc, 7.8 s for the 34° arc of the 158° turn), shows at least 6 s; countdown to "now" | trainer (150, 317 kt; 158° turn first "now" between 2.83 and 2.79 NM, gone at the arc start) | `TestTurnTiming150`, `TestFlightLogYSBK`, `TestBigTurnLead` |
| Off-scale cross-track as a number with an arrow on the CDI | trainer | `TestCDIOffScaleNumber` |
| Countdown window 11 s | trainer | `TestTurnTiming150` |
| Turn lead at most 60 s of flight; arc tightened to fit; turns up to 175° | trainer (one 158° turn); guide "Steep turn ahead" for 175° | `TestBigTurnLead` |
| "Next DTK ###° in N sec" for fixes without anticipation (fly-over, arc ends, fix before an arc, course legs) | trainer; guide examples in section 5 | `TestDMEArc` |
| DIS on an arc leg = distance to the arc + arc left | trainer | — (formula in `nav.go`) |
| LNAV (approach CDI scaling) on non-GPS approaches from the FAF leg | trainer | `TestDMEArc` |
| Distances on the WGS-84 ellipsoid (Lambert's formula); along/cross track scaled to match | trainer | `TestDistanceBearing`, `TestCrossAlongTrack` |

## Differs or not checked

- The 60 s lead cap and the bank-based "now" lead fit three turns, only one
  of them with a bank above 15°; a 100–130° turn would test both.
- Our off-scale number uses the normal font; the trainer's is a little
  larger. Numbers of 100 NM or more are not seen on the trainer (ours drops
  the decimal).
- Missed approach on a non-GPS approach: no data in this database; ours
  keeps no MAPR mode for them.
- CDI full-scale values in approach mode can't be read from the trainer
  screen; ours applies the GPS approach scaling.
- Map auto range during the approach ("35nm -A"), and the "Steep turn ahead"
  message, are not built.
