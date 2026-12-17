"""Jukebox scene (original 1950s-style design, invented maker "Fairhaven") for the TECHO5-Radio add-on art.

Run headless:
  CUDA_VISIBLE_DEVICES=0 blender -b --factory-startup --python scene.py -- \
      --size show5 --variant idle --samples 256 --out out/raw_show5_idle.png

variants: idle | playing | select (playing light, every title card lit as selected, cropped per card in post.py)
Also writes out/geom_<size>.json with the projected card boxes and the grille (station list) box.
"""
import bpy
import bmesh
import math
import os
import random
import sys
import json
from mathutils import Vector
from bpy_extras.object_utils import world_to_camera_view

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, HERE)
from jb_layout import *  # noqa

TEX = os.path.join(HERE, "tex")
argv = sys.argv[sys.argv.index("--") + 1:] if "--" in sys.argv else []
args = {}
for i in range(0, len(argv), 2):
    args[argv[i].lstrip("-")] = argv[i + 1]
SIZE = args.get("size", "show5")
VARIANT = args.get("variant", "idle")
SAMPLES = int(args.get("samples", "256"))
OUT = args.get("out", os.path.join(HERE, "out", f"raw_{SIZE}_{VARIANT}.png"))
SAVE_BLEND = args.get("blend", "")
PLAY = VARIANT in ("playing", "select")
LV = 1.0 if PLAY else 0.10  # lamp level: idle is dimmer

SIZES = {
    # name: (res_x, res_y, frame_width_m, center_x, center_z)
    "show5": (960, 480, 1.08, 0.0, 0.000),
    "show8": (1280, 800, 1.00, 0.0, -0.020),
    "spot": (480, 480, 0.70, 0.0, -0.045),
}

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
    return m, nt, nt.nodes.get("Principled BSDF")


def setin(node, name, val):
    if name in node.inputs:
        node.inputs[name].default_value = val


def smooth(ob):
    for p in ob.data.polygons:
        p.use_smooth = True
    return ob


def mesh_from(name, verts, faces):
    me = bpy.data.meshes.new(name)
    me.from_pydata(verts, [], faces)
    me.update()
    return link(bpy.data.objects.new(name, me))


def rrect_pts(w, h, r, seg=8, cx=0.0, cz=0.0):
    pts = []
    corners = [(w / 2 - r, h / 2 - r, 0), (-w / 2 + r, h / 2 - r, 90), (-w / 2 + r, -h / 2 + r, 180), (w / 2 - r, -h / 2 + r, 270)]
    for (x, z, a0) in corners:
        for i in range(seg + 1):
            a = math.radians(a0 + 90 * i / seg)
            pts.append((cx + x + r * math.cos(a), cz + z + r * math.sin(a)))
    return pts


def prism(name, pts, y0, y1):
    bm = bmesh.new()
    front = [bm.verts.new((x, y0, z)) for x, z in pts]
    back = [bm.verts.new((x, y1, z)) for x, z in pts]
    bm.faces.new(front)
    bm.faces.new(back[::-1])
    n = len(pts)
    for i in range(n):
        j = (i + 1) % n
        bm.faces.new([front[i], front[j], back[j], back[i]])
    bmesh.ops.recalc_face_normals(bm, faces=bm.faces)
    me = bpy.data.meshes.new(name)
    bm.to_mesh(me)
    bm.free()
    return link(bpy.data.objects.new(name, me))


def bevel(ob, w, seg=3, angle=50):
    b = ob.modifiers.new("Bevel", "BEVEL")
    b.width = w
    b.segments = seg
    b.limit_method = "ANGLE"
    b.angle_limit = math.radians(angle)
    b.harden_normals = True
    return smooth(ob)


def tube(name, pts, y, radius, mat, cyclic=False, res=6):
    cu = bpy.data.curves.new(name, "CURVE")
    cu.dimensions = "3D"
    sp = cu.splines.new("POLY")
    sp.points.add(len(pts) - 1)
    for p, (x, z) in zip(sp.points, pts):
        p.co = (x, y, z, 1)
    sp.use_cyclic_u = cyclic
    cu.bevel_depth = radius
    cu.bevel_resolution = res
    cu.use_fill_caps = True
    ob = link(bpy.data.objects.new(name, cu))
    ob.data.materials.append(mat)
    return ob


def ellipse_pts(a, b, zb, n=64, t0=0.0, t1=math.pi):
    return [(a * math.cos(t0 + (t1 - t0) * i / n), zb + b * math.sin(t0 + (t1 - t0) * i / n)) for i in range(n + 1)]


def plane(name, w, h, loc, rot=(math.pi / 2, 0, 0)):
    me = bpy.data.meshes.new(name)
    hw, hh = w / 2, h / 2
    me.from_pydata([(-hw, -hh, 0), (hw, -hh, 0), (hw, hh, 0), (-hw, hh, 0)], [], [(0, 1, 2, 3)])
    uv = me.uv_layers.new(name="UVMap")
    for li, (u, v) in enumerate([(0, 0), (1, 0), (1, 1), (0, 1)]):
        uv.data[li].uv = (u, v)
    ob = link(bpy.data.objects.new(name, me))
    ob.location = loc
    ob.rotation_euler = rot
    return ob


