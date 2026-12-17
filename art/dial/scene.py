"""Retro dial radio scene for the TECHO5-Radio add-on art.

Run headless:
  CUDA_VISIBLE_DEVICES=0 blender -b --factory-startup --python scene.py -- \
      --size show5 --variant idle --samples 256 --out out/raw_show5_idle.png

variants: idle | playing | needle (transparent needle sprite at 88.0 MHz)
Also writes out/geom_<size>.json with the projected scale and needle pixel positions.
"""
import bpy
import bmesh
import math
import os
import sys
import json
from mathutils import Vector
from bpy_extras.object_utils import world_to_camera_view

HERE = os.path.dirname(os.path.abspath(__file__))
TEX = os.path.join(HERE, "tex")
argv = sys.argv[sys.argv.index("--") + 1:] if "--" in sys.argv else []
args = {}
for i in range(0, len(argv), 2):
    args[argv[i].lstrip("-")] = argv[i + 1]
SIZE = args.get("size", "show5")
VARIANT = args.get("variant", "idle")
SAMPLES = int(args.get("samples", "256"))
OUT = args.get("out", os.path.join(HERE, "out", f"raw_{SIZE}_{VARIANT}.png"))
NEEDLE_F = float(args.get("freq", "88.0"))
GLASS_GLINT = float(args.get("glint", "0.07"))
GLOW = float(args.get("glow", "1.0"))
SAVE_BLEND = args.get("blend", "")

SIZES = {
    # name: (res_x, res_y, frame_width_m, center_x, center_z)
    "show5": (960, 480, 0.660, 0.0, 0.000),
    "show8": (1280, 800, 0.660, 0.0, 0.012),
    "spot": (480, 480, 0.560, 0.0, 0.020),
}

# ---------------------------------------------------------------- layout (meters)
CAB_W, CAB_H, CAB_D = 0.62, 0.36, 0.24
CAB_Z0 = -0.18  # bottom
DIAL_CZ = 0.066
DIAL_RW, DIAL_RH = 0.562, 0.088  # recess
PLATE_W, PLATE_H = 0.546, 0.078  # printed plate (7:1)
U0, U1 = 0.10, 0.90
X88 = -PLATE_W / 2 + U0 * PLATE_W
X108 = -PLATE_W / 2 + U1 * PLATE_W
GR_X0, GR_X1, GR_Z0, GR_Z1 = 0.000, 0.286, -0.152, 0.008
KNOB_Z = -0.080
KNOB_XS = (-0.228, -0.072)
JEWEL = (-0.150, -0.080)
RECESS = 0.010

scene = bpy.context.scene
for o in list(bpy.data.objects):
    bpy.data.objects.remove(o, do_unlink=True)


# ---------------------------------------------------------------- helpers
def link(obj):
    scene.collection.objects.link(obj)
    return obj


def node_mat(name):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    nt = m.node_tree
    bsdf = nt.nodes.get("Principled BSDF")
    return m, nt, bsdf


def setin(node, name, val):
    if name in node.inputs:
        node.inputs[name].default_value = val


def rrect_pts(w, h, r, seg=8, cx=0.0, cz=0.0):
    pts = []
    corners = [(w / 2 - r, h / 2 - r, 0), (-w / 2 + r, h / 2 - r, 90), (-w / 2 + r, -h / 2 + r, 180), (w / 2 - r, -h / 2 + r, 270)]
    for (x, z, a0) in corners:
        for i in range(seg + 1):
            a = math.radians(a0 + 90 * i / seg)
            pts.append((cx + x + r * math.cos(a), cz + z + r * math.sin(a)))
    return pts


def rrect_prism(name, w, h, r, y0, y1, cx=0.0, cz=0.0, seg=8):
    bm = bmesh.new()
    pts = rrect_pts(w, h, r, seg, cx, cz)
    front = [bm.verts.new((x, y0, z)) for x, z in pts]
    back = [bm.verts.new((x, y1, z)) for x, z in pts]
    bm.faces.new(front)
    bm.faces.new(back[::-1])
    n = len(pts)
    for i in range(n):
        j = (i + 1) % n
        bm.faces.new([front[i], front[j], back[j], back[i]])
    bmesh.ops.recalc_face_normals(bm, faces=bm.faces)
    bm.normal_update()
    me = bpy.data.meshes.new(name)
    bm.to_mesh(me)
    bm.free()
    for f in me.polygons:
        f.use_smooth = False
    return link(bpy.data.objects.new(name, me))


def rrect_tube(name, w, h, r, y, radius, mat, cx=0.0, cz=0.0):
    cu = bpy.data.curves.new(name, "CURVE")
    cu.dimensions = "3D"
    sp = cu.splines.new("POLY")
    pts = rrect_pts(w, h, r, 10, cx, cz)
    sp.points.add(len(pts) - 1)
    for p, (x, z) in zip(sp.points, pts):
        p.co = (x, y, z, 1)
    sp.use_cyclic_u = True
    cu.bevel_depth = radius
    cu.bevel_resolution = 6
    cu.use_fill_caps = True
    ob = link(bpy.data.objects.new(name, cu))
    ob.data.materials.append(mat)
    return ob


