# Check record — screen look and bezel vs the trainer (2026-11-22)

**Method.** Colours and geometry sampled from 1:1 captures of the trainer's
320x234 display (frames recorded during the sequencing flight), then the same
scenario rendered by `TestTrainerScenarioYSBK` and compared side by side.

## Measured on the trainer

- **Palette:** pure primaries only — blue `#0000FF`, cyan `#00FFFF`, green
  `#00FF00`, white, magenta `#FF00FF`, yellow `#FFFF00`, black. No anti-aliasing.
- **Left column:** 64 px wide. COM box y 0–51, VLOC box 53–107, station box
  109–169 (blue, cyan border); annunciator box 171–220 (black, cyan border,
  three rows). Label (small cyan), active frequency (large white), standby
  (large cyan; under the tuning cursor white on a cyan block).
- **Bottom bar:** cyan line at y=221; black left part (GPS/VLOC green, OBS/SUSP,
  MSG yellow — black on yellow while flashing); blue right part from x=166 with
  the page group in white and page boxes 5x8 px on a 7 px pitch (current filled
  white, others cyan outlines); alerts replace the group name.
- **GPS window:** 256x221. Map pages on black; data pages on blue with black,
  cyan-outlined boxes, cyan labels, green values, white titles.
- **Default NAV:** small cyan labels, large green values with stacked unit
  suffixes, cyan compass arc with heading labels every 30°, green bearing
  pointer, leg idents large green with a magenta arrow.
- **Menus:** blue window, cyan double border, cyan title, white items, selected
  item white with blue text.
- **Map Setup defaults:** see 2026-11-22-australian-data.md.

## Implemented

All of the above (`gns/gfx/text.go`, `gns/unit/frame.go`, Default NAV in
`pages_nav.go`). Text uses the open **Go Bold** font (BSD) at 8/9/12 px and a
large size chosen so "136.975" fits the COM box — not Garmin's typeface.

## Scaling (resolution-independent rendering)

The screen is drawn in the 320x234 logical grid but rendered at an integer
scale S (`Unit.DrawScaled`, `screen.png?s=N`, 1..8): shapes and lines at the
physical resolution, text from Go Bold at S times the size (shrunk slightly
where hinting would make it wider, so layout is identical at every scale).
S=1 keeps the trainer's crisp, un-smoothed pixels; S≥2 anti-aliases glyph
edges. The browser asks for the scale matching the displayed size in device
pixels (window size, browser zoom and display scaling) and re-asks on resize.
Render time measured: 3 ms (1x), 6 ms (2x), 17 ms (4x), 56 ms (8x).

## Bezel

`go run ./cmd/gns/bezelgen` draws our own SVG artwork (no manufacturer marks
or bitmaps): panel, COM/VLOC flip-flop keys, RNG rocker, D→, MENU, CLR, ENT,
the bottom row (CDI OBS MSG FPL VNAV PROC), a power knob and two dual
concentric knobs with drawn arrows. `layout.json` places them; the browser page
adds click areas over the knob arrows (as on the trainer: click an arrow to
turn, the centre to push), wheel turning and press-and-hold.

## Still different

- Typeface shapes (Go Bold vs Garmin's) and exact glyph sizes.
- Data pages use one generic box per page; the trainer has several boxed
  sections per page (e.g. WPT: IDENT/FACILITY & CITY, POSITION, ELEV, FUEL).
- No base map (water, roads) or airspace shading on the Default NAV map.
- The trainer's HSI and autopilot panel under the unit are not reproduced.
