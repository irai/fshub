# Check record: GPS integrity monitoring and approach downgrade (2026-11-29)

Applies to the GNS and the GTN family (shared `gns/nav` engine).

## Sources

- 500W pilot's guide 190-00357-00 Rev H, section 5 (the LPV approach
  walk-through, step 5):
  - "Sixty seconds prior to reaching the FAF ... the unit will check the
    required Horizontal Alarm Limit (HAL) and Vertical Alarm Limit (VAL)";
  - if exceeded, "the approach will be downgraded to a non-precision
    approach indicated by 'LNAV' on the moving map, a message that the
    approach is downgraded ('Approach downgraded - Use LNAV minima'), and
    the glideslope indicator will be flagged";
  - if even the non-precision limit is not met, "Abort Approach - Loss of
    Navigation", and the unit "will revert to terminal limits".
- Garmin pilot's guide 190-03123-21 Rev B, "Loss of SBAS", table
  "Approach Degradation Behavior": LNAV needs no SBAS; LNAV+V, LNAV/VNAV,
  LP and LPV downgrade when SBAS is lost; a downgraded level of service is
  shown in amber.
- Alarm limits: the public SBAS figures. 40 m horizontal and 50 m
  vertical for LPV, 40 m for LP, 0.3 NM for LNAV, 1 NM terminal, 2 NM en
  route. Not read from RTCA DO-229 itself.
- Trainer: not run. It has no way to fail SBAS that I know of.

## What was missing

The level of service came from the approach's data alone. An LPV was
always an LPV, with its glidepath, whatever the receiver could assure.

## What changed

- **The receiver reports its integrity.** The gateway's GPS sensor panel
  sends, in `GPS_POSITION`, whether SBAS is in use and its horizontal and
  vertical protection levels (protocol minor 1.6). Healthy: SBAS, 8 m and
  12 m. fshub has no real receiver, so these are fixed values.
- **The instructor can fail it.** Two failures on the instructor station
  (`SIM_FAILURE`, on every simulator): "GPS: SBAS lost" leaves a 250 m
  horizontal bound and no vertical one; "GPS: integrity lost" leaves no
  bound.
- **The navigator checks from sixty seconds before the FAF**, and all the
  way down from it:
  - LPV needs SBAS, 40 m and 50 m; LP needs SBAS and 40 m; L/VNAV and
    LNAV+V need SBAS and 50 m. Without them the approach becomes LNAV:
    the annunciation, the LNAV shape of the CDI scale, no glidepath, and
    the message "Approach downgraded - Use LNAV minima".
  - Without the 0.3 NM an LNAV needs: "Abort Approach - Loss of
    Navigation", and terminal limits.
  - A downgrade stays for the rest of that approach. Activating the
    approach again checks again.
- **Outside an approach** the horizontal bound is compared with 2 NM en
  route and 1 NM in the terminal area. Past it the unit annunciates INTEG
  (GNS) or LOI in yellow (GTN, GNC) and posts one message.
- A downgraded approach shows its level in yellow on the GTN and GNC.

## Evidence

- `go test ./gns/nav -run "Approach|Integrity"`.
- `go test ./panels/all -run GPSIntegrity`: the failure set on the
  instructor's command reaches a navigator on another instance.
- All packages pass.
- Not looked at on the units' screens, and not flown in a simulator.

| Behaviour | Source | Test |
|---|---|---|
| No check more than 60 s before the FAF | 500W PG | `TestApproachDowngrade` |
| Within 60 s, LPV without its limits becomes LNAV, with the message once | 500W PG | `TestApproachDowngrade`, `TestApproachIntegrityCases` |
| The glidepath goes with the downgrade | 500W PG (glideslope flagged) | `TestApproachDowngrade` |
| The downgrade stays when integrity returns; a new activation is checked again | fshub's reading of the PG | `TestApproachDowngrade` |
| A 60 m vertical or 45 m horizontal bound downgrades an LPV | SBAS alarm limits | `TestApproachIntegrityCases` |
| No integrity report: nothing changes | compatibility | `TestApproachIntegrityCases` |
| Without 0.3 NM: abort message, terminal limits | 500W PG | `TestAbortApproach` |
| En route: no loss with SBAS gone; loss past 2 NM, one message, cleared when it returns | SBAS alarm limits | `TestLossOfIntegrityEnroute` |
| The instructor's GPS failures reach the navigator's state | fshub | `TestGPSIntegrityOnTheBus` |

## Differs or not done

- The protection levels are fixed numbers per state, not computed from
  satellites. There is no satellite geometry, no outage that comes and
  goes. Since 2026-11-30 RAIM Prediction gives the receiver's state when
  it is computed (`2026-11-30-satellite-status.md`); it is not a
  prediction for a place and time.
- The wording of the loss of integrity message is from memory of the GTN
  guide and has not been checked. "Approach downgraded - Use LNAV minima"
  and "Abort Approach - Loss of Navigation" are as the 500W guide prints
  them.
- The newer Garmin table downgrades an LPV to LNAV/VNAV first, where the
  approach has those minima, and treats "before" and "after" the FAF
  differently (acknowledging a message to get the CDI back). Here every
  downgrade is to LNAV, as the 500W guide describes, and nothing needs
  acknowledging.
- The GPS Status and SBAS pages show the failures since 2026-11-30
  (`gtn/checks/2026-11-30-gps-status-failures.md`).
- The GDU 1210 reads the navigator's mode and glidepath, so it follows a
  downgrade, but it has no "NO GP" text and was not looked at.
- A failure set on the gateway is lost if the gateway moves to another
  instance, as the simulator's own failures are.
- The stand-alone `cmd/gns` and `cmd/gtn` report no integrity, so they
  never downgrade.