def plane(name, w, h, loc, rot=(math.pi / 2, 0, 0)):
    me = bpy.data.meshes.new(name)
    bm = bmesh.new()
    bmesh.ops.create_grid(bm, x_segments=1, y_segments=1, size=0.5)
    bmesh.ops.scale(bm, vec=(w, h, 1), verts=bm.verts)
    bm.to_mesh(me)
    bm.free()
    me.uv_layers.new(name="UVMap")
    # create_grid gives UV-less; set UVs from positions
    uv = me.uv_layers[0].data
    for poly in me.polygons:
        for li in poly.loop_indices:
            v = me.vertices[me.loops[li].vertex_index].co
            uv[li].uv = (v.x / w + 0.5, v.y / h + 0.5)
    ob = link(bpy.data.objects.new(name, me))
    ob.location = loc
    ob.rotation_euler = rot
    return ob


# ---------------------------------------------------------------- materials
def walnut_mat():
    m, nt, b = node_mat("Walnut")
    N, L = nt.nodes, nt.links
    tc = N.new("ShaderNodeTexCoord")

    def stretched(sc, kind="noise", nscale=1.0, detail=3.0, distortion=0.0, rough=0.55):
        mp = N.new("ShaderNodeMapping")
        mp.inputs["Scale"].default_value = sc
        L.new(tc.outputs["Object"], mp.inputs["Vector"])
        t = N.new("ShaderNodeTexNoise")
        t.inputs["Scale"].default_value = nscale
        t.inputs["Detail"].default_value = detail
        t.inputs["Roughness"].default_value = rough
        t.inputs["Distortion"].default_value = distortion
        L.new(mp.outputs["Vector"], t.inputs["Vector"])
        return t

    fine = stretched((0.25, 2.0, 160.0), nscale=1.0, detail=4.0, distortion=0.3)
    mid = stretched((0.12, 1.0, 22.0), nscale=1.0, detail=5.0, distortion=0.8)
    broad = stretched((0.6, 0.6, 3.0), nscale=1.0, detail=2.0, distortion=1.5)
    pore = stretched((6.0, 300.0, 600.0), nscale=1.0, detail=1.0)
    # cathedral figure: growth rings around an axis tilted into the veneer plane
    mpw = N.new("ShaderNodeMapping")
    mpw.inputs["Location"].default_value = (0.0, -0.05, 0.02)
    mpw.inputs["Rotation"].default_value = (0.0, 0.0, math.radians(7))
    mpw.inputs["Scale"].default_value = (1.0, 1.0, 1.0)
    L.new(tc.outputs["Object"], mpw.inputs["Vector"])
    wave = N.new("ShaderNodeTexWave")
    wave.wave_type = "RINGS"
    wave.rings_direction = "X"
    wave.wave_profile = "SAW"
    wave.inputs["Scale"].default_value = 75.0
    wave.inputs["Distortion"].default_value = 1.4
    wave.inputs["Detail"].default_value = 4.0
    wave.inputs["Detail Scale"].default_value = 0.7
    wave.inputs["Detail Roughness"].default_value = 0.55
    L.new(mpw.outputs["Vector"], wave.inputs["Vector"])
    wpow = N.new("ShaderNodeMath")
    wpow.operation = "POWER"
    L.new(wave.outputs["Fac"], wpow.inputs[0])
    wpow.inputs[1].default_value = 2.0

    def mad(a, wa, bnode, wb):
        m1 = N.new("ShaderNodeMath")
        m1.operation = "MULTIPLY"
        L.new(a, m1.inputs[0])
        m1.inputs[1].default_value = wa
        m2 = N.new("ShaderNodeMath")
        m2.operation = "MULTIPLY_ADD"
        L.new(bnode, m2.inputs[0])
        m2.inputs[1].default_value = wb
        L.new(m1.outputs[0], m2.inputs[2])
        return m2.outputs[0]

    f1 = mad(fine.outputs["Fac"], 0.12, mid.outputs["Fac"], 0.30)
    f2 = mad(f1, 1.0, broad.outputs["Fac"], 0.22)
    f3 = mad(f2, 1.0, wpow.outputs[0], 0.20)
    ramp = N.new("ShaderNodeValToRGB")
    cr = ramp.color_ramp
    cr.interpolation = "EASE"
    cr.elements[0].position = 0.25
    cr.elements[0].color = (0.040, 0.019, 0.009, 1)
    cr.elements[1].position = 0.65
    cr.elements[1].color = (0.15, 0.078, 0.036, 1)
    e = cr.elements.new(0.45)
    e.color = (0.090, 0.045, 0.020, 1)
    L.new(f3, ramp.inputs["Fac"])
    # pores darken slightly
    pr = N.new("ShaderNodeMapRange")
    pr.inputs["From Min"].default_value = 0.58
    pr.inputs["From Max"].default_value = 0.72
    pr.inputs["To Min"].default_value = 1.0
    pr.inputs["To Max"].default_value = 0.55
    L.new(pore.outputs["Fac"], pr.inputs["Value"])
    mul = N.new("ShaderNodeMix")
    mul.data_type = "RGBA"
    mul.blend_type = "MULTIPLY"
    mul.inputs["Factor"].default_value = 1.0
    L.new(ramp.outputs["Color"], mul.inputs[6])
    comb = N.new("ShaderNodeCombineColor")
    for k in range(3):
        L.new(pr.outputs["Result"], comb.inputs[k])
    L.new(comb.outputs["Color"], mul.inputs[7])
    # crisp fine grain lines: wandering thin dark lines along X
    mpl = N.new("ShaderNodeMapping")
    mpl.inputs["Scale"].default_value = (0.08, 1.0, 1.0)
    L.new(tc.outputs["Object"], mpl.inputs["Vector"])
    lines = N.new("ShaderNodeTexWave")
    lines.wave_type = "BANDS"
    lines.bands_direction = "Z"
    lines.inputs["Scale"].default_value = 420.0
    lines.inputs["Distortion"].default_value = 18.0
    lines.inputs["Detail"].default_value = 3.0
    lines.inputs["Detail Scale"].default_value = 0.4
    L.new(mpl.outputs["Vector"], lines.inputs["Vector"])
    lr = N.new("ShaderNodeMapRange")
    lr.inputs["From Min"].default_value = 0.78
    lr.inputs["From Max"].default_value = 1.0
    lr.inputs["To Min"].default_value = 1.0
    lr.inputs["To Max"].default_value = 0.62
    L.new(lines.outputs["Fac"], lr.inputs["Value"])
    comb2 = N.new("ShaderNodeCombineColor")
    for k in range(3):
        L.new(lr.outputs["Result"], comb2.inputs[k])
    mul2 = N.new("ShaderNodeMix")
    mul2.data_type = "RGBA"
    mul2.blend_type = "MULTIPLY"
    mul2.inputs["Factor"].default_value = 1.0
    L.new(mul.outputs[2], mul2.inputs[6])
    L.new(comb2.outputs["Color"], mul2.inputs[7])
    # warm/red vs gray tone drift
    tone = stretched((0.5, 1.0, 4.0), nscale=1.3, detail=2.0)
    tmix = N.new("ShaderNodeMix")
    tmix.data_type = "RGBA"
    tmix.blend_type = "MULTIPLY"
    L.new(tone.outputs["Fac"], tmix.inputs["Factor"])
    L.new(mul2.outputs[2], tmix.inputs[6])
    tmix.inputs[7].default_value = (1.0, 0.82, 0.70, 1)
    L.new(tmix.outputs[2], b.inputs["Base Color"])
    setin(b, "Roughness", 0.45)
    setin(b, "Coat Weight", 1.0)
    setin(b, "Coat IOR", 1.5)
    bump = N.new("ShaderNodeBump")
    bump.inputs["Strength"].default_value = 0.12
    bump.inputs["Distance"].default_value = 0.0003
    L.new(pr.outputs["Result"], bump.inputs["Height"])
    L.new(bump.outputs["Normal"], b.inputs["Normal"])
    # faint coat wear/smudges
    sm = N.new("ShaderNodeTexNoise")
    sm.inputs["Scale"].default_value = 14.0
    sm.inputs["Detail"].default_value = 8.0
    smr = N.new("ShaderNodeMapRange")
    smr.inputs["To Min"].default_value = 0.04
    smr.inputs["To Max"].default_value = 0.14
    L.new(sm.outputs["Fac"], smr.inputs["Value"])
    L.new(smr.outputs["Result"], b.inputs["Coat Roughness"])
    return m


