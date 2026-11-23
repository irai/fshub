"""Parametric desk stand for the RealSimGear GNS530.

Generates gns530_stand.stl, already oriented for printing: the panel lies
face-down on the bed and the two side legs (plus a rear crossbar) grow
straight up, so no supports are needed.

Cutout and screw holes come from RealSimGear's GNS530 drawing
(https://help.realsimgear.com/panel-cutouts-dimensions-realsimgear-help-center):
  cutout 154.8 x 108.3 mm, with a 83 mm wide x 5 mm tab rising into the
  bottom edge; 4 x M3 clearance holes (3.5 mm) on a 75 x 110 mm pattern,
  bottom pair 1.15 mm above the cutout's bottom edge.
The unit's bezel is 158 x 118 mm and sits 22 mm in front of the panel.

Requires: pip install manifold3d numpy
"""
import math
import struct
from pathlib import Path

import numpy as np
from manifold3d import CrossSection, JoinType, Manifold

# ---- parameters (mm / degrees) ------------------------------------------
CLEAR = 0.3            # extra clearance per side on the cutout
HOLE_D = 3.6           # 3.5 mm drawing hole + a little for print shrink
PANEL_W = 180.0
PANEL_H = 155.0
PANEL_T = 4.0
CUT_BOTTOM = 25.0      # panel bottom edge -> cutout bottom edge
TILT = 15.0            # panel lean back from vertical
LEG_T = 5.0            # leg plate thickness
LEG_H = 100.0          # how far up the panel back the legs reach
LEG_DEPTH = 80.0       # how far back the legs reach (perpendicular to panel)
BAR_LEN = 12.0         # rear crossbar size along the desk
BAR_T = 4.0
RIB_H = 10.0           # stiffening rib along the panel back, under the cutout

# GNS530 drawing (mm)
CUT_W, CUT_H = 154.8, 108.3
TAB_W, TAB_H = 83.0, 5.0
HOLE_DX = 75.0
HOLE_Y = (1.15, 111.18)  # from cutout bottom edge


def rect(x0, y0, w, h):
    return CrossSection.square([w, h]).translate([x0, y0])


def rounded(cs, r):
    return cs.offset(-r, JoinType.Round).offset(r, JoinType.Round)


def poly(pts):
    return CrossSection([pts])


def build():
    # --- panel (XY plane, Z = thickness; front face on the bed) ---
    panel = rect(-PANEL_W / 2, 0, PANEL_W, PANEL_H)
    panel = rounded(panel, 4.0)

    cut = rect(-CUT_W / 2 - CLEAR, CUT_BOTTOM - CLEAR, CUT_W + 2 * CLEAR, CUT_H + 2 * CLEAR)
    cut = rounded(cut, 1.0)
    tab_w = TAB_W - 2 * CLEAR
    tab = rect(-tab_w / 2, CUT_BOTTOM - 3, tab_w, TAB_H - CLEAR + 3)
    tab = rounded(tab, 1.0)
    cut = cut - tab

    holes = []
    for hx in (-HOLE_DX / 2, HOLE_DX / 2):
        for hy in HOLE_Y:
            holes.append(CrossSection.circle(HOLE_D / 2, 48).translate([hx, CUT_BOTTOM + hy]))
    for h in holes:
        cut = cut + h

    body = Manifold.extrude(panel - cut, PANEL_T)

    # --- legs, drawn in the (u = up the panel, w = behind the panel) plane ---
    t = math.tan(math.radians(TILT))
    s, c = math.sin(math.radians(TILT)), math.cos(math.radians(TILT))
    foot = (LEG_DEPTH * t, PANEL_T + LEG_DEPTH)  # sits on the desk line u = (w - T) * tan
    leg_cs = poly([(0, 0), (LEG_H, 0), foot, (0, PANEL_T)])
    leg_x = CUT_W / 2 + CLEAR + 2.5  # just outside the cutout
    for side in (-1, 1):
        x0 = leg_x if side > 0 else -leg_x - LEG_T
        leg = Manifold.extrude(leg_cs, LEG_T).rotate([90, 0, 90]).translate([x0, 0, 0])
        body = body + leg

    # rear crossbar joining the feet, lying on the desk line
    d = (s, c)    # along the desk line, toward the foot
    n = (c, -s)   # into the stand
    p1 = foot
    p0 = (p1[0] - BAR_LEN * d[0], p1[1] - BAR_LEN * d[1])
    bar_cs = poly([p0,
                   (p0[0] + BAR_T * n[0], p0[1] + BAR_T * n[1]),
                   (p1[0] + BAR_T * n[0], p1[1] + BAR_T * n[1]),
                   p1])  # counter-clockwise
    span = 2 * (leg_x + LEG_T)
    bar = Manifold.extrude(bar_cs, span).rotate([90, 0, 90]).translate([-span / 2, 0, 0])
    body = body + bar

    # stiffening rib on the panel back, below the cutout
    # (starts at u=5 so its back corner stays above the desk at this tilt)
    rib = Manifold.cube([span, 12.0, PANEL_T + RIB_H]).translate([-span / 2, 5.0, 0])
    body = body + rib
    return body


def write_stl(m: Manifold, path: Path):
    mesh = m.to_mesh()
    v = np.asarray(mesh.vert_properties)[:, :3]
    v = v - [v[:, 0].min(), v[:, 1].min(), v[:, 2].min()]  # sit on the bed at the origin
    f = np.asarray(mesh.tri_verts)
    tri = v[f]
    nrm = np.cross(tri[:, 1] - tri[:, 0], tri[:, 2] - tri[:, 0])
    nrm /= np.linalg.norm(nrm, axis=1, keepdims=True) + 1e-12
    with open(path, "wb") as fh:
        fh.write(b"GNS530 stand".ljust(80, b"\0"))
        fh.write(struct.pack("<I", len(f)))
        rec = np.zeros(len(f), dtype=[("n", "<f4", 3), ("v", "<f4", (3, 3)), ("a", "<u2")])
        rec["n"], rec["v"] = nrm, tri
        fh.write(rec.tobytes())
    return v.max(axis=0), len(f)


if __name__ == "__main__":
    m = build()
    out = Path(__file__).with_name("gns530_stand.stl")
    size, n = write_stl(m, out)
    print(f"wrote {out}  triangles={n}  genus={m.genus()}  volume={m.volume() / 1000:.1f} cm3")
    print(f"bounding box: {size[0]:.1f} x {size[1]:.1f} x {size[2]:.1f} mm")
