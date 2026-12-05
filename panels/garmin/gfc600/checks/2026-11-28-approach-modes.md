# Check record: GFC 600 approach modes and X-Plane (2026-11-28)

## Sources

- *GFC 600 Pilot's Guide*, 190-01488-00 Rev H (September 2021):
  section 1.4 (the NAV and APR keys), 2.3 (Glidepath mode, Glideslope
  mode) and 2.5 (Approach modes: GPS, VOR, LOC). The guide was read and
  summarised in our own words; no text or figures are copied.
- No trainer: Garmin has no GFC 600 trainer.
- Approach geometry (path angle through the threshold at the threshold
  crossing height) is public approach design, not Garmin data.

## Evidence

- Tests, all without a simulator:
  - `panels/garmin/gfc600`: `TestAPRGlidepath`, `TestAPRLocalizer`, and
    the earlier tests unchanged.
  - `gns/nav`: `TestGlidepath`. The RNAV 36 (LPV) at the fictional KXMP
    gives the height above the 3° path through RW36; the VOR 36 and the
    transition before approach mode give none.
  - `gns/navdb`: `TestParseXPlaneCIFP`, `TestXPlaneCIFPMissing`,
    `TestXPlaneCIFPDirFromInstallList`, with a hand-written X-Plane CIFP
    file for KXMP.
  - `panels/all`: `TestGFC600FliesAnRNAVApproach`. On the demo aircraft,
    over the bus, with a GTN: APR armed GPS and GP in HDG and ALT; GPS
    captured; GP captured from below at 3500 ft, 16 ft under the path;
    then down the glidepath at about 670 fpm, never more than 15 ft off
    it, with the CDI under 0.05 of full scale.
- Read only, from the X-Plane 12 on the development PC
  (`TestLiveXPlaneCIFP`): all 18 YSSY approaches load with every fix found
  (GLS, ILS and RNAV for 07, 16L, 16R, 25, 34L, 34R). The RNAV approaches
  are LNAV/VNAV with a 3° path, the ILS approaches name their localizer
  (IKS for 16R), and the magnetic variation works out at 12.8°.
- Not flown in X-Plane. See below.

## What matches

| Behaviour | Source | Test |
|---|---|---|
| APR on GPS arms GPS and GP; the active modes stay (HDG, ALT) | PG 2.3, 2.5 | `TestAPRGlidepath`, `TestGFC600FliesAnRNAVApproach` |
| APR under half scale captures at once, above it arms | PG 2.5 | `TestAPRLocalizer` (VAPP), `TestAPRGlidepath` |
| GP captures on reaching the path, only with GPS active and no SUSP | PG 2.3 | `TestAPRGlidepath` |
| The selected altitude is not captured on GP or GS | PG 2.3 | `TestGFC600FliesAnRNAVApproach` (selected altitude below the aircraft) |
| NAV cancels GP | PG 1.4 | `TestAPRGlidepath` |
| APR on LOC arms LOC and GS; GS only once LOC is active | PG 2.3, 2.5 | `TestAPRLocalizer` |
| No LOC capture more than 105° off the course | PG 2.5 | `TestAPRLocalizer` |
| VOR approach annunciated VAPP | PG 2.5 | `TestAPRLocalizer` |
| APR again cancels the approach mode | PG 1.4 | `TestAPRLocalizer` |
| Source or frequency change reverts to ROL, wings level | PG 2.5 | `TestNAVArmCaptureRevert` (unchanged) |
| Armed annunciations: ALTS and GS or GP together | PG 1.5 | `TestAPRLocalizer` (`VertArm1` ALTS, `VertArm2` GS) |

## What differs or is not done yet

- **Not flown in X-Plane.** Two problems stopped the live flights:
  - The aircraft the session started with was frozen: X-Plane's
    `override_planepath[0]` was 1 and the sim clock had stopped. A VEHX
    reposition (fshub's instructor) turns that override on. Clearing it
    after the VEHX did not help: on 2026-12-05 the clock stopped again
    with the override off and X-Plane not paused. `SetPosition` now starts
    a new flight in the air through X-Plane's web API instead.
  - A VEHX reposition from the ground leaves the aircraft "on ground" in
    the air (`onground_any` 1 at 5000 ft, no movement) in X-Plane 12, even
    with the parking brake released and the velocities written. The live
    test needs the aircraft already flying.
- X-Plane's control and attitude signs (`xplane/controls.go`, "check
  live") are still unchecked, except the ball. `TestLiveControlsPulse` is
  written for it. On 2026-12-05 the AP lost the heading in X-Plane: the
  yaw damper held full right rudder in a 50° right bank, the ailerons full
  left, and the pitch trim ran to full nose up (ELE TRM UP). X-Plane's
  `slip_deg` is ball left positive (+4.4 in that skid); fshub read it as
  ball right, so the yaw damper stepped on the wrong side of the ball. It
  is negated now (`xpBallSign`), for the servos and the displays' slip
  indicator. Flown later that day (Baron 58, about 5000 ft, 130 kt): with
  the ball 4 left the YD put in left rudder and centred it, the rudder
  never ran to its stop, and in HDG and ALT the AP held the bug within
  0.3° and the altitude within 15 ft. The roll channel overshot a 17°
  heading change by about 8° before settling (not tuned).
- A move by the instructor station kept ALT's old altitude, and the AP
  dived toward it. The modes now take their references again when the
  altitude jumps more than an aircraft can climb or descend
  (`movedTo`, `TestMoveTakesReferencesAgain`). Not in the guide: a real
  aircraft never jumps.
- After a move the GFC also sets the bug to the new heading and engages AP
  in HDG and ALT there (`afterMove`, `TestMoveEngagesHDGAndALT`,
  `TestGFC600EngagesAfterAMove` on the demo aircraft): with the AP off,
  the Baron moved in X-Plane spiralled into the ground within a minute
  (2026-12-05). A move at the same altitude is seen by the position jump.
  Not yet flown in X-Plane.
- GS has been tested with made-up inputs only. The glideslope's sign and
  full scale from `NAV_RECEIVER` (±119, positive below the path, as the
  GDU 1210 reads it) are not checked against a simulator.
- The guide gives no capture point, path law or glidepath full scale.
  fshub captures within a quarter of full scale and flies the path's
  descent rate plus 3 fpm per foot off it (±600 fpm at most). The
  navigator's glidepath full scale is ±0.7°, between 40 and 150 ft.
- GA, the missed approach climb and the MDA level-off warning for LNAV+V
  (PG 2.3) are not built. GP stays coupled below the MDA, as the guide
  warns the real one does.
- GP is offered for LNAV+V, as the guide lists it; the navigators also
  give it for L/VNAV and LPV. LP+V is not a mode the navigators show.
- Back course (BC) and VNV are not built.