def brass_mat(name="Brass", rough=0.22):
    m, nt, b = node_mat(name)
    N, L = nt.nodes, nt.links
    setin(b, "Base Color", (0.78, 0.56, 0.28, 1))
    setin(b, "Metallic", 1.0)
    nz = N.new("ShaderNodeTexNoise")
    nz.inputs["Scale"].default_value = 160.0
    nz.inputs["Detail"].default_value = 6.0
    mr = N.new("ShaderNodeMapRange")
    mr.inputs["To Min"].default_value = rough * 0.6
    mr.inputs["To Max"].default_value = rough * 1.6
    L.new(nz.outputs["Fac"], mr.inputs["Value"])
    L.new(mr.outputs["Result"], b.inputs["Roughness"])
    return m


def bakelite_mat():
    m, nt, b = node_mat("Bakelite")
    setin(b, "Base Color", (0.045, 0.018, 0.010, 1))
    setin(b, "Roughness", 0.18)
    setin(b, "Coat Weight", 0.6)
    setin(b, "Coat Roughness", 0.06)
    setin(b, "Subsurface Weight", 0.05)
    return m


def simple(name, col, rough=0.5, metal=0.0, **kw):
    m, nt, b = node_mat(name)
    setin(b, "Base Color", (*col, 1))
    setin(b, "Roughness", rough)
    setin(b, "Metallic", metal)
    for k, v in kw.items():
        setin(b, k.replace("_", " "), v)
    return m