def cyl(name, r, h, loc, mat, rot=(0, 0, 0), verts=48):
    bpy.ops.mesh.primitive_cylinder_add(radius=r, depth=h, location=loc, rotation=rot, vertices=verts)
    ob = bpy.context.active_object
    ob.name = name
    ob.data.materials.append(mat)
    return smooth(ob)


exec(open(os.path.join(HERE, "realism.py")).read())
exec(open(os.path.join(HERE, "pb_mats.py")).read())


# ---------------------------------------------------------------- jukebox materials
def arch_glass_mat():
    """Fluted colored glass lit from behind: nine segments fanned around the rosette."""
    m, nt, b = node_mat("ArchGlass")
    g = NB(nt)
    sep = g.node("ShaderNodeSeparateXYZ", Vector=g.obj())
    ang = g.N.new("ShaderNodeMath")
    ang.operation = "ARCTAN2"
    g.put(ang.inputs[0], sep.outputs["Y"])  # plane local Y = world Z above ZS
    g.put(ang.inputs[1], sep.outputs["X"])
    fac = g.math("DIVIDE", ang.outputs[0], math.pi, clamp=True)
    ramp = g.N.new("ShaderNodeValToRGB")
    cr = ramp.color_ramp
    cr.interpolation = "CONSTANT"
    cols = [(0.05, 0.25, 1.0), (0.10, 0.85, 0.25), (1.0, 0.55, 0.05), (1.0, 0.05, 0.06), (1.0, 0.78, 0.25),
            (1.0, 0.05, 0.06), (1.0, 0.55, 0.05), (0.10, 0.85, 0.25), (0.05, 0.25, 1.0)]
    cr.elements[0].position = 0.0
    cr.elements[0].color = (*cols[0], 1)
    cr.elements[1].position = 1.0 / 9
    cr.elements[1].color = (*cols[1], 1)
    for k in range(2, 9):
        e = cr.elements.new(k / 9.0)
        e.color = (*cols[k], 1)
    g.L.new(fac, ramp.inputs["Fac"])
    # radial falloff from the lamp behind the rosette, fluting ridges
    a_in, b_in = HALF_W - HOOD, (ZC - ZS) - HOOD
    rx = g.math("DIVIDE", sep.outputs["X"], a_in)
    rz = g.math("DIVIDE", sep.outputs["Y"], b_in)
    r = g.math("SQRT", g.math("ADD", g.math("MULTIPLY", rx, rx), g.math("MULTIPLY", rz, rz)))
    flute = g.math("SINE", g.math("MULTIPLY", ang.outputs[0], 260.0))
    fl = g.mr(flute, -1, 1, 0.72, 1.0)
    falloff = g.mr(r, 0.1, 1.0, 1.5, 0.35)
    # two lamps behind the glass make soft hot spots
    def lamp(lx, lz, w):
        dx = g.math("SUBTRACT", sep.outputs["X"], lx)
        dz = g.math("SUBTRACT", sep.outputs["Y"], lz)
        d2 = g.math("ADD", g.math("MULTIPLY", dx, dx), g.math("MULTIPLY", dz, dz))
        return g.math("EXPONENT", g.math("MULTIPLY", d2, -1.0 / (w * w)))
    hot = g.math("ADD", lamp(-0.17, 0.05, 0.09), lamp(0.17, 0.05, 0.09))
    falloff = g.math("MULTIPLY_ADD", hot, 0.8, falloff)
    unev = g.mr(g.noise(g.obj(), 18.0, 4.0), 0.3, 0.7, 0.85, 1.1)
    strength = g.math("MULTIPLY", g.math("MULTIPLY", fl, falloff), unev)
    strength = g.math("MULTIPLY", strength, 1.1 * LV)
    dark = g.mix(1.0, ramp.outputs["Color"], (0.25, 0.25, 0.25, 1) if PLAY else (0.09, 0.09, 0.09, 1), "MULTIPLY")
    g.L.new(dark, b.inputs["Base Color"])
    g.L.new(ramp.outputs["Color"], b.inputs["Emission Color"])
    g.L.new(strength, b.inputs["Emission Strength"])
    setin(b, "Roughness", 0.35)
    setin(b, "Coat Weight", 1.0)
    g.L.new(g.mr(g.noise(g.obj(), 30.0, 8.0), 0.3, 0.7, 0.03, 0.12), b.inputs["Coat Roughness"])
    bump = g.node("ShaderNodeBump", Strength=0.35, Distance=0.0008)
    g.L.new(flute, bump.inputs["Height"])
    g.L.new(bump.outputs["Normal"], b.inputs["Coat Normal"])
    return m


