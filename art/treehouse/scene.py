"""Treehouse scene: a painted wooden toy radio on a treehouse window shelf, a felt owl on top, a squirrel
peeking beside it, leaves outside, bunting, a chalkboard for the station list. Original design.

Run headless:
  CUDA_VISIBLE_DEVICES=0 blender -b --factory-startup --python scene.py -- \
      --size show5 --variant idle --samples 256 --out out/raw_show5_idle.png

variants: idle | playing (dial glows, music notes float) | needle (transparent needle sprite at 88.0 MHz)
Also writes out/geom_<size>.json (dial scale and needle pixels, chalkboard box).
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
from th_layout import *  # noqa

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
SAVE_BLEND = args.get("blend", "")
PLAY = VARIANT == "playing"

SIZES = {
    # name: (res_x, res_y, frame_width_m, center_x, center_z)
    "show5": (960, 480, 1.08, 0.0, 0.000),
    "show8": (1280, 800, 1.00, 0.0, 0.000),
    "spot": (480, 480, 0.70, -0.165, -0.030),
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


def rrect_pts(w, h, r, seg=8, cx=0.0, cz=0.0):
    pts = []
    for (x, z, a0) in [(w / 2 - r, h / 2 - r, 0), (-w / 2 + r, h / 2 - r, 90), (-w / 2 + r, -h / 2 + r, 180), (w / 2 - r, -h / 2 + r, 270)]:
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


def box(name, x0, x1, y0, y1, z0, z1, mat, bev=0.0, seg=3):
    ob = prism(name, [(x0, z0), (x1, z0), (x1, z1), (x0, z1)], y0, y1)
    if bev:
        bevel(ob, bev, seg)
    ob.data.materials.append(mat)
    return ob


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


def sphere(name, loc, scale, mat, rot=(0, 0, 0), seg=48):
    bpy.ops.mesh.primitive_uv_sphere_add(radius=1.0, location=loc, segments=seg, ring_count=seg // 2)
    ob = bpy.context.active_object
    ob.name = name
    ob.scale = scale
    ob.rotation_euler = rot
    ob.data.materials.append(mat)
    return smooth(ob)


def cyl(name, r, h, loc, mat, rot=(math.pi / 2, 0, 0), verts=64, bev=0.0):
    bpy.ops.mesh.primitive_cylinder_add(radius=r, depth=h, location=loc, rotation=rot, vertices=verts)
    ob = bpy.context.active_object
    ob.name = name
    ob.data.materials.append(mat)
    if bev:
        bevel(ob, bev, 4, 40)
    return ob


def cone(name, r1, r2, h, loc, rot, mat):
    bpy.ops.mesh.primitive_cone_add(radius1=r1, radius2=r2, depth=h, location=loc, rotation=rot, vertices=32)
    ob = bpy.context.active_object
    ob.name = name
    ob.data.materials.append(mat)
    return smooth(ob)


def curve_tube(name, pts, radius, mat, radii=None, res=8):
    cu = bpy.data.curves.new(name, "CURVE")
    cu.dimensions = "3D"
    sp = cu.splines.new("NURBS")
    sp.points.add(len(pts) - 1)
    for k, (p, c) in enumerate(zip(sp.points, pts)):
        p.co = (*c, 1)
        if radii:
            p.radius = radii[k]
    sp.use_endpoint_u = True
    sp.order_u = 3
    cu.bevel_depth = radius
    cu.bevel_resolution = res
    cu.use_fill_caps = True
    ob = link(bpy.data.objects.new(name, cu))
    ob.data.materials.append(mat)
    return ob


exec(open(os.path.join(HERE, "realism.py")).read())  # NB helper and friends
PHT = os.path.join(TEX, "ph")


# ---------------------------------------------------------------- materials
def painted_wood(name, col, wear=1.0):
    """Toy paint over maple: grain shows faintly through, rubbed to bare wood on edges, satin varnish."""
    m, nt, b = node_mat(name)
    g = NB(nt)
    o = g.obj()
    vec = g.mapping(o, scale=(2.5, 2.5, 2.5))
    wood = g.img("white_maple_veneer_diff_2k.jpg", vec, box=True)
    rgh = g.img("white_maple_veneer_rough_2k.jpg", vec, noncolor=True, box=True)
    tone = g.mr(g.noise(o, 6.0, 3.0), 0.3, 0.7, 0.93, 1.05)
    paint = g.mix(1.0, (*col, 1), g.rgb(tone), "MULTIPLY")
    grain = g.node("ShaderNodeRGBToBW", Color=wood.outputs["Color"])
    paint = g.mix(0.12, paint, g.mix(1.0, paint, wood.outputs["Color"], "MULTIPLY"))
    edge = g.mr(g.ao(0.003, inside=True), 0.80, 0.97, 1.0, 0.0)
    wearm = g.math("MULTIPLY", g.math("MULTIPLY", edge, g.mr(g.noise(o, 70.0, 6.0, 0.7), 0.52, 0.66, 0.0, 1.0), clamp=True), 0.6 * wear, clamp=True)
    col_out = g.mix(wearm, paint, wood.outputs["Color"])
    cav = g.mr(g.ao(0.01, local=False), 0.4, 0.95, 0.5, 0.0)
    col_out = g.mix(g.math("MULTIPLY", cav, 0.5), col_out, (0.20, 0.16, 0.12, 1))
    g.L.new(col_out, b.inputs["Base Color"])
    g.L.new(g.math("ADD", 0.38, g.math("MULTIPLY", wearm, 0.3)), b.inputs["Roughness"])
    setin(b, "Coat Weight", 0.25)
    setin(b, "Coat Roughness", 0.25)
    bump = g.node("ShaderNodeBump", Strength=0.10, Distance=0.0003)
    g.L.new(grain.outputs[0], bump.inputs["Height"])
    g.L.new(bump.outputs["Normal"], b.inputs["Normal"])
    return m


def bare_wood(name, tint=(1, 1, 1), scale=2.5):
    m, nt, b = node_mat(name)
    g = NB(nt)
    vec = g.mapping(g.obj(), scale=(scale, scale, scale))
    wood = g.img("white_maple_veneer_diff_2k.jpg", vec, box=True)
    rgh = g.img("white_maple_veneer_rough_2k.jpg", vec, noncolor=True, box=True)
    g.L.new(g.mix(1.0, wood.outputs["Color"], (*tint, 1), "MULTIPLY"), b.inputs["Base Color"])
    g.L.new(g.mr(rgh.outputs["Color"], 0, 1, 0.4, 0.7), b.inputs["Roughness"])
    return m


def felt(name, col, col2=None, fuzz=1.0):
    """Wool felt: fleece micro-normal, strong sheen, soft color mottling."""
    m, nt, b = node_mat(name)
    g = NB(nt)
    o = g.obj()
    c = (*col, 1)
    if col2:
        c = g.mix(g.mr(g.noise(o, 25.0, 4.0), 0.35, 0.65, 0.0, 1.0), c, (*col2, 1))
    else:
        c = g.mix(1.0, c, g.rgb(g.mr(g.noise(o, 40.0, 4.0), 0.3, 0.7, 0.9, 1.06)), "MULTIPLY")
    g.L.new(c, b.inputs["Base Color"])
    setin(b, "Roughness", 0.95)
    setin(b, "Sheen Weight", 0.35 * fuzz)
    setin(b, "Sheen Roughness", 0.5)
    setin(b, "Sheen Tint", (1.0, 0.9, 0.8, 1))
    setin(b, "Subsurface Weight", 0.08)
    vec = g.mapping(o, scale=(14, 14, 14))
    nrm = g.img("polar_fleece_nor_gl_2k.jpg", vec, noncolor=True, box=True)
    nm = g.node("ShaderNodeNormalMap", Strength=1.3 * fuzz, Color=nrm.outputs["Color"])
    g.L.new(nm.outputs["Normal"], b.inputs["Normal"])
    return m


def simple(name, col, rough=0.5, metal=0.0, **kw):
    m, nt, b = node_mat(name)
    setin(b, "Base Color", (*col, 1))
    setin(b, "Roughness", rough)
    setin(b, "Metallic", metal)
    for k, v in kw.items():
        setin(b, k.replace("_", " "), v)
    return m


def plank_wall():
    m, nt, b = node_mat("PlankWall")
    g = NB(nt)
    sep = g.node("ShaderNodeSeparateXYZ", Vector=g.obj())
    vec = g.node("ShaderNodeCombineXYZ", X=g.math("DIVIDE", sep.outputs["X"], 1.4), Y=g.math("DIVIDE", sep.outputs["Z"], 1.4)).outputs[0]
    diff = g.img("raw_plank_wall_diff_2k.jpg", vec)
    nrm = g.img("raw_plank_wall_nor_gl_2k.jpg", vec, noncolor=True)
    rgh = g.img("raw_plank_wall_rough_2k.jpg", vec, noncolor=True)
    col = g.mix(1.0, diff.outputs["Color"], (0.78, 0.66, 0.54, 1), "MULTIPLY")
    g.L.new(col, b.inputs["Base Color"])
    g.L.new(g.mr(rgh.outputs["Color"], 0, 1, 0.6, 0.95), b.inputs["Roughness"])
    nm = g.node("ShaderNodeNormalMap", Strength=1.0, Color=nrm.outputs["Color"])
    g.L.new(nm.outputs["Normal"], b.inputs["Normal"])
    return m


def trim_wood(name="Trim", tint=(0.62, 0.48, 0.34)):
    m, nt, b = node_mat(name)
    g = NB(nt)
    vec = g.mapping(g.obj(), loc=(0.3, 0.1, 0.0), scale=(0.7, 0.7, 0.7))
    diff = g.img("raw_plank_wall_diff_2k.jpg", vec, box=True)
    nrm = g.img("raw_plank_wall_nor_gl_2k.jpg", vec, noncolor=True, box=True)
    g.L.new(g.mix(1.0, diff.outputs["Color"], (*tint, 1), "MULTIPLY"), b.inputs["Base Color"])
    setin(b, "Roughness", 0.7)
    nm = g.node("ShaderNodeNormalMap", Strength=0.8, Color=nrm.outputs["Color"])
    g.L.new(nm.outputs["Normal"], b.inputs["Normal"])
    edge = g.mr(g.ao(0.004, inside=True), 0.6, 0.95, 1.0, 0.0)
    return m


def bark():
    m, nt, b = node_mat("Bark")
    g = NB(nt)
    vec = g.mapping(g.obj(), scale=(4, 4, 4))
    diff = g.img("bark_brown_02_diff_2k.jpg", vec, box=True)
    nrm = g.img("bark_brown_02_nor_gl_2k.jpg", vec, noncolor=True, box=True)
    g.L.new(diff.outputs["Color"], b.inputs["Base Color"])
    setin(b, "Roughness", 0.9)
    nm = g.node("ShaderNodeNormalMap", Strength=1.5, Color=nrm.outputs["Color"])
    g.L.new(nm.outputs["Normal"], b.inputs["Normal"])
    return m


def leaf_mat():
    m, nt, b = node_mat("Leaf")
    g = NB(nt)
    oi = g.N.new("ShaderNodeObjectInfo")
    c = g.mix(oi.outputs["Random"], (0.10, 0.30, 0.04, 1), (0.30, 0.45, 0.06, 1))
    g.L.new(c, b.inputs["Base Color"])
    setin(b, "Roughness", 0.45)
    tr = g.N.new("ShaderNodeBsdfTranslucent")
    g.L.new(g.mix(1.0, c, (1.5, 1.6, 0.6, 1), "MULTIPLY"), tr.inputs["Color"])
    mx = g.N.new("ShaderNodeMixShader")
    mx.inputs[0].default_value = 0.45
    g.L.new(b.outputs[0], mx.inputs[1])
    g.L.new(tr.outputs[0], mx.inputs[2])
    g.L.new(mx.outputs[0], nt.nodes["Material Output"].inputs["Surface"])
    return m


def dial_mat(on):
    m, nt, b = node_mat("DialFace")
    g = NB(nt)
    img = g.N.new("ShaderNodeTexImage")
    img.image = bpy.data.images.load(os.path.join(TEX, "dial_face.png"))
    g.L.new(g.mix(1.0, img.outputs["Color"], (1, 1, 1, 1) if on else (0.62, 0.60, 0.58, 1), "MULTIPLY"), b.inputs["Base Color"])
    setin(b, "Roughness", 0.55)
    if on:
        uv = g.node("ShaderNodeSeparateXYZ", Vector=g.N.new("ShaderNodeTexCoord").outputs["UV"])
        dx = g.math("SUBTRACT", uv.outputs["X"], 0.5)
        dy = g.math("SUBTRACT", uv.outputs["Y"], 0.5)
        r2 = g.math("ADD", g.math("MULTIPLY", g.math("MULTIPLY", dx, dx), 1.0), g.math("MULTIPLY", g.math("MULTIPLY", dy, dy), 0.5))
        fall = g.math("EXPONENT", g.math("MULTIPLY", r2, -5.0))
        g.L.new(g.mix(1.0, img.outputs["Color"], (1.0, 0.62, 0.25, 1), "MULTIPLY"), b.inputs["Emission Color"])
        g.L.new(g.math("MULTIPLY", fall, 1.6), b.inputs["Emission Strength"])
    return m


def glossy_black(name="EyeBlack"):
    return simple(name, (0.01, 0.008, 0.006), 0.08, Coat_Weight=1.0, Coat_Roughness=0.02)


def chalk_mat():
    m, nt, b = node_mat("Chalkboard")
    g = NB(nt)
    img = g.N.new("ShaderNodeTexImage")
    img.image = bpy.data.images.load(os.path.join(TEX, "chalk.png"))
    g.L.new(img.outputs["Color"], b.inputs["Base Color"])
    setin(b, "Roughness", 0.85)
    bump = g.node("ShaderNodeBump", Strength=0.15, Distance=0.0003)
    g.L.new(g.noise(g.obj(), 400.0, 6.0), bump.inputs["Height"])
    g.L.new(bump.outputs["Normal"], b.inputs["Normal"])
    return m


def fabric(name, col):
    m, nt, b = node_mat(name)
    g = NB(nt)
    setin(b, "Base Color", (*col, 1))
    setin(b, "Roughness", 0.85)
    setin(b, "Sheen Weight", 0.5)
    tr = g.N.new("ShaderNodeBsdfTranslucent")
    tr.inputs["Color"].default_value = (*col, 1)
    mx = g.N.new("ShaderNodeMixShader")
    mx.inputs[0].default_value = 0.25
    g.L.new(b.outputs[0], mx.inputs[1])
    g.L.new(tr.outputs[0], mx.inputs[2])
    g.L.new(mx.outputs[0], nt.nodes["Material Output"].inputs["Surface"])
    bump = g.node("ShaderNodeBump", Strength=0.2, Distance=0.0002)
    g.L.new(g.noise(g.mapping(g.obj(), scale=(1, 1, 1)), 900.0, 2.0), bump.inputs["Height"])
    g.L.new(bump.outputs["Normal"], b.inputs["Normal"])
    return m


CORAL = (0.52, 0.085, 0.045)
SUN = (0.85, 0.48, 0.05)
TEAL = (0.025, 0.24, 0.21)
SKY = (0.09, 0.27, 0.52)
CREAM = (0.72, 0.58, 0.36)
MAT = dict(
    body=painted_wood("RadioBody", CORAL),
    front=painted_wood("RadioFront", CREAM, 0.6),
    knob1=painted_wood("KnobSun", SUN),
    knob2=painted_wood("KnobTeal", TEAL),
    blue=painted_wood("PaintBlue", SKY),
    bare=bare_wood("BareMaple"),
    dial=dial_mat(PLAY),
    glass=simple("DialGlass", (1, 1, 1), 0.02, Transmission_Weight=1.0, IOR=1.5),
    needle=simple("Needle", (0.75, 0.08, 0.04), 0.4, Coat_Weight=0.4),
    recess=simple("Recess", (0.04, 0.03, 0.02), 0.8),
    wall=plank_wall(),
    trim=trim_wood(),
    shelf=trim_wood("Shelf", (0.70, 0.55, 0.40)),
    bark=bark(),
    leaf=leaf_mat(),
    chalk=chalk_mat(),
    cbframe=trim_wood("ChalkFrame", (0.85, 0.66, 0.46)),
    owl=felt("OwlFelt", (0.20, 0.090, 0.030), (0.27, 0.13, 0.045)),
    owl_belly=felt("OwlBelly", (0.62, 0.46, 0.26)),
    owl_wing=felt("OwlWing", (0.12, 0.055, 0.02)),
    owl_eye=felt("EyeWhite", (0.80, 0.76, 0.66), fuzz=0.4),
    iris=simple("Iris", (0.75, 0.48, 0.08), 0.2, Coat_Weight=1.0, Coat_Roughness=0.02),
    beak=felt("Beak", (0.80, 0.33, 0.03), fuzz=0.6),
    black=glossy_black(),
    sq=felt("SquirrelFelt", (0.40, 0.11, 0.02), (0.50, 0.16, 0.035)),
    sq_cream=felt("SquirrelCream", (0.72, 0.55, 0.34)),
    sq_nose=simple("Nose", (0.20, 0.08, 0.06), 0.25, Coat_Weight=0.8),
    string=simple("String", (0.80, 0.74, 0.62), 0.8),
)

# ---------------------------------------------------------------- room: plank wall with a window, shelf, trim
R = 3.0
me = bpy.data.meshes.new("Wall")
vs = [(-R, 0, -R), (R, 0, -R), (R, 0, R), (-R, 0, R), (WIN_X0, 0, WIN_Z0), (WIN_X1, 0, WIN_Z0), (WIN_X1, 0, WIN_Z1), (WIN_X0, 0, WIN_Z1)]
me.from_pydata(vs, [], [(0, 1, 5, 4), (1, 2, 6, 5), (2, 3, 7, 6), (3, 0, 4, 7)])
wall = link(bpy.data.objects.new("Wall", me))
wall.location = (0, WALL_Y, 0)
wall.data.materials.append(MAT["wall"])
solid = wall.modifiers.new("Thick", "SOLIDIFY")
solid.thickness = 0.04
solid.offset = 1.0
# window trim boards
T = 0.045
box("TrimL", WIN_X0 - T, WIN_X0, WALL_Y - 0.02, WALL_Y + 0.04, WIN_Z0, WIN_Z1 + T, MAT["trim"], 0.003)
box("TrimR", WIN_X1, WIN_X1 + T, WALL_Y - 0.02, WALL_Y + 0.04, WIN_Z0, WIN_Z1 + T, MAT["trim"], 0.003)
box("TrimT", WIN_X0 - T - 0.015, WIN_X1 + T + 0.015, WALL_Y - 0.022, WALL_Y + 0.04, WIN_Z1, WIN_Z1 + T, MAT["trim"], 0.003)
# shelf / sill running the width of the wall
box("Shelf", -1.5, 1.5, -0.12, WALL_Y + 0.04, SHELF_Z - 0.035, SHELF_Z, MAT["shelf"], 0.004)
box("ShelfApron", -1.5, 1.5, -0.125, -0.10, SHELF_Z - 0.09, SHELF_Z - 0.035, MAT["trim"], 0.003)

# ---------------------------------------------------------------- outside: branches and leaves, out of focus
random.seed(4)
curve_tube("Branch1", [(-1.3, 0.9, -0.05), (-0.6, 0.85, 0.02), (-0.2, 0.95, 0.10), (0.4, 1.1, 0.05)], 0.03, MAT["bark"], radii=[1.4, 1.1, 0.8, 0.5])
curve_tube("Branch2", [(-0.9, 1.6, 0.5), (-0.4, 1.5, 0.25), (0.0, 1.6, 0.12), (0.5, 1.8, 0.3)], 0.025, MAT["bark"], radii=[1.3, 1.0, 0.7, 0.4])
curve_tube("Twig", [(-0.35, 0.92, 0.08), (-0.30, 0.80, -0.02), (-0.22, 0.75, -0.08)], 0.008, MAT["bark"], radii=[1, 0.8, 0.5])
lme = bpy.data.meshes.new("LeafMesh")
lv = [(0, 0, 0)]
NL = 14
for i in range(NL + 1):
    t = i / NL
    w = math.sin(math.pi * t) ** 0.8 * 0.022
    lv.append((w, 0, t * 0.07))
for i in range(NL - 1, 0, -1):
    t = i / NL
    w = math.sin(math.pi * t) ** 0.8 * 0.022
    lv.append((-w, 0, t * 0.07))
lme.from_pydata(lv, [], [tuple(range(1, len(lv)))])
lme.materials.append(MAT["leaf"])


def leaf_cluster(cx, cy, cz, n, spread):
    for _ in range(n):
        ob = link(bpy.data.objects.new("Leaf", lme))
        ob.location = (cx + random.gauss(0, spread), cy + random.gauss(0, spread * 0.6), cz + random.gauss(0, spread * 0.7))
        ob.rotation_euler = (random.uniform(-1.2, 1.2), random.uniform(-0.5, 0.5), random.uniform(0, 6.28))
        s = random.uniform(0.8, 1.4)
        ob.scale = (s, s, s)


for (cx, cy, cz, n, sp) in [(-0.55, 0.88, 0.08, 40, 0.09), (-0.15, 0.98, 0.16, 45, 0.10), (0.25, 1.1, 0.10, 35, 0.10),
                            (-0.75, 1.55, 0.45, 50, 0.16), (0.1, 1.7, 0.30, 50, 0.16), (-0.35, 1.5, 0.30, 40, 0.14),
                            (-0.30, 0.78, -0.08, 14, 0.04), (-0.95, 0.9, -0.08, 30, 0.10), (0.02, 0.95, -0.06, 35, 0.07), (-0.05, 1.3, 0.05, 30, 0.12)]:
    leaf_cluster(cx, cy, cz, n, sp)

# ---------------------------------------------------------------- the toy radio
rx0, rx1 = R_CX - R_W / 2, R_CX + R_W / 2
rz1 = R_Z0 + R_H
body = prism("RadioBody", rrect_pts(R_W, R_H, 0.045, 10, R_CX, R_Z0 + R_H / 2), R_Y0, R_Y0 + R_D)
bevel(body, 0.012, 6, 50)
body.data.materials.append(MAT["body"])
# cream front panel (raised), with the dial window and speaker
fp = prism("FrontPanel", rrect_pts(R_W - 0.04, R_H - 0.04, 0.030, 10, R_CX, R_Z0 + R_H / 2), R_Y0 - 0.008, R_Y0 + 0.002)
DW, DH = PLATE_W + 0.016, PLATE_H + 0.016
cut = prism("DialCut", rrect_pts(DW, DH, DH / 2 - 0.001, 12, R_CX, DIAL_CZ), -0.2, R_Y0 + 0.001)
cut.hide_render = cut.hide_viewport = True
bo = fp.modifiers.new("Cut", "BOOLEAN")
bo.object = cut
bevel(fp, 0.004, 4, 40)
fp.data.materials.append(MAT["front"])
# dial: face plate in a dark well, chunky wooden ring, glass
face = plane("DialFace", PLATE_W, PLATE_H, (R_CX, R_Y0 - 0.0005, DIAL_CZ))
face.data.materials.append(MAT["dial"])
ring_pts = rrect_pts(DW + 0.006, DH + 0.006, (DH + 0.006) / 2 - 0.001, 12, R_CX, DIAL_CZ)
cu = bpy.data.curves.new("DialRing", "CURVE")
cu.dimensions = "3D"
sp = cu.splines.new("POLY")
sp.points.add(len(ring_pts) - 1)
for p, (x, z) in zip(sp.points, ring_pts):
    p.co = (x, R_Y0 - 0.009, z, 1)
sp.use_cyclic_u = True
cu.bevel_depth = 0.006
cu.bevel_resolution = 6
ringob = link(bpy.data.objects.new("DialRing", cu))
ringob.data.materials.append(MAT["blue"])
glass = prism("DialGlass", rrect_pts(DW - 0.002, DH - 0.002, DH / 2 - 0.002, 12, R_CX, DIAL_CZ), R_Y0 - 0.0075, R_Y0 - 0.0055)
glass.data.materials.append(MAT["glass"])


def fx(f):
    return X88 + (f - 88.0) / 20.0 * (X108 - X88)


needle = box("Needle", fx(NEEDLE_F) - 0.0016, fx(NEEDLE_F) + 0.0016, R_Y0 - 0.004, R_Y0 - 0.002, DIAL_CZ - PLATE_H * 0.44, DIAL_CZ + PLATE_H * 0.44, MAT["needle"], 0.0007)
# speaker: round blue-painted grille of drilled holes, lower left
SPX, SPZ, SPR = R_CX - 0.080, R_Z0 + 0.075, 0.050
spk = cyl("Speaker", SPR, 0.010, (SPX, R_Y0 - 0.010, SPZ), MAT["blue"], bev=0.003)
for ring_i, (rr, nn) in enumerate(((0.0, 1), (0.015, 7), (0.029, 13), (0.041, 19))):
    for k in range(nn):
        a = 2 * math.pi * k / nn + ring_i * 0.3
        cyl(f"Hole{ring_i}_{k}", 0.0042, 0.004, (SPX + rr * math.cos(a), R_Y0 - 0.0152, SPZ + rr * math.sin(a)), MAT["recess"], verts=20)
# two big knobs, lower right
for k, (kx, mat) in enumerate(((R_CX + 0.040, MAT["knob1"]), (R_CX + 0.112, MAT["knob2"]))):
    kz = R_Z0 + 0.068
    cyl(f"KnobBase{k}", 0.033, 0.012, (kx, R_Y0 - 0.014, kz), MAT["bare"], bev=0.004)
    cyl(f"Knob{k}", 0.026, 0.024, (kx, R_Y0 - 0.030, kz), mat, bev=0.008)
    box(f"KnobMark{k}", kx - 0.003, kx + 0.003, R_Y0 - 0.043, R_Y0 - 0.040, kz + 0.006, kz + 0.022, MAT["front"], 0.001)
# little wooden feet
for fxp in (rx0 + 0.05, rx1 - 0.05):
    cyl(f"Foot{fxp}", 0.014, 0.012, (fxp, R_Y0 + 0.03, R_Z0 + 0.004), MAT["bare"], rot=(0, 0, 0), bev=0.003)
body.location.z += 0.008
fp.location.z += 0.008
for o in list(scene.objects):
    if o.name.startswith(("DialFace", "DialRing", "DialGlass", "Needle", "Speaker", "Hole", "KnobBase", "Knob", "KnobMark")):
        o.location.z += 0.008
DCZ = DIAL_CZ + 0.008
RTOP = rz1 + 0.008

# ---------------------------------------------------------------- the owl (felt toy) on top, right side
OX, OY, OZ = R_CX + 0.085, R_Y0 + 0.055, RTOP
sphere("OwlBody", (OX, OY, OZ + 0.068), (0.060, 0.050, 0.072), MAT["owl"])
sphere("OwlBelly", (OX, OY - 0.030, OZ + 0.055), (0.040, 0.025, 0.048), MAT["owl_belly"])
sphere("OwlHead", (OX, OY - 0.004, OZ + 0.135), (0.056, 0.046, 0.046), MAT["owl"])
for s in (-1, 1):
    sphere(f"OwlWing{s}", (OX + s * 0.054, OY + 0.002, OZ + 0.065), (0.016, 0.036, 0.052), MAT["owl_wing"], rot=(0, s * 0.18, 0))
    cone(f"OwlTuft{s}", 0.014, 0.002, 0.034, (OX + s * 0.036, OY + 0.002, OZ + 0.180), (0, s * 0.45, 0), MAT["owl_wing"])
    ex, ez = OX + s * 0.022, OZ + 0.138
    cyl(f"OwlEyeW{s}", 0.019, 0.008, (ex, OY - 0.045, ez), MAT["owl_eye"], bev=0.003)
    cyl(f"OwlIris{s}", 0.011, 0.004, (ex + s * 0.001, OY - 0.050, ez - 0.001), MAT["iris"], bev=0.0012)
    cyl(f"OwlPupil{s}", 0.0068, 0.004, (ex + s * 0.001, OY - 0.0518, ez - 0.001), MAT["black"], bev=0.0012)
    sphere(f"OwlFoot{s}", (OX + s * 0.016, OY - 0.040, OZ + 0.004), (0.011, 0.012, 0.006), MAT["beak"])
cone("OwlBeak", 0.008, 0.0, 0.018, (OX, OY - 0.050, OZ + 0.122), (math.radians(110), 0, 0), MAT["beak"])

# ---------------------------------------------------------------- the squirrel peeking round the left side
SX, SY, SZ = rx0 - 0.018, R_Y0 + 0.030, R_Z0 + 0.150
sphere("SqHead", (SX, SY, SZ), (0.040, 0.036, 0.036), MAT["sq"])
sphere("SqCheek", (SX + 0.004, SY - 0.026, SZ - 0.012), (0.024, 0.018, 0.017), MAT["sq_cream"])
sphere("SqNose", (SX + 0.006, SY - 0.044, SZ - 0.006), (0.0055, 0.004, 0.0045), MAT["sq_nose"])
for s in (-1, 1):
    sphere(f"SqEye{s}", (SX + 0.006 + s * 0.017, SY - 0.030, SZ + 0.008), (0.0068, 0.005, 0.0075), MAT["black"])
    cone(f"SqEar{s}", 0.011, 0.002, 0.026, (SX + s * 0.022, SY + 0.004, SZ + 0.038), (0, s * 0.35, 0), MAT["sq"])
for k in range(2):
    sphere(f"SqPaw{k}", (rx0 + 0.004, R_Y0 + 0.012 - k * 0.004, SZ - 0.045 - k * 0.022), (0.009, 0.011, 0.008), MAT["sq_cream"])
sphere("SqBody", (SX - 0.020, SY + 0.03, SZ - 0.070), (0.040, 0.040, 0.060), MAT["sq"])
curve_tube("SqTail", [(SX - 0.030, SY + 0.06, R_Z0 + 0.03), (SX - 0.075, SY + 0.05, R_Z0 + 0.10), (SX - 0.070, SY + 0.04, R_Z0 + 0.21), (SX - 0.030, SY + 0.04, R_Z0 + 0.255), (SX - 0.000, SY + 0.05, R_Z0 + 0.235)],
           0.028, felt("SquirrelTail", (0.40, 0.11, 0.02), (0.58, 0.22, 0.05), fuzz=1.8), radii=[0.6, 1.1, 1.2, 1.0, 0.6])

# ---------------------------------------------------------------- chalkboard on the shelf, right
cbw, cbh = CB_X1 - CB_X0, CB_Z1 - CB_Z0
cbx, cbz = (CB_X0 + CB_X1) / 2, (CB_Z0 + CB_Z1) / 2
board = plane("ChalkSurface", cbw, cbh, (cbx, CB_Y, cbz))
board.data.materials.append(MAT["chalk"])
F = 0.024
box("CbFrameT", CB_X0 - F, CB_X1 + F, CB_Y - 0.012, CB_Y + 0.012, CB_Z1, CB_Z1 + F, MAT["cbframe"], 0.004)
box("CbFrameB", CB_X0 - F, CB_X1 + F, CB_Y - 0.012, CB_Y + 0.012, CB_Z0 - F, CB_Z0, MAT["cbframe"], 0.004)
box("CbFrameL", CB_X0 - F, CB_X0, CB_Y - 0.012, CB_Y + 0.012, CB_Z0, CB_Z1, MAT["cbframe"], 0.004)
box("CbFrameR", CB_X1, CB_X1 + F, CB_Y - 0.012, CB_Y + 0.012, CB_Z0, CB_Z1, MAT["cbframe"], 0.004)
box("CbBack", CB_X0 - F, CB_X1 + F, CB_Y + 0.001, CB_Y + 0.010, CB_Z0 - F, CB_Z1 + F, MAT["recess"])
# chalk stick and a felt eraser on the shelf in front
cyl("Chalk", 0.0045, 0.05, (CB_X0 + 0.10, CB_Y - 0.05, SHELF_Z + 0.0045), simple("ChalkStick", (0.9, 0.88, 0.82), 0.9), rot=(0, math.pi / 2, 0.3), verts=24)
box("Eraser", CB_X1 - 0.13, CB_X1 - 0.05, CB_Y - 0.075, CB_Y - 0.04, SHELF_Z, SHELF_Z + 0.022, MAT["bare"], 0.003)
box("EraserFelt", CB_X1 - 0.128, CB_X1 - 0.052, CB_Y - 0.073, CB_Y - 0.042, SHELF_Z, SHELF_Z + 0.004, felt("EraserF", (0.25, 0.25, 0.26)), 0.001)
# hanging string to a nail above the board
curve_tube("CbString", [(CB_X0 + 0.02, CB_Y, CB_Z1 + F), (cbx, CB_Y + 0.02, CB_Z1 + F + 0.075), (CB_X1 - 0.02, CB_Y, CB_Z1 + F)], 0.0015, MAT["string"])
cyl("Nail", 0.004, 0.02, (cbx, CB_Y + 0.03, CB_Z1 + F + 0.075), simple("NailM", (0.3, 0.28, 0.26), 0.4, 1.0), verts=16)

# ---------------------------------------------------------------- bunting along the top
BY = WALL_Y - 0.06
bx0, bx1 = -0.31, 0.56
def bz(x):
    t = (x - bx0) / (bx1 - bx0)
    return 0.246 - 0.070 * math.sin(math.pi * t) + 0.01 * t
pts = [(bx0 + (bx1 - bx0) * i / 30, BY, bz(bx0 + (bx1 - bx0) * i / 30)) for i in range(31)]
curve_tube("BuntingString", pts, 0.0014, MAT["string"])
FLAGC = [(0.62, 0.10, 0.07), (0.88, 0.55, 0.08), (0.05, 0.34, 0.31), (0.30, 0.15, 0.48), (0.90, 0.30, 0.08), (0.15, 0.40, 0.10)]
flag_mats = [fabric(f"Flag{k}", c) for k, c in enumerate(FLAGC)]
n_f = 12
for k in range(n_f):
    x = bx0 + 0.03 + (bx1 - bx0 - 0.06) * (k + 0.5) / n_f
    z = bz(x)
    fw_, fh_ = 0.050, 0.060
    mef = bpy.data.meshes.new(f"Flag{k}")
    mef.from_pydata([(-fw_ / 2, 0, 0), (fw_ / 2, 0, 0), (0.0, 0, -fh_)], [], [(0, 1, 2)])
    fo = link(bpy.data.objects.new(f"Flag{k}", mef))
    fo.location = (x, BY - 0.002, z + 0.001)
    fo.rotation_euler = (random.uniform(-0.25, 0.1), 0, random.uniform(-0.08, 0.08) + 0.03 * math.cos(math.pi * (x - bx0) / (bx1 - bx0)))
    fo.data.materials.append(flag_mats[k % len(flag_mats)])
    so = fo.modifiers.new("Solid", "SOLIDIFY")
    so.thickness = 0.0008

# ---------------------------------------------------------------- music notes (playing)
if PLAY:
    nm_cols = [SUN, TEAL, CORAL, (0.30, 0.15, 0.48)]
    for k, (ch, x, z, s, rot) in enumerate((("♪", R_CX + 0.215, DCZ - 0.02, 0.050, -0.20), ("♫", R_CX + 0.205, DCZ + 0.075, 0.058, 0.15),
                                            ("♪", R_CX - 0.250, DCZ + 0.120, 0.042, 0.25), ("♪", R_CX + 0.155, DCZ + 0.170, 0.036, -0.10))):
        cu = bpy.data.curves.new(f"Note{k}", "FONT")
        cu.body = ch
        cu.font = bpy.data.fonts.load("/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf")
        cu.size = s
        cu.align_x = "CENTER"
        cu.align_y = "CENTER"
        cu.extrude = 0.003
        cu.bevel_depth = 0.0012
        cu.bevel_resolution = 3
        ob = link(bpy.data.objects.new(f"Note{k}", cu))
        ob.location = (x, R_Y0 - 0.03 - 0.01 * k, z)
        ob.rotation_euler = (math.pi / 2, rot * 0.5, rot)
        ob.data.materials.append(painted_wood(f"NoteM{k}", nm_cols[k], 0.3))

# ---------------------------------------------------------------- world and lights
world = bpy.data.worlds.new("W")
scene.world = world
world.use_nodes = True
wn = world.node_tree.nodes
env = wn.new("ShaderNodeTexEnvironment")
env.image = bpy.data.images.load(os.path.join(os.path.dirname(bpy.app.binary_path), "5.3", "datafiles", "studiolights", "world", "forest.exr"))
mpw = wn.new("ShaderNodeMapping")
mpw.inputs["Rotation"].default_value = (0, 0, math.radians(110))
tcw = wn.new("ShaderNodeTexCoord")
world.node_tree.links.new(tcw.outputs["Generated"], mpw.inputs["Vector"])
world.node_tree.links.new(mpw.outputs["Vector"], env.inputs["Vector"])
warm = wn.new("ShaderNodeMix")
warm.data_type = "RGBA"
warm.blend_type = "MULTIPLY"
warm.inputs[0].default_value = 1.0
warm.inputs[7].default_value = (1.0, 0.88, 0.70, 1)
world.node_tree.links.new(env.outputs["Color"], warm.inputs[6])
world.node_tree.links.new(warm.outputs[2], wn["Background"].inputs["Color"])
wn["Background"].inputs["Strength"].default_value = 1.2


def area(name, loc, size, power, color=(1, 0.88, 0.74), target=(0, 0, 0.0), sy=None):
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
    return ob


sun_d = bpy.data.lights.new("Sun", "SUN")
sun_d.energy = 4.5
sun_d.color = (1.0, 0.80, 0.55)
sun_d.angle = math.radians(2.0)
sun = link(bpy.data.objects.new("Sun", sun_d))
sun.rotation_euler = Vector((0.45, -1.0, -0.55)).to_track_quat("-Z", "Y").to_euler()
area("Room", (-0.9, -1.8, 0.9), 2.2, 32, color=(1.0, 0.86, 0.70))
area("Fill", (1.2, -1.6, 0.1), 1.4, 9, color=(0.95, 0.92, 0.88))
if PLAY:
    gl = area("DialGlow", (R_CX, R_Y0 - 0.012, DCZ), PLATE_W * 0.8, 2.5, color=(1.0, 0.6, 0.25), target=(R_CX, -1.0, DCZ), sy=PLATE_H * 0.5)
    gl.visible_camera = False
    gl.visible_glossy = False

# ---------------------------------------------------------------- camera
rx, ry, fw, ccx, ccz = SIZES[SIZE]
cd = bpy.data.cameras.new("Cam")
cd.lens = 100
cd.sensor_fit = "HORIZONTAL"
cd.sensor_width = 36
dist = cd.lens / cd.sensor_width * fw
cam = link(bpy.data.objects.new("Cam", cd))
cam.location = (ccx, -dist, ccz + 0.05)
cam.rotation_euler = (math.radians(90), 0, 0)
cd.shift_y = -0.05 / fw
scene.camera = cam
cd.dof.use_dof = True
cd.dof.focus_distance = dist + R_Y0 + 0.01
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
scene.cycles.max_bounces = 10
scene.cycles.transmission_bounces = 10
scene.cycles.glossy_bounces = 4
scene.view_settings.view_transform = "AgX"
try:
    scene.view_settings.look = "AgX - Medium High Contrast"
except Exception:
    pass
scene.view_settings.exposure = float(args.get("exposure", "-0.35"))
scene.render.image_settings.file_format = "PNG"
scene.render.image_settings.color_mode = "RGBA" if VARIANT == "needle" else "RGB"
scene.render.film_transparent = VARIANT == "needle"

if VARIANT == "needle":
    keep = {"Needle", "DialFace", "Room", "Fill", "Sun", "Cam"}
    for o in scene.objects:
        if o.name not in keep:
            o.hide_render = True
    face.is_shadow_catcher = True
else:
    needle.hide_render = True

# ---------------------------------------------------------------- geometry json
bpy.context.view_layer.update()


def px(co):
    v = world_to_camera_view(scene, cam, Vector(co))
    return [round(v.x * rx, 1), round((1 - v.y) * ry, 1)]


fy = R_Y0 - 0.001
geom = {
    "size": SIZE,
    "res": [rx, ry],
    "x88_px": px((X88, fy, DCZ))[0],
    "x108_px": px((X108, fy, DCZ))[0],
    "needle_x_px": px((fx(NEEDLE_F), fy, DCZ))[0],
    "chalk_px": px((CB_X0, CB_Y, CB_Z1)) + px((CB_X1, CB_Y, CB_Z0)),
    "dial_px": px((R_CX - DW / 2, fy, DCZ + DH / 2)) + px((R_CX + DW / 2, fy, DCZ - DH / 2)),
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