def glass_mat():
    m, nt, b = node_mat("DialGlass")
    setin(b, "Base Color", (1, 1, 1, 1))
    setin(b, "Transmission Weight", 1.0)
    setin(b, "Roughness", 0.0)
    setin(b, "IOR", 1.52)
    # faint dust/smudge on the glass
    N, L = nt.nodes, nt.links
    nz = N.new("ShaderNodeTexNoise")
    nz.inputs["Scale"].default_value = 40.0
    nz.inputs["Detail"].default_value = 10.0
    mr = N.new("ShaderNodeMapRange")
    mr.inputs["From Min"].default_value = 0.5
    mr.inputs["From Max"].default_value = 0.8
    mr.inputs["To Min"].default_value = 0.0
    mr.inputs["To Max"].default_value = 0.06
    L.new(nz.outputs["Fac"], mr.inputs["Value"])
    L.new(mr.outputs["Result"], b.inputs["Roughness"])
    # soft window-like reflection streaks (diagonal) added as faint emission on the glass only
    tc = N.new("ShaderNodeTexCoord")
    sep = N.new("ShaderNodeSeparateXYZ")
    L.new(tc.outputs["Object"], sep.inputs["Vector"])
    v = N.new("ShaderNodeMath")
    v.operation = "MULTIPLY_ADD"
    L.new(sep.outputs["Z"], v.inputs[0])
    v.inputs[1].default_value = 2.2
    L.new(sep.outputs["X"], v.inputs[2])

    def band(c, w, amp):
        d = N.new("ShaderNodeMath"); d.operation = "SUBTRACT"
        L.new(v.outputs[0], d.inputs[0]); d.inputs[1].default_value = c
        q = N.new("ShaderNodeMath"); q.operation = "DIVIDE"
        L.new(d.outputs[0], q.inputs[0]); q.inputs[1].default_value = w
        sq = N.new("ShaderNodeMath"); sq.operation = "MULTIPLY"
        L.new(q.outputs[0], sq.inputs[0]); L.new(q.outputs[0], sq.inputs[1])
        ng = N.new("ShaderNodeMath"); ng.operation = "MULTIPLY"
        L.new(sq.outputs[0], ng.inputs[0]); ng.inputs[1].default_value = -1.0
        ex = N.new("ShaderNodeMath"); ex.operation = "EXPONENT"
        L.new(ng.outputs[0], ex.inputs[0])
        am = N.new("ShaderNodeMath"); am.operation = "MULTIPLY"
        L.new(ex.outputs[0], am.inputs[0]); am.inputs[1].default_value = amp
        return am.outputs[0]

    b1 = band(-0.10, 0.045, 1.0)
    b2 = band(-0.02, 0.012, 0.6)
    b3 = band(0.20, 0.06, 0.5)
    s1 = N.new("ShaderNodeMath"); s1.operation = "ADD"
    L.new(b1, s1.inputs[0]); L.new(b2, s1.inputs[1])
    s2 = N.new("ShaderNodeMath"); s2.operation = "ADD"
    L.new(s1.outputs[0], s2.inputs[0]); L.new(b3, s2.inputs[1])
    em = N.new("ShaderNodeEmission")
    em.inputs["Color"].default_value = (0.85, 0.9, 1.0, 1)
    sc = N.new("ShaderNodeMath"); sc.operation = "MULTIPLY"
    L.new(s2.outputs[0], sc.inputs[0]); sc.inputs[1].default_value = GLASS_GLINT
    L.new(sc.outputs[0], em.inputs["Strength"])
    add = N.new("ShaderNodeAddShader")
    out = nt.nodes.get("Material Output")
    L.new(b.outputs[0], add.inputs[0])
    L.new(em.outputs[0], add.inputs[1])
    L.new(add.outputs[0], out.inputs["Surface"])
    return m


def dial_mat(on):
    m, nt, b = node_mat("DialFace")
    N, L = nt.nodes, nt.links
    img = N.new("ShaderNodeTexImage")
    img.image = bpy.data.images.load(os.path.join(TEX, "dial_face.png"))
    glow = N.new("ShaderNodeTexImage")
    glow.image = bpy.data.images.load(os.path.join(TEX, "dial_glow.png"))
    glow.image.colorspace_settings.name = "Non-Color"
    dim = N.new("ShaderNodeMix")
    dim.data_type = "RGBA"
    dim.blend_type = "MULTIPLY"
    dim.inputs["Factor"].default_value = 1.0
    L.new(img.outputs["Color"], dim.inputs[6])
    dim.inputs[7].default_value = (0.28, 0.24, 0.19, 1) if on else (0.72, 0.70, 0.66, 1)
    L.new(dim.outputs[2], b.inputs["Base Color"])
    setin(b, "Roughness", 0.5)
    if on:
        tint = N.new("ShaderNodeMix")
        tint.data_type = "RGBA"
        tint.blend_type = "MULTIPLY"
        tint.inputs["Factor"].default_value = 1.0
        sqr = N.new("ShaderNodeMix")
        sqr.data_type = "RGBA"
        sqr.blend_type = "MULTIPLY"
        sqr.inputs["Factor"].default_value = 1.0
        L.new(img.outputs["Color"], sqr.inputs[6])
        L.new(img.outputs["Color"], sqr.inputs[7])
        L.new(sqr.outputs[2], tint.inputs[6])
        tint.inputs[7].default_value = (1.0, 0.40, 0.06, 1)  # warm incandescent
        L.new(tint.outputs[2], b.inputs["Emission Color"])
        sm = N.new("ShaderNodeMath")
        sm.operation = "MULTIPLY"
        L.new(glow.outputs["Color"], sm.inputs[0])
        sm.inputs[1].default_value = GLOW
        L.new(sm.outputs[0], b.inputs["Emission Strength"])
    return m


def cloth_mat():
    m, nt, b = node_mat("Cloth")
    N, L = nt.nodes, nt.links
    tc = N.new("ShaderNodeTexCoord")
    mp = N.new("ShaderNodeMapping")
    s = 1.0 / 0.20
    mp.inputs["Scale"].default_value = (s, s, s)
    L.new(tc.outputs["UV"], mp.inputs["Vector"])
    col = N.new("ShaderNodeTexImage")
    col.image = bpy.data.images.load(os.path.join(TEX, "cloth_col.png"))
    h = N.new("ShaderNodeTexImage")
    h.image = bpy.data.images.load(os.path.join(TEX, "cloth_h.png"))
    h.image.colorspace_settings.name = "Non-Color"
    for t in (col, h):
        t.interpolation = "Cubic"
        L.new(mp.outputs["Vector"], t.inputs["Vector"])
    # darken a touch so text reads over it
    hsv = N.new("ShaderNodeHueSaturation")
    hsv.inputs["Value"].default_value = 0.8
    hsv.inputs["Saturation"].default_value = 0.9
    L.new(col.outputs["Color"], hsv.inputs["Color"])
    L.new(hsv.outputs["Color"], b.inputs["Base Color"])
    setin(b, "Roughness", 0.85)
    setin(b, "Sheen Weight", 0.6)
    setin(b, "Sheen Roughness", 0.4)
    bump = N.new("ShaderNodeBump")
    bump.inputs["Strength"].default_value = 0.9
    bump.inputs["Distance"].default_value = 0.0006
    L.new(h.outputs["Color"], bump.inputs["Height"])
    L.new(bump.outputs["Normal"], b.inputs["Normal"])
    return m