def liquid_mat(name, c_lo, c_hi, level):
    m, nt, b = node_mat(name)
    g = NB(nt)
    sep = g.node("ShaderNodeSeparateXYZ", Vector=g.N.new("ShaderNodeTexCoord").outputs["Generated"])
    col = g.mix(sep.outputs["Z"], (*c_lo, 1), (*c_hi, 1))
    g.L.new(g.mix(1.0, col, (1, 1, 1, 1) if PLAY else (0.3, 0.3, 0.3, 1), "MULTIPLY"), b.inputs["Base Color"])
    g.L.new(col, b.inputs["Emission Color"])
    flick = g.mr(g.noise(g.obj(), 40.0, 3.0), 0.3, 0.7, 0.8, 1.15)
    g.L.new(g.math("MULTIPLY", flick, level), b.inputs["Emission Strength"])
    setin(b, "Roughness", 0.2)
    return m


def bubble_mat(level):
    m, nt, b = node_mat("Bubble")
    g = NB(nt)
    lw = g.N.new("ShaderNodeLayerWeight")
    lw.inputs["Blend"].default_value = 0.35
    rim = g.math("POWER", lw.outputs["Facing"], 2.0)
    em = g.node("ShaderNodeEmission", Color=(1.0, 0.85, 0.6, 1), Strength=g.math("MULTIPLY", rim, 3.5 * level + 0.3))
    tr = g.N.new("ShaderNodeBsdfTransparent")
    tr.inputs["Color"].default_value = (1.0, 0.75, 0.55, 1)
    mx = g.N.new("ShaderNodeAddShader")
    g.L.new(tr.outputs[0], mx.inputs[0])
    g.L.new(em.outputs[0], mx.inputs[1])
    gl = g.N.new("ShaderNodeBsdfGlossy")
    gl.inputs["Roughness"].default_value = 0.02
    mx2 = g.N.new("ShaderNodeMixShader")
    g.L.new(g.math("MULTIPLY", rim, 0.35), mx2.inputs[0])
    g.L.new(mx.outputs[0], mx2.inputs[1])
    g.L.new(gl.outputs[0], mx2.inputs[2])
    g.L.new(mx2.outputs[0], nt.nodes.get("Material Output").inputs["Surface"])
    return m


def clear_glass(name, smudge=0.06):
    m, nt, b = node_mat(name)
    g = NB(nt)
    setin(b, "Base Color", (1, 1, 1, 1))
    setin(b, "Transmission Weight", 1.0)
    setin(b, "IOR", 1.5)
    sm = g.mr(g.noise(g.obj(), 22.0, 10.0, 0.62), 0.48, 0.78, 0.0, smudge)
    g.L.new(sm, b.inputs["Roughness"])
    return m


def glint_glass(name):
    m, nt, b = node_mat(name)
    g = NB(nt)
    setin(b, "Base Color", (1, 1, 1, 1))
    setin(b, "Transmission Weight", 1.0)
    setin(b, "IOR", 1.5)
    sm = g.mr(g.noise(g.obj(), 22.0, 10.0, 0.62), 0.48, 0.78, 0.0, 1.0)
    g.L.new(g.math("MULTIPLY", sm, 0.08), b.inputs["Roughness"])
    sep = g.node("ShaderNodeSeparateXYZ", Vector=g.obj())
    vv = g.math("MULTIPLY_ADD", sep.outputs["Z"], 1.6, sep.outputs["X"])

    def band(c, w, amp):
        q = g.math("DIVIDE", g.math("SUBTRACT", vv, c), w)
        return g.math("MULTIPLY", g.math("EXPONENT", g.math("MULTIPLY", g.math("MULTIPLY", q, q), -1.0)), amp)

    gl = g.math("ADD", band(-0.30, 0.035, 1.0), band(-0.24, 0.010, 0.6))
    gl = g.math("ADD", gl, band(0.20, 0.05, 0.45))
    st = g.math("MULTIPLY", g.math("MULTIPLY", gl, g.math("MULTIPLY_ADD", sm, 1.2, 0.6)), 0.06)
    em = g.node("ShaderNodeEmission", Color=(0.9, 0.88, 0.85, 1), Strength=st)
    add = g.N.new("ShaderNodeAddShader")
    g.L.new(b.outputs[0], add.inputs[0])
    g.L.new(em.outputs[0], add.inputs[1])
    g.L.new(add.outputs[0], nt.nodes.get("Material Output").inputs["Surface"])
    return m


def rack_mat(card_lv, ring_lv):
    m, nt, b = node_mat("TitleRack")
    g = NB(nt)
    uv = g.N.new("ShaderNodeTexCoord").outputs["UV"]
    col = g.N.new("ShaderNodeTexImage")
    col.image = bpy.data.images.load(os.path.join(TEX, "rack_col.png"))
    col.interpolation = "Cubic"
    g.L.new(uv, col.inputs["Vector"])
    mk = g.N.new("ShaderNodeTexImage")
    mk.image = bpy.data.images.load(os.path.join(TEX, "rack_mask.png"))
    mk.image.colorspace_settings.name = "Non-Color"
    g.L.new(uv, mk.inputs["Vector"])
    ms = g.node("ShaderNodeSeparateColor", Color=mk.outputs["Color"])
    g.L.new(col.outputs["Color"], b.inputs["Base Color"])
    setin(b, "Roughness", 0.75)
    warm = g.mix(1.0, col.outputs["Color"], (1.0, 0.82, 0.55, 1), "MULTIPLY")
    ring = g.math("MULTIPLY", ms.outputs["Green"], 1.0, clamp=True)
    ecol = g.mix(ring, warm, (1.0, 0.12, 0.03, 1))
    g.L.new(ecol, b.inputs["Emission Color"])
    s = g.math("ADD", g.math("MULTIPLY", ms.outputs["Red"], card_lv), g.math("MULTIPLY", ring, ring_lv))
    g.L.new(s, b.inputs["Emission Strength"])
    return m


