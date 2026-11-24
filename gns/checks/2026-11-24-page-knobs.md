# Check record: right knobs stop at the first and last page (2026-11-24)

**Sources.** Observed on a real GNS 530 by the user: the large right knob
does not go past the first (NAV) or last (NRST) page group, and the small
right knob does not go past the first or last page of a group. The pilot
turns back the other way. The unit used to wrap round at both ends. No
trainer files or binaries were opened.

**Evidence.** `go test ./gns/...`, with the new `TestRightKnobsStopAtEnds`.
Four tests that reached the last page by turning backwards from the first
now turn forwards, as a pilot would.

| Behaviour | Source | Test |
|---|---|---|
| Large right knob stops at NAV (turning left) and NRST (turning right) | real GNS 530 (user) | `TestRightKnobsStopAtEnds` |
| Small right knob stops at the first and last page of every group (NAV, WPT, AUX, NRST) | real GNS 530 (user) | `TestRightKnobsStopAtEnds` |
| Turning back from the last page reaches the first page again | real GNS 530 (user) | `TestRightKnobsStopAtEnds` |
| TERRAIN, the last NAV page, stays on TERRAIN when turned further | real GNS 530 (user) | `TestTerrainNotAvailable` |
| FPL key pages (active plan, catalogue) stop at either page | assumed to match the main groups | `TestRightKnobsStopAtEnds` |

**Differences / not checked.** The FPL pages were not checked on the real
unit; they follow the main groups. Lists and character fields under the
cursor still wrap (identifier characters, procedure lists, runways); those
were not part of this observation.