def wall_mat():
    m, nt, b = node_mat("Wall")
    N, L = nt.nodes, nt.links
    nz = N.new("ShaderNodeTexNoise")
    nz.inputs["Scale"].default_value = 6.0
    nz.inputs["Detail"].default_value = 6.0
    ramp = N.new("ShaderNodeValToRGB")
    ramp.color_ramp.elements[0].color = (0.035, 0.032, 0.026, 1)
    ramp.color_ramp.elements[1].color = (0.060, 0.052, 0.040, 1)
    L.new(nz.outputs["Fac"], ramp.inputs["Fac"])
    L.new(ramp.outputs["Color"], b.inputs["Base Color"])
    setin(b, "Roughness", 0.9)
    return m


# v3 realism pass: photographed CC0 textures, wear, dust, tarnish, smudges (overrides the v2 builders above)
exec(open(os.path.join(HERE, "realism.py")).read())

MAT = dict(
    walnut=walnut_mat(),
    brass=brass_mat(),
    brass_satin=brass_mat("BrassSatin", 0.35),
    bakelite=bakelite_mat(),
    glass=glass_mat(),
    dial=dial_mat(VARIANT == "playing"),
    cloth=cloth_mat(),
    wall=wall_mat(),
    recess=simple("RecessBlack", (0.012, 0.010, 0.008), 0.6),
    needle=simple("Needle", (0.55, 0.06, 0.02), 0.35, Coat_Weight=0.5),
    cream=simple("CreamPaint", (0.62, 0.50, 0.30), 0.4),
    table=walnut_mat("TableWood", tint=(0.22, 0.21, 0.20), wear_amt=0.0, dust_amt=0.0, loc=(0.1, 0.4, 0.0), scale=0.7),
    paint=worn_paint_mat("LabelPaint"),
)

# ---------------------------------------------------------------- cabinet
_me = bpy.data.meshes.new("Cabinet")
_bm = bmesh.new()
bmesh.ops.create_cube(_bm, size=1.0)
bmesh.ops.scale(_bm, vec=(CAB_W, CAB_D, CAB_H), verts=_bm.verts)
bmesh.ops.translate(_bm, vec=(0, CAB_D / 2, CAB_Z0 + CAB_H / 2), verts=_bm.verts)
_bm.to_mesh(_me)
_bm.free()
cab = link(bpy.data.objects.new("Cabinet", _me))
bv = cab.modifiers.new("Round", "BEVEL")
bv.width = 0.028
bv.segments = 10
bv.limit_method = "ANGLE"
bv.angle_limit = math.radians(60)
bv.mark_sharp = True
bv.profile = 0.5
for (nm, w, h, r, cx, cz) in [
    ("CutDial", DIAL_RW, DIAL_RH, 0.010, 0.0, DIAL_CZ),
    ("CutGrille", GR_X1 - GR_X0, GR_Z1 - GR_Z0, 0.010, (GR_X0 + GR_X1) / 2, (GR_Z0 + GR_Z1) / 2),
]:
    c = rrect_prism(nm, w, h, r, -0.05, RECESS, cx=cx, cz=cz, seg=8)
    c.hide_render = True
    c.hide_viewport = True
    bo = cab.modifiers.new(nm, "BOOLEAN")
    bo.operation = "DIFFERENCE"
    bo.object = c
bv2 = cab.modifiers.new("Edge", "BEVEL")
bv2.width = 0.0012
bv2.segments = 3
bv2.limit_method = "ANGLE"
bv2.angle_limit = math.radians(50)
bv2.harden_normals = True
# seam: a 1 mm groove around the shell 12 mm behind the front, where the front panel meets the sides
_r_out = rrect_prism("SeamOuter", CAB_W + 0.04, CAB_H + 0.04, 0.02, 0.0115, 0.0125, cz=CAB_Z0 + CAB_H / 2, seg=8)
_r_in = rrect_prism("SeamInner", CAB_W - 0.0116, CAB_H - 0.0116, 0.0225, 0.011, 0.013, cz=CAB_Z0 + CAB_H / 2, seg=12)
_bi = _r_out.modifiers.new("Hole", "BOOLEAN")
_bi.operation = "DIFFERENCE"
_bi.object = _r_in
for _o in (_r_out, _r_in):
    _o.hide_render = True
    _o.hide_viewport = True
bseam = cab.modifiers.new("Seam", "BOOLEAN")
bseam.operation = "DIFFERENCE"
bseam.object = _r_out
for p in cab.data.polygons:
    p.use_smooth = True
cab.data.materials.append(MAT["walnut"])

# dial assembly
dial_plate = plane("DialPlate", PLATE_W, PLATE_H, (0, RECESS - 0.0005, DIAL_CZ))
dial_plate.data.materials.append(MAT["dial"])
back = plane("DialBack", DIAL_RW, DIAL_RH, (0, RECESS - 0.0002, DIAL_CZ))
back.data.materials.append(MAT["recess"])
glass = rrect_prism("Glass", DIAL_RW - 0.002, DIAL_RH - 0.002, 0.009, 0.0015, 0.0045, cz=DIAL_CZ)
glass.data.materials.append(MAT["glass"])
rrect_tube("DialBezel", DIAL_RW + 0.004, DIAL_RH + 0.004, 0.012, -0.001, 0.0032, MAT["brass"], cz=DIAL_CZ)