def diner_wall_mat():
    """Out-of-focus diner wall: cream upper, a red band with chrome edges, mint tile wainscot low."""
    m, nt, b = node_mat("DinerWall")
    g = NB(nt)
    sep = g.node("ShaderNodeSeparateXYZ", Vector=g.obj())
    z = sep.outputs["Y"]  # plane local Y = world Z
    cream = g.mix(g.mr(g.noise(g.obj(), 3.0, 3.0), 0.3, 0.7, 0.0, 1.0), (0.42, 0.33, 0.22, 1), (0.50, 0.40, 0.27, 1))
    band = g.math("MULTIPLY", g.mr(z, 0.40, 0.405, 0.0, 1.0), g.mr(z, 0.50, 0.505, 1.0, 0.0), clamp=True)
    col = g.mix(band, cream, (0.38, 0.03, 0.03, 1))
    low = g.mr(z, -0.10, -0.095, 1.0, 0.0)
    # tiles
    sx = g.math("FRACT", g.math("DIVIDE", sep.outputs["X"], 0.15))
    sz = g.math("FRACT", g.math("DIVIDE", z, 0.15))
    grout = g.math("MAXIMUM", g.mr(sx, 0.0, 0.04, 1.0, 0.0), g.mr(sz, 0.0, 0.04, 1.0, 0.0))
    tile = g.mix(grout, (0.18, 0.36, 0.32, 1), (0.30, 0.30, 0.27, 1))
    col = g.mix(low, col, tile)
    g.L.new(col, b.inputs["Base Color"])
    g.L.new(g.math("ADD", 0.55, g.math("MULTIPLY", low, -0.35)), b.inputs["Roughness"])
    return m


MAT = dict(
    ruby=body_mat((0.17, 0.006, 0.012)),
    mahog=walnut_mat("Mahogany", tint=(0.62, 0.30, 0.22), wear_amt=0.8, dust_amt=0.6, scale=1.2),
    chrome=chrome_mat(),
    chrome_satin=chrome_mat("ChromeSatin", 0.14),
    arch=arch_glass_mat(),
    glass=glint_glass("WindowGlass"),
    tube_glass=clear_glass("TubeGlass", 0.03),
    liqL=liquid_mat("LiquidL", (1.0, 0.22, 0.01), (0.85, 0.02, 0.03), 1.0 * LV),
    liqR=liquid_mat("LiquidR", (1.0, 0.22, 0.01), (0.85, 0.02, 0.03), 1.0 * LV),
    bubble=bubble_mat(LV),
    rack=rack_mat(0.9 * LV if VARIANT != "select" else 2.6, 10.0 if VARIANT == "select" else 0.0),
    wall=diner_wall_mat(),
    ivory=ivory_mat(),
)


def simple(name, col, rough=0.5, metal=0.0, **kw):
    m, nt, b = node_mat(name)
    setin(b, "Base Color", (*col, 1))
    setin(b, "Roughness", rough)
    setin(b, "Metallic", metal)
    for k, v in kw.items():
        setin(b, k.replace("_", " "), v)
    return m


MAT["recess"] = simple("Recess", (0.010, 0.008, 0.008), 0.6)
MAT["chrome_text"] = chrome_mat("ChromeText", 0.10)

# ---------------------------------------------------------------- cabinet
BOT = -0.80
body = prism("Body", [(-HALF_W, BOT), (HALF_W, BOT), (HALF_W, ZS), (-HALF_W, ZS)], 0.004, 0.55)
bevel(body, 0.006, 4, 60)
body.data.materials.append(MAT["mahog"])
# ruby lacquered front panel between the pilasters
front = prism("FrontPanel", [(-PIL_X + 0.004, BOT), (PIL_X - 0.004, BOT), (PIL_X - 0.004, ZS - 0.004), (-PIL_X + 0.004, ZS - 0.004)], -0.012, 0.003)
for _nm, (x0, x1, z0, z1) in (("CutWin", (WIN_X0, WIN_X1, WIN_Z0, WIN_Z1)), ("CutGr", (GR_X0, GR_X1, GR_Z0, GR_Z1))):
    _c = prism(_nm, rrect_pts(x1 - x0 + 0.004, z1 - z0 + 0.004, 0.008, 6, (x0 + x1) / 2, (z0 + z1) / 2), -0.05, 0.0034)
    _c.hide_render = _c.hide_viewport = True
    _b = front.modifiers.new(_nm, "BOOLEAN")
    _b.operation = "DIFFERENCE"
    _b.object = _c
bevel(front, 0.004, 4, 50)
front.data.materials.append(MAT["ruby"])