def fx(f):
    return X88 + (f - 88.0) / 20.0 * (X108 - X88)


needle = rrect_prism("Needle", 0.0022, PLATE_H * 0.86, 0.0006, RECESS - 0.0035, RECESS - 0.0020, cx=fx(NEEDLE_F), cz=DIAL_CZ, seg=3)
needle.data.materials.append(MAT["needle"])

# grille
gw, gh = GR_X1 - GR_X0, GR_Z1 - GR_Z0
cloth = plane("Cloth", gw, gh, ((GR_X0 + GR_X1) / 2, RECESS - 0.0003, (GR_Z0 + GR_Z1) / 2))
cloth.data.materials.append(MAT["cloth"])
rrect_tube("GrilleBezel", gw + 0.004, gh + 0.004, 0.012, -0.001, 0.0032, MAT["brass"], cx=(GR_X0 + GR_X1) / 2, cz=(GR_Z0 + GR_Z1) / 2)
# subtle fretwork: three slim horizontal brass rods across the cloth
for k in range(1, 4):
    z = GR_Z0 + gh * k / 4
    bpy.ops.mesh.primitive_cylinder_add(vertices=24, radius=0.0012, depth=gw - 0.004, location=((GR_X0 + GR_X1) / 2, RECESS - 0.003, z), rotation=(0, math.pi / 2, 0))
    rod = bpy.context.active_object
    for p in rod.data.polygons:
        p.use_smooth = True
    rod.data.materials.append(MAT["brass_satin"])


# knobs
def knob(name, x, z, r=0.027, hgt=0.024, ridges=40):
    prof = []  # (depth from panel, radius, knurl)
    prof += [(0.0, r * 1.18, 0), (0.0025, r * 1.18, 0), (0.0035, r * 1.12, 0), (0.0045, r * 1.0, 0)]
    steps = 10
    for i in range(steps + 1):
        t = i / steps
        prof.append((0.0045 + t * (hgt - 0.008), r * (1.0 - 0.06 * t), 1))
    # rounded top edge
    for i in range(1, 7):
        a = math.radians(90 * i / 6)
        prof.append((hgt - 0.0035 + 0.0035 * math.sin(a), r * 0.94 - 0.004 * (1 - math.cos(a)), 0))
    # domed top face
    for i in range(1, 8):
        t = i / 8
        rr = (r * 0.94 - 0.004) * (1 - t)
        prof.append((hgt + 0.0015 * math.sin(t * math.pi / 2), rr, 0))
    seg = ridges * 4
    bm = bmesh.new()
    rings = []
    for (dz, rad, kn) in prof:
        ring = []
        for j in range(seg):
            a = 2 * math.pi * j / seg
            k = 1.0 + (0.035 * (0.5 + 0.5 * math.cos(a * ridges)) if kn else 0.0)
            ring.append(bm.verts.new((x + rad * k * math.cos(a), -dz, z + rad * k * math.sin(a))))
        rings.append(ring)
    for a_, b_ in zip(rings[:-1], rings[1:]):
        for j in range(seg):
            jj = (j + 1) % seg
            bm.faces.new([a_[j], a_[jj], b_[jj], b_[j]])
    tip = bm.verts.new((x, -(hgt + 0.0015), z))
    last = rings[-1]
    for j in range(seg):
        bm.faces.new([last[j], last[(j + 1) % seg], tip])
    bm.normal_update()
    me = bpy.data.meshes.new(name)
    bm.to_mesh(me)
    bm.free()
    for p in me.polygons:
        p.use_smooth = True
    ob = link(bpy.data.objects.new(name, me))
    ob.data.materials.append(MAT["bakelite"])
    # brass insert ring on the face
    bpy.ops.mesh.primitive_torus_add(major_radius=r * 0.62, minor_radius=0.0011, location=(x, -(hgt + 0.0009), z), rotation=(math.pi / 2, 0, 0))
    t = bpy.context.active_object
    for p in t.data.polygons:
        p.use_smooth = True
    t.data.materials.append(MAT["brass"])
    # thin brass rim on the skirt
    bpy.ops.mesh.primitive_torus_add(major_radius=r * 1.18 - 0.0003, minor_radius=0.0010, major_segments=96, minor_segments=12, location=(x, -0.0026, z), rotation=(math.pi / 2, 0, 0))
    t2 = bpy.context.active_object
    for p in t2.data.polygons:
        p.use_smooth = True
    t2.data.materials.append(MAT["brass"])
    # cream pointer line
    ln = rrect_prism(name + "Ptr", 0.0022, r * 0.55, 0.0009, -(hgt + 0.0019), -(hgt + 0.0005), cx=x, cz=z + r * 0.42, seg=3)
    ln.rotation_euler = (0, 0, 0)
    ln.data.materials.append(MAT["cream"])
    return ob


for i, kx in enumerate(KNOB_XS):
    knob(f"Knob{i}", kx, KNOB_Z)

# pilot jewel
bpy.ops.mesh.primitive_ico_sphere_add(subdivisions=2, radius=0.0105, location=(JEWEL[0], -0.0015, JEWEL[1]))
jewel = bpy.context.active_object
jewel.scale = (1, 0.65, 1)
jm, jnt, jb = node_mat("Jewel")
setin(jb, "Base Color", (0.9, 0.18, 0.05, 1))
setin(jb, "Transmission Weight", 1.0)
setin(jb, "Roughness", 0.02)
setin(jb, "IOR", 1.6)
jewel.data.materials.append(jm)
bpy.ops.mesh.primitive_torus_add(major_radius=0.0125, minor_radius=0.0022, location=(JEWEL[0], -0.0005, JEWEL[1]), rotation=(math.pi / 2, 0, 0))
jt = bpy.context.active_object
for p in jt.data.polygons:
    p.use_smooth = True
jt.data.materials.append(MAT["brass"])
# lamp behind the jewel: dark socket, glowing when playing
bpy.ops.mesh.primitive_uv_sphere_add(radius=0.006, location=(JEWEL[0], 0.004, JEWEL[1]))
bulb = bpy.context.active_object
if VARIANT == "playing":
    bm_, bnt, bb = node_mat("Bulb")
    setin(bb, "Base Color", (1, 0.5, 0.2, 1))
    setin(bb, "Emission Color", (1.0, 0.30, 0.06, 1))
    setin(bb, "Emission Strength", 18.0)
    bulb.data.materials.append(bm_)
else:
    bulb.data.materials.append(MAT["recess"])


# lettering
def text(name, s, size, x, z, font, mat, extrude=0.0003, align="CENTER", y=-0.0002):
    cu = bpy.data.curves.new(name, "FONT")
    cu.body = s
    cu.font = bpy.data.fonts.load(font)
    cu.size = size
    cu.align_x = align
    cu.align_y = "CENTER"
    cu.extrude = extrude
    cu.bevel_depth = min(extrude * 0.25, 0.00015)
    ob = link(bpy.data.objects.new(name, cu))
    ob.location = (x, y - extrude, z)
    ob.rotation_euler = (math.pi / 2, 0, 0)
    ob.data.materials.append(mat)
    return ob


LATO = "/usr/share/fonts/truetype/lato/"
maker = text("Maker", "Fairhaven", 0.028, JEWEL[0], -0.024, LATO + "Lato-BoldItalic.ttf", MAT["brass"], extrude=0.0008)
maker.data.bevel_depth = 0.00028
maker.data.bevel_resolution = 3
maker.rotation_euler = (math.pi / 2, 0, math.radians(0.6))  # set by hand, a touch off level
_mme = bpy.data.meshes.new_from_object(maker.evaluated_get(bpy.context.evaluated_depsgraph_get()))
_mob = link(bpy.data.objects.new("MakerMesh", _mme))
_mob.matrix_world = maker.matrix_world.copy()
bpy.data.objects.remove(maker, do_unlink=True)
maker = _mob
_tx = bpy.data.textures.new("MakerWobble", "CLOUDS")
_tx.noise_scale = 0.004
_dm = maker.modifiers.new("Wobble", "DISPLACE")
_dm.texture = _tx
_dm.texture_coords = "GLOBAL"
_dm.strength = 0.00035
_dm.mid_level = 0.5
text("LblVol", "V O L U M E", 0.0072, KNOB_XS[0], -0.130, LATO + "Lato-Bold.ttf", MAT["paint"], extrude=0.00008)
text("LblTune", "T U N I N G", 0.0072, KNOB_XS[1], -0.130, LATO + "Lato-Bold.ttf", MAT["paint"], extrude=0.00008)
text("LblPow", "POWER", 0.0058, JEWEL[0], -0.106, LATO + "Lato-Bold.ttf", MAT["paint"], extrude=0.00008)

# environment: wall + table
wall = plane("Wall", 6, 3, (0, 0.9, 0.5))
wall.data.materials.append(MAT["wall"])
table = plane("Table", 6, 3, (0, 0.6, CAB_Z0), rot=(0, 0, 0))
table.data.materials.append(MAT["table"])

world = bpy.data.worlds.new("W")
scene.world = world
world.use_nodes = True
wn = world.node_tree.nodes
env = wn.new("ShaderNodeTexEnvironment")
env.image = bpy.data.images.load(os.path.join(os.path.dirname(bpy.app.binary_path), "5.3", "datafiles", "studiolights", "world", "interior.exr"))
mpw = wn.new("ShaderNodeMapping")
mpw.inputs["Rotation"].default_value = (0, 0, math.radians(200))
tcw = wn.new("ShaderNodeTexCoord")
world.node_tree.links.new(tcw.outputs["Generated"], mpw.inputs["Vector"])
world.node_tree.links.new(mpw.outputs["Vector"], env.inputs["Vector"])
bgn = wn["Background"]
bgn.inputs["Strength"].default_value = 0.08
world.node_tree.links.new(env.outputs["Color"], bgn.inputs["Color"])


# ---------------------------------------------------------------- lights
def area(name, loc, size, power, color=(1, 0.92, 0.82), target=(0, 0, 0.0), sy=None, glossy=True):
    ld = bpy.data.lights.new(name, "AREA")
    ld.energy = power
    ld.color = color
    if sy:
        ld.shape = "RECTANGLE"
        ld.size = size
        ld.size_y = sy
    else:
        ld.size = size
    ob = link(bpy.data.objects.new(name, ld))
    ob.location = loc
    d = Vector(target) - Vector(loc)
    ob.rotation_euler = d.to_track_quat("-Z", "Y").to_euler()
    ob.visible_glossy = glossy
    return ob