# arch hood: mahogany band between the outer and inner half-ellipses
a_o, b_o = HALF_W, ZC - ZS
a_i, b_i = HALF_W - HOOD, b_o - HOOD
N_A = 72
outer = ellipse_pts(a_o, b_o, ZS, N_A)
inner = ellipse_pts(a_i, b_i, ZS, N_A)
verts, faces = [], []
for yv in (-0.030, 0.55):
    for (x, z) in outer:
        verts.append((x, yv, z))
    for (x, z) in inner:
        verts.append((x, yv, z))
n = N_A + 1
OF, IF, OB, IB = 0, n, 2 * n, 3 * n
for i in range(N_A):
    faces.append((OF + i, OF + i + 1, IF + i + 1, IF + i))  # front
    faces.append((OB + i, IB + i, IB + i + 1, OB + i + 1))  # back
    faces.append((OF + i, OB + i, OB + i + 1, OF + i + 1))  # outer
    faces.append((IF + i, IF + i + 1, IB + i + 1, IB + i))  # inner
faces.append((OF, IF, IB, OB))
faces.append((OF + N_A, OB + N_A, IB + N_A, IF + N_A))
hood = mesh_from("Hood", verts, faces)
bm_ = bmesh.new()
bm_.from_mesh(hood.data)
bmesh.ops.recalc_face_normals(bm_, faces=bm_.faces)
bm_.to_mesh(hood.data)
bm_.free()
bevel(hood, 0.006, 4, 40)
hood.data.materials.append(MAT["mahog"])
tube("HoodChromeOuter", outer, -0.031, 0.0045, MAT["chrome"])
tube("HoodChromeInner", inner, -0.031, 0.0040, MAT["chrome"])

# arch glass (fan), set back inside the hood
g_pts = ellipse_pts(a_i, b_i, 0.0, N_A)
gverts = [(0.0, 0.0, 0.0)] + [(x, z, 0.0) for x, z in g_pts]
gfaces = [(0, i + 1, i + 2) for i in range(N_A)]
archg = mesh_from("ArchGlass", gverts, gfaces)
archg.location = (0, 0.004, ZS)
archg.rotation_euler = (math.pi / 2, 0, 0)
archg.data.materials.append(MAT["arch"])
# chrome ribs between the nine segments, a concentric chrome arc and the rosette
ROS = 0.055
for k in range(1, 9):
    t = math.pi * k / 9
    c, s = math.cos(t), math.sin(t)
    rmax = 1.0 / math.sqrt((c / a_i) ** 2 + (s / b_i) ** 2)
    tube(f"Rib{k}", [(ROS * c, ZS + ROS * s), (rmax * c, ZS + rmax * s)], -0.004, 0.0024, MAT["chrome"])
tube("ArchMid", ellipse_pts(a_i * 0.58, b_i * 0.58, ZS, 48), -0.005, 0.0026, MAT["chrome"])
ros = prism("Rosette", [(ROS * math.cos(math.pi * i / 40), ZS + ROS * math.sin(math.pi * i / 40)) for i in range(41)], -0.014, 0.004)
bevel(ros, 0.006, 5, 30)
ros.data.materials.append(MAT["chrome_satin"])
tube("ArchSill", [(-HALF_W - 0.004, ZS), (HALF_W + 0.004, ZS)], -0.020, 0.0085, MAT["chrome"])

# maker name in chrome script under the sill
LATO = "/usr/share/fonts/truetype/lato/"


def text(name, s, size, x, z, font, mat, extrude=0.0008, y=-0.012):
    cu = bpy.data.curves.new(name, "FONT")
    cu.body = s
    cu.font = bpy.data.fonts.load(font)
    cu.size = size
    cu.align_x = "CENTER"
    cu.align_y = "CENTER"
    cu.extrude = extrude
    cu.bevel_depth = 0.0003
    cu.bevel_resolution = 3
    ob = link(bpy.data.objects.new(name, cu))
    ob.location = (x, y - extrude, z)
    ob.rotation_euler = (math.pi / 2, 0, 0)
    ob.data.materials.append(mat)
    return ob


text("Maker", "Fairhaven", 0.030, -0.192, 0.023, LATO + "Lato-BlackItalic.ttf", MAT["chrome_text"])
text("Model", "M E L O D Y   1 0 0", 0.0105, 0.162, 0.023, LATO + "Lato-Bold.ttf", MAT["chrome_text"], extrude=0.0004)
# small chrome lozenge between them
tube("Lozenge", rrect_pts(0.05, 0.010, 0.005, 6, -0.01, 0.023), -0.013, 0.0018, MAT["chrome"], cyclic=True)

# bubble tubes on the pilasters
random.seed(11)
for side, liq in ((-1, MAT["liqL"]), (1, MAT["liqR"])):
    x = side * TUBE_X
    t_top = ZS - 0.016
    h = t_top - BOT
    # chrome channel the tube sits in
    ch = prism(f"Channel{side}", rrect_pts(0.050, h, 0.006, 4, x, BOT + h / 2), -0.003, 0.010)
    bevel(ch, 0.002, 3)
    ch.data.materials.append(MAT["chrome_satin"])
    back = plane(f"ChannelBack{side}", 0.040, h, (x, -0.0035, BOT + h / 2))
    back.data.materials.append(MAT["recess"])
    yc = -0.026
    cyl(f"Tube{side}", TUBE_R, h, (x, yc, BOT + h / 2), MAT["tube_glass"])
    lr = TUBE_R * 0.78
    cyl(f"Liquid{side}", lr, h, (x, yc, BOT + h / 2), liq)
    cyl(f"CapTop{side}", TUBE_R + 0.004, 0.020, (x, yc, t_top - 0.004), MAT["chrome"])
    for _ in range(40):
        bz = random.uniform(-0.40, t_top - 0.02)
        br = random.uniform(0.0016, 0.0042)
        ang = random.uniform(-1.0, 1.0)
        bx = x + math.sin(ang) * lr * 0.85
        by = yc - math.cos(ang) * lr * 0.85
        bpy.ops.mesh.primitive_uv_sphere_add(radius=br, location=(bx, by, bz), segments=16, ring_count=8)
        s = bpy.context.active_object
        s.data.materials.append(MAT["bubble"])
        smooth(s)

# title-strip window
ww, wh = WIN_X1 - WIN_X0, WIN_Z1 - WIN_Z0
wcx, wcz = (WIN_X0 + WIN_X1) / 2, (WIN_Z0 + WIN_Z1) / 2
rack = plane("Rack", ww, wh, (wcx, 0.0035, wcz))
rack.data.materials.append(MAT["rack"])
wglass = prism("WinGlass", rrect_pts(ww + 0.006, wh + 0.006, 0.008, 6, wcx, wcz), -0.016, -0.013)
wglass.data.materials.append(MAT["glass"])
frame = prism("WinFrame", rrect_pts(ww + 0.030, wh + 0.030, 0.014, 6, wcx, wcz), -0.020, -0.011)
hole = prism("WinHole", rrect_pts(ww + 0.002, wh + 0.002, 0.008, 6, wcx, wcz), -0.05, 0.05)
hole.hide_render = hole.hide_viewport = True
bo = frame.modifiers.new("Hole", "BOOLEAN")
bo.object = hole
bevel(frame, 0.0025, 3)
frame.data.materials.append(MAT["chrome"])
# well walls between the frame and the rack (so the cards sit in a box)
well = prism("WinWell", rrect_pts(ww + 0.004, wh + 0.004, 0.008, 6, wcx, wcz), -0.012, 0.0045)
whole = prism("WinWellHole", rrect_pts(ww, wh, 0.007, 6, wcx, wcz), -0.05, 0.05)
whole.hide_render = whole.hide_viewport = True
bo2 = well.modifiers.new("Hole", "BOOLEAN")
bo2.object = whole
well.data.materials.append(MAT["recess"])

# speaker grille (station list area): dark oxblood cloth, three chrome bars making four bands
gw, gh = GR_X1 - GR_X0, GR_Z1 - GR_Z0
gcx, gcz = (GR_X0 + GR_X1) / 2, (GR_Z0 + GR_Z1) / 2


def grille_cloth():
    m, nt, b = node_mat("GrilleCloth")
    g = NB(nt)
    uv = g.N.new("ShaderNodeTexCoord").outputs["UV"]
    tile = 0.30
    vec = g.mapping(uv, scale=(gw / tile, gh / tile, 1))
    diff = g.img("hessian_380_diff_2k.jpg", vec)
    nrm = g.img("hessian_380_nor_gl_2k.jpg", vec, noncolor=True)
    gam = g.node("ShaderNodeGamma", Color=diff.outputs["Color"], Gamma=1.3)
    col = g.mix(1.0, gam.outputs[0], (0.16, 0.035, 0.03, 1), "MULTIPLY")
    cav = g.mr(g.ao(0.012, local=False), 0.4, 0.95, 0.6, 0.0)
    col = g.mix(cav, col, (0.02, 0.012, 0.01, 1))
    g.L.new(col, b.inputs["Base Color"])
    setin(b, "Roughness", 0.9)
    setin(b, "Sheen Weight", 0.4)
    setin(b, "Sheen Tint", (1.0, 0.6, 0.5, 1))
    nm = g.node("ShaderNodeNormalMap", Strength=1.0, Color=nrm.outputs["Color"])
    g.L.new(nm.outputs["Normal"], b.inputs["Normal"])
    return m


cloth = plane("GrilleCloth", gw, gh, (gcx, 0.0035, gcz))
cloth.data.materials.append(grille_cloth())
gframe = prism("GrFrame", rrect_pts(gw + 0.030, gh + 0.030, 0.014, 6, gcx, gcz), -0.020, -0.011)
ghole = prism("GrHole", rrect_pts(gw + 0.002, gh + 0.002, 0.008, 6, gcx, gcz), -0.05, 0.05)
ghole.hide_render = ghole.hide_viewport = True
bo = gframe.modifiers.new("Hole", "BOOLEAN")
bo.object = ghole
bevel(gframe, 0.0025, 3)
gframe.data.materials.append(MAT["chrome"])
gwell = prism("GrWell", rrect_pts(gw + 0.004, gh + 0.004, 0.008, 6, gcx, gcz), -0.012, 0.0035)
gwh = prism("GrWellHole", rrect_pts(gw, gh, 0.007, 6, gcx, gcz), -0.05, 0.05)
gwh.hide_render = gwh.hide_viewport = True
bo3 = gwell.modifiers.new("Hole", "BOOLEAN")
bo3.object = gwh
gwell.data.materials.append(MAT["recess"])
for k in (1, 2, 3):
    zb = GR_Z1 - gh * k / 4
    tube(f"GrBar{k}", [(GR_X0 + 0.002, zb), (GR_X1 - 0.002, zb)], -0.004, 0.0030, MAT["chrome"])