area("Key", (-0.75, -1.0, 0.85), 0.9, 28)
area("Fill", (1.1, -1.1, 0.15), 1.2, 7, color=(0.95, 0.95, 1.0))
area("Strip", (0.0, -1.35, 0.17), 1.4, 0.35, sy=0.16, target=(0, 0, 0.06))
area("Rim", (0.2, 0.6, 0.9), 0.8, 14, target=(0, 0.1, 0.1))
# soft warm pool of light on the backdrop, off to the upper left
_sl = bpy.data.lights.new("WallPool", "SPOT")
_sl.energy = 150
_sl.color = (1.0, 0.86, 0.68)
_sl.spot_size = math.radians(55)
_sl.spot_blend = 1.0
_sl.shadow_soft_size = 0.3
_so = link(bpy.data.objects.new("WallPool", _sl))
_so.location = (0.3, 0.2, 1.2)
_so.rotation_euler = (Vector((-0.35, 0.9, 0.35)) - Vector(_so.location)).to_track_quat("-Z", "Y").to_euler()
if VARIANT == "playing":
    # warm spill from the dial
    ld = bpy.data.lights.new("DialSpill", "AREA")
    ld.shape = "RECTANGLE"
    ld.size, ld.size_y = PLATE_W * 0.9, PLATE_H * 0.6
    ld.energy = 1.5
    ld.color = (1.0, 0.5, 0.18)
    sp = link(bpy.data.objects.new("DialSpill", ld))
    sp.location = (0, RECESS - 0.0055, DIAL_CZ)
    sp.rotation_euler = (math.pi / 2, 0, 0)  # faces -Y
    sp.visible_camera = False
    sp.visible_glossy = False

# ---------------------------------------------------------------- camera
rx, ry, fw, ccx, ccz = SIZES[SIZE]
cd = bpy.data.cameras.new("Cam")
cd.lens = 100
cd.sensor_fit = "HORIZONTAL"
cd.sensor_width = 36
dist = cd.lens / cd.sensor_width * fw
cam = link(bpy.data.objects.new("Cam", cd))
cam.location = (ccx, -dist, ccz + 0.02)
cam.rotation_euler = (math.radians(90), 0, 0)
# shift so the framing center stays put while the eye is slightly high
cd.shift_y = -0.02 / fw
scene.camera = cam
cd.dof.use_dof = True
cd.dof.focus_distance = dist
cd.dof.aperture_fstop = float(args.get("fstop", "2.8"))

scene.render.resolution_x = rx
scene.render.resolution_y = ry
scene.render.resolution_percentage = 100
scene.render.engine = "CYCLES"
prefs = bpy.context.preferences.addons["cycles"].preferences
prefs.compute_device_type = "OPTIX"
prefs.get_devices()
for dev in prefs.devices:
    dev.use = dev.type == "OPTIX"
scene.cycles.device = "GPU"
scene.cycles.samples = SAMPLES
scene.cycles.use_adaptive_sampling = True
scene.cycles.use_denoising = True
scene.cycles.denoiser = "OPTIX"
scene.cycles.max_bounces = 12
scene.cycles.transmission_bounces = 12
scene.cycles.glossy_bounces = 6
scene.view_settings.view_transform = "AgX"
try:
    scene.view_settings.look = "AgX - Medium High Contrast"
except Exception:
    pass
scene.view_settings.exposure = 0.0
scene.render.image_settings.file_format = "PNG"
scene.render.image_settings.color_mode = "RGBA" if VARIANT == "needle" else "RGB"
scene.render.film_transparent = VARIANT == "needle"

if VARIANT == "needle":
    keep = {"Needle", "DialPlate", "Key", "Fill", "Strip", "Rim", "Cam"}
    for o in scene.objects:
        if o.name not in keep:
            o.hide_render = True
    dial_plate.is_shadow_catcher = True
else:
    needle.hide_render = True

# ---------------------------------------------------------------- geometry json
dg = bpy.context.evaluated_depsgraph_get()


def px(co):
    v = world_to_camera_view(scene, cam, Vector(co))
    return (v.x * rx, (1 - v.y) * ry)


geom = {
    "size": SIZE,
    "res": [rx, ry],
    "x88_px": px((X88, RECESS, DIAL_CZ))[0],
    "x108_px": px((X108, RECESS, DIAL_CZ))[0],
    "needle_freq": NEEDLE_F,
    "needle_x_px": px((fx(NEEDLE_F), RECESS, DIAL_CZ))[0],
    "needle_top_px": px((fx(NEEDLE_F), RECESS, DIAL_CZ + PLATE_H * 0.43))[1],
    "needle_bot_px": px((fx(NEEDLE_F), RECESS, DIAL_CZ - PLATE_H * 0.43))[1],
    "dial_window_px": [px((-DIAL_RW / 2, 0, DIAL_CZ + DIAL_RH / 2)), px((DIAL_RW / 2, 0, DIAL_CZ - DIAL_RH / 2))],
    "grille_px": [px((GR_X0, 0, GR_Z1)), px((GR_X1, 0, GR_Z0))],
}
os.makedirs(os.path.dirname(OUT), exist_ok=True)
with open(os.path.join(os.path.dirname(OUT), f"geom_{SIZE}.json"), "w") as fh:
    json.dump(geom, fh, indent=1)

if SAVE_BLEND:
    bpy.ops.wm.save_as_mainfile(filepath=SAVE_BLEND)

if args.get("noglass"):
    glass.hide_render = True
if args.get("norender"):
    e = cab.evaluated_get(dg)
    print("CAB eval verts", len(e.data.vertices), "polys", len(e.data.polygons))
    sys.exit(0)
scene.render.filepath = OUT
bpy.ops.render.render(write_still=True)
print("WROTE", OUT)