# lower trim and a row of selector buttons (seen on Show 8)
LOW = -0.278
tube("LowTrim", [(-PIL_X, LOW), (PIL_X, LOW)], -0.016, 0.0055, MAT["chrome"])
for k in range(10):
    bx = -0.27 + k * 0.06
    ring = cyl(f"BtnRing{k}", 0.0135, 0.010, (bx, -0.016, LOW - 0.036), MAT["chrome"], rot=(math.pi / 2, 0, 0))
    bev = ring.modifiers.new("b", "BEVEL")
    bev.width = 0.002
    bev.segments = 3
    cap = cyl(f"Btn{k}", 0.0105, 0.012, (bx, -0.020, LOW - 0.036), MAT["ivory"], rot=(math.pi / 2, 0, 0))
    bev = cap.modifiers.new("b", "BEVEL")
    bev.width = 0.003
    bev.segments = 4
for k in range(10):
    bx = -0.27 + k * 0.06
    text(f"BtnN{k}", str((k + 1) % 10), 0.0085, bx, LOW - 0.060, LATO + "Lato-Bold.ttf", MAT["chrome_satin"], extrude=0.0002, y=-0.012)

# ---------------------------------------------------------------- the diner around it
wall = plane("Wall", 10, 5, (0, 4.0, 0.2))
wall.data.materials.append(MAT["wall"])
floor_m = simple("Floor", (0.05, 0.05, 0.05), 0.35)
floor = plane("Floor", 10, 10, (0, 0, BOT + 0.001), rot=(0, 0, 0))
floor.data.materials.append(floor_m)


def emis(name, col, s):
    m, nt, b = node_mat(name)
    setin(b, "Base Color", (0, 0, 0, 1))
    setin(b, "Emission Color", (*col, 1))
    setin(b, "Emission Strength", s)
    return m


# pendant lamps over the counter (right, far behind) and a neon tube on the wall
for i, (lx, lz) in enumerate(((0.78, 0.44), (1.25, 0.46), (1.9, 0.47))):
    bpy.ops.mesh.primitive_uv_sphere_add(radius=0.05, location=(lx * 1.25, 3.4, lz * 1.25))
    s = bpy.context.active_object
    s.data.materials.append(emis(f"Pendant{i}", (1.0, 0.66, 0.34), 2.2))
    smooth(s)
neon = tube("Neon", [(0.75, 0.40), (2.1, 0.40)], 3.95, 0.012, emis("NeonM", (0.10, 0.85, 0.80), 6.0))
neon2 = tube("Neon2", [(-2.5, 0.20), (-1.25, 0.20)], 3.95, 0.012, emis("NeonM2", (1.0, 0.15, 0.35), 3.0))
# counter top far right (chrome edge catches light)
ctr = prism("Counter", [(0.55, -0.12), (3.5, -0.12), (3.5, -0.05), (0.55, -0.05)], 1.6, 2.4)
ctr.data.materials.append(simple("CounterTop", (0.55, 0.50, 0.42), 0.3))
tube("CounterEdge", [(0.55, -0.085), (3.5, -0.085)], 1.595, 0.035, MAT["chrome"])
# room behind the camera and the ceiling, for something warm in the chrome
room = plane("RoomBack", 8, 4, (0, -5.0, 0.6))
room.data.materials.append(emis("RoomBackM", (0.30, 0.18, 0.10), 0.35))
room.rotation_euler = (math.pi / 2, 0, 0)
ceil = plane("Ceiling", 8, 10, (0, -1.0, 1.7), rot=(math.pi, 0, 0))
ceil.data.materials.append(simple("CeilM", (0.30, 0.27, 0.22), 0.8))
for i, cx in enumerate((-0.6, 0.6)):
    st = plane(f"CeilStrip{i}", 0.12, 2.2, (cx, -1.6, 1.69), rot=(math.pi, 0, 0))
    st.data.materials.append(emis(f"Strip{i}", (1.0, 0.85, 0.65), 6.0))

world = bpy.data.worlds.new("W")
scene.world = world
world.use_nodes = True
wn = world.node_tree.nodes
env = wn.new("ShaderNodeTexEnvironment")
env.image = bpy.data.images.load(os.path.join(os.path.dirname(bpy.app.binary_path), "5.3", "datafiles", "studiolights", "world", "interior.exr"))
world.node_tree.links.new(env.outputs["Color"], wn["Background"].inputs["Color"])
wn["Background"].inputs["Strength"].default_value = 0.05
if hasattr(world, "visible_glossy"):
    world.visible_glossy = False


# ---------------------------------------------------------------- lights
def area(name, loc, size, power, color=(1, 0.88, 0.74), target=(0, 0, 0.0), sy=None, glossy=True):
    ld = bpy.data.lights.new(name, "AREA")
    ld.energy = power
    ld.color = color
    if sy:
        ld.shape = "RECTANGLE"
        ld.size, ld.size_y = size, sy
    else:
        ld.size = size
    ob = link(bpy.data.objects.new(name, ld))
    ob.location = loc
    ob.rotation_euler = (Vector(target) - Vector(loc)).to_track_quat("-Z", "Y").to_euler()
    ob.visible_glossy = glossy
    return ob


area("Key", (-1.1, -1.6, 1.3), 2.0, 60)
area("Fill", (1.4, -1.5, 0.2), 1.4, 12, color=(0.9, 0.92, 1.0)).visible_glossy = False
area("Rim", (0.4, 0.9, 1.2), 0.8, 18, target=(0, 0.1, 0.1))
_sl = bpy.data.lights.new("WallPool", "SPOT")
_sl.energy = 260
_sl.color = (1.0, 0.80, 0.58)
_sl.spot_size = math.radians(60)
_sl.spot_blend = 1.0
_sl.shadow_soft_size = 0.4
_so = link(bpy.data.objects.new("WallPool", _sl))
_so.location = (0.2, 1.4, 1.5)
_so.rotation_euler = (Vector((0.0, 4.0, 0.3)) - Vector(_so.location)).to_track_quat("-Z", "Y").to_euler()
# colored spill from the lit arch and the bubble tubes onto the cabinet and surroundings
sp = area("ArchSpill", (0, -0.05, ZS + 0.07), 0.6, 4.0 * LV, color=(1.0, 0.55, 0.25), target=(0, -1.0, ZS - 0.2), sy=0.12)
sp.visible_camera = False
sp.visible_glossy = False
for side in (-1, 1):
    tl = area(f"TubeSpill{side}", (side * TUBE_X, -0.06, -0.2), 0.04, 1.5 * LV, color=(1.0, 0.35, 0.1), target=(side * TUBE_X, -1.0, -0.2), sy=0.5)
    tl.visible_camera = False
    tl.visible_glossy = False

# ---------------------------------------------------------------- camera
rx, ry, fw, ccx, ccz = SIZES[SIZE]
cd = bpy.data.cameras.new("Cam")
cd.lens = 100
cd.sensor_fit = "HORIZONTAL"
cd.sensor_width = 36
dist = cd.lens / cd.sensor_width * fw
cam = link(bpy.data.objects.new("Cam", cd))
cam.location = (ccx, -dist, ccz + 0.04)
cam.rotation_euler = (math.radians(90), 0, 0)
cd.shift_y = -0.04 / fw
scene.camera = cam
cd.dof.use_dof = True
cd.dof.focus_distance = dist - 0.015
cd.dof.aperture_fstop = float(args.get("fstop", "2.0"))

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
scene.cycles.transparent_max_bounces = 16
scene.cycles.glossy_bounces = 6
scene.view_settings.view_transform = "AgX"
try:
    scene.view_settings.look = "AgX - Medium High Contrast"
except Exception:
    pass
scene.view_settings.exposure = float(args.get("exposure", "0.0"))
scene.render.image_settings.file_format = "PNG"
scene.render.image_settings.color_mode = "RGB"

# ---------------------------------------------------------------- geometry json
bpy.context.view_layer.update()


def px(co):
    v = world_to_camera_view(scene, cam, Vector(co))
    return [round(v.x * rx, 1), round((1 - v.y) * ry, 1)]


cards = []
for lab, cx, cz in card_centers():
    m = 0.0035  # include the selection ring around the card
    cards.append({"label": lab, "box_px": px((cx - CARD_W / 2 - m, 0, cz + CARD_H / 2 + m)) + px((cx + CARD_W / 2 + m, 0, cz - CARD_H / 2 - m))})
geom = {
    "size": SIZE,
    "res": [rx, ry],
    "cards": cards,
    "grille_px": px((GR_X0, -0.004, GR_Z1)) + px((GR_X1, -0.004, GR_Z0)),
    "window_px": px((WIN_X0, -0.004, WIN_Z1)) + px((WIN_X1, -0.004, WIN_Z0)),
    "arch_crown_px": px((0, -0.03, ZC)),
    "tubes_x_px": [px((-TUBE_X, -0.026, 0))[0], px((TUBE_X, -0.026, 0))[0]],
}
os.makedirs(os.path.dirname(OUT), exist_ok=True)
with open(os.path.join(os.path.dirname(OUT), f"geom_{SIZE}.json"), "w") as fh:
    json.dump(geom, fh, indent=1)

if SAVE_BLEND:
    bpy.ops.wm.save_as_mainfile(filepath=SAVE_BLEND)
if args.get("norender"):
    sys.exit(0)
scene.render.filepath = OUT
bpy.ops.render.render(write_still=True)
print("WROTE", OUT)
