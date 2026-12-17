"""v3 realism pass: material builders that replace the v2 procedural ones in scene.py.

Executed by scene.py (exec) after its own helpers, so node_mat, setin, TEX, HERE, PLATE_* and
DIAL_* are in scope. Photographed CC0 textures from Poly Haven live in tex/ph/ (see ASSETS.md).
"""
PH = os.path.join(TEX, "ph")


class NB:
    """Tiny node-building helper."""

    def __init__(self, nt):
        self.N, self.L = nt.nodes, nt.links

    def put(self, sock, v):
        if isinstance(v, bpy.types.NodeSocket):
            self.L.new(v, sock)
        else:
            sock.default_value = v

    def node(self, typ, **kw):
        n = self.N.new(typ)
        for k, v in kw.items():
            self.put(n.inputs[k.replace("_", " ")], v)
        return n

    def math(self, op, a, b=0.0, c=None, clamp=False):
        n = self.N.new("ShaderNodeMath")
        n.operation = op
        n.use_clamp = clamp
        self.put(n.inputs[0], a)
        self.put(n.inputs[1], b)
        if c is not None:
            self.put(n.inputs[2], c)
        return n.outputs[0]

    def mix(self, fac, a, b, blend="MIX"):
        n = self.N.new("ShaderNodeMix")
        n.data_type = "RGBA"
        n.blend_type = blend
        n.clamp_result = True
        self.put(n.inputs[0], fac)
        self.put(n.inputs[6], a)
        self.put(n.inputs[7], b)
        return n.outputs[2]

    def mr(self, v, f0, f1, t0, t1):
        n = self.N.new("ShaderNodeMapRange")
        self.put(n.inputs["Value"], v)
        n.inputs["From Min"].default_value = f0
        n.inputs["From Max"].default_value = f1
        n.inputs["To Min"].default_value = t0
        n.inputs["To Max"].default_value = t1
        return n.outputs["Result"]

    def noise(self, vec, scale, detail=4.0, rough=0.55, distortion=0.0):
        n = self.N.new("ShaderNodeTexNoise")
        if vec is not None:
            self.L.new(vec, n.inputs["Vector"])
        n.inputs["Scale"].default_value = scale
        n.inputs["Detail"].default_value = detail
        n.inputs["Roughness"].default_value = rough
        n.inputs["Distortion"].default_value = distortion
        return n.outputs["Fac"]

    def ao(self, dist, inside=False, local=True):
        n = self.N.new("ShaderNodeAmbientOcclusion")
        n.inputs["Distance"].default_value = dist
        n.inside = inside
        n.only_local = local
        n.samples = 16
        return n.outputs["AO"]

    def img(self, name, vec, noncolor=False, box=False):
        t = self.N.new("ShaderNodeTexImage")
        t.image = bpy.data.images.load(os.path.join(PH, name), check_existing=True)
        if noncolor:
            t.image.colorspace_settings.name = "Non-Color"
        t.interpolation = "Cubic"
        if box:
            t.projection = "BOX"
            t.projection_blend = 0.25
        if vec is not None:
            self.L.new(vec, t.inputs["Vector"])
        return t

    def rgb(self, v):
        c = self.N.new("ShaderNodeCombineColor")
        for k in range(3):
            self.put(c.inputs[k], v)
        return c.outputs[0]

    def obj(self):
        return self.N.new("ShaderNodeTexCoord").outputs["Object"]

    def mapping(self, vec, loc=(0, 0, 0), rot=(0, 0, 0), scale=(1, 1, 1)):
        m = self.N.new("ShaderNodeMapping")
        self.L.new(vec, m.inputs["Vector"])
        m.inputs["Location"].default_value = loc
        m.inputs["Rotation"].default_value = rot
        m.inputs["Scale"].default_value = scale
        return m.outputs["Vector"]


def walnut_mat(name="Walnut", tint=(0.36, 0.33, 0.30), wear_amt=1.0, dust_amt=1.0, loc=(0.31, 0.0, 0.27), scale=1.0):
    m, nt, b = node_mat(name)
    g = NB(nt)
    vec = g.mapping(g.obj(), loc=loc, scale=(scale, scale, scale))
    diff = g.img("black_walnut_veneer_02_diff_2k.jpg", vec, box=True)
    rough = g.img("black_walnut_veneer_02_rough_2k.jpg", vec, noncolor=True, box=True)
    # finished (oiled + lacquered) walnut: deepen the raw veneer photo and warm it
    gam = g.node("ShaderNodeGamma", Color=diff.outputs["Color"], Gamma=1.75)
    finished = g.mix(1.0, gam.outputs[0], (*tint, 1), "MULTIPLY")
    # large soft tone drift so the panel is not uniformly lit-looking
    drift = g.rgb(g.mr(g.noise(g.obj(), 2.5, 2.0), 0.3, 0.7, 0.82, 1.08))
    finished = g.mix(1.0, finished, drift, "MULTIPLY")
    # worn lacquer on convex edges: lighter, drier wood
    edge = g.mr(g.ao(0.004, inside=True), 0.62, 0.95, 1.0, 0.0)
    # rounded cabinet corners: wear where the surface normal is between two faces
    gn = g.node("ShaderNodeSeparateXYZ", Vector=g.N.new("ShaderNodeNewGeometry").outputs["Normal"])
    mx = g.math("MAXIMUM", g.math("MAXIMUM", g.math("ABSOLUTE", gn.outputs["X"]), g.math("ABSOLUTE", gn.outputs["Y"])), g.math("ABSOLUTE", gn.outputs["Z"]))
    edge = g.math("MAXIMUM", edge, g.mr(mx, 0.72, 0.93, 0.55, 0.0))
    breakup = g.mr(g.noise(g.obj(), 90.0, 6.0, 0.7), 0.42, 0.62, 0.0, 1.0)
    wear = g.math("MULTIPLY", g.math("MULTIPLY", edge, breakup, clamp=True), wear_amt, clamp=True)
    worn = g.mix(1.0, diff.outputs["Color"], (0.40, 0.33, 0.27, 1), "MULTIPLY")
    base = g.mix(wear, finished, worn)
    # dust settled in recesses and grooves
    cav = g.mr(g.ao(0.012, local=False), 0.35, 0.92, 1.0, 0.0)
    dust = g.math("MULTIPLY", g.math("MULTIPLY", cav, g.mr(g.noise(g.obj(), 220.0, 3.0), 0.35, 0.65, 0.3, 1.0), clamp=True), 0.55 * dust_amt, clamp=True)
    base = g.mix(dust, base, (0.13, 0.115, 0.095, 1))
    g.L.new(base, b.inputs["Base Color"])
    g.L.new(g.math("ADD", g.mr(rough.outputs["Color"], 0, 1, 0.35, 0.6), g.math("MULTIPLY", wear, 0.3)), b.inputs["Roughness"])
    setin(b, "Coat IOR", 1.5)
    g.L.new(g.math("SUBTRACT", 1.0, g.math("ADD", g.math("MULTIPLY", wear, 0.85), g.math("MULTIPLY", dust, 0.8)), clamp=True), b.inputs["Coat Weight"])
    coat_r = g.math("ADD", g.mr(g.noise(g.obj(), 14.0, 8.0), 0.3, 0.7, 0.035, 0.13), g.math("MULTIPLY", dust, 0.6))
    g.L.new(coat_r, b.inputs["Coat Roughness"])
    bump = g.node("ShaderNodeBump", Strength=0.18, Distance=0.0003)
    g.L.new(rough.outputs["Color"], bump.inputs["Height"])
    g.L.new(bump.outputs["Normal"], b.inputs["Normal"])
    return m


def brass_mat(name="Brass", rough=0.22):
    m, nt, b = node_mat(name)
    g = NB(nt)
    o = g.obj()
    tarn_n = g.mr(g.noise(o, 28.0, 8.0, 0.65), 0.45, 0.72, 0.0, 0.55)
    cav = g.mr(g.ao(0.004), 0.4, 0.95, 0.8, 0.0)
    tarn = g.math("ADD", tarn_n, cav, clamp=True)
    col = g.mix(tarn, (0.80, 0.58, 0.30, 1), (0.30, 0.20, 0.09, 1))
    # polished-bright on exposed edges
    edge = g.mr(g.ao(0.0015, inside=True), 0.6, 0.95, 1.0, 0.0)
    col = g.mix(g.math("MULTIPLY", edge, 0.6), col, (0.92, 0.74, 0.45, 1))
    g.L.new(col, b.inputs["Base Color"])
    setin(b, "Metallic", 1.0)
    scratch = g.mr(g.noise(g.mapping(o, scale=(1, 1, 30)), 60.0, 2.0), 0.55, 0.75, 0.0, 0.12)
    r = g.math("ADD", g.math("ADD", rough * 0.8, g.math("MULTIPLY", tarn, 0.35)), scratch, clamp=True)
    g.L.new(r, b.inputs["Roughness"])
    return m


def bakelite_mat():
    m, nt, b = node_mat("Bakelite")
    g = NB(nt)
    edge = g.mr(g.ao(0.0018, inside=True), 0.6, 0.95, 1.0, 0.0)
    edge = g.math("MULTIPLY", edge, g.mr(g.noise(g.obj(), 300.0, 4.0), 0.4, 0.6, 0.3, 1.0), clamp=True)
    cav = g.mr(g.ao(0.004, local=False), 0.4, 0.95, 0.8, 0.0)
    col = g.mix(edge, (0.045, 0.018, 0.010, 1), (0.12, 0.055, 0.028, 1))
    col = g.mix(cav, col, (0.10, 0.085, 0.07, 1))
    g.L.new(col, b.inputs["Base Color"])
    g.L.new(g.math("ADD", 0.16, g.math("ADD", g.math("MULTIPLY", edge, 0.25), g.math("MULTIPLY", cav, 0.6)), clamp=True), b.inputs["Roughness"])
    setin(b, "Coat Weight", 0.5)
    g.L.new(g.math("ADD", 0.05, g.math("MULTIPLY", cav, 0.5)), b.inputs["Coat Roughness"])
    setin(b, "Subsurface Weight", 0.05)
    return m


def cloth_mat():
    m, nt, b = node_mat("Cloth")
    g = NB(nt)
    uv = g.N.new("ShaderNodeTexCoord").outputs["UV"]
    gw, gh = GR_X1 - GR_X0, GR_Z1 - GR_Z0
    tile = 0.55  # m per texture tile: the photographed hessian (0.274 m) at 2x, a coarser weave
    vec = g.mapping(uv, scale=(gw / tile, gh / tile, 1))
    diff = g.img("hessian_380_diff_2k.jpg", vec)
    nrm = g.img("hessian_380_nor_gl_2k.jpg", vec, noncolor=True)
    rgh = g.img("hessian_380_rough_2k.jpg", vec, noncolor=True)
    # dye it a deep golden brown, gamma for contrast between threads, keep it calm for white text
    gam = g.node("ShaderNodeGamma", Color=diff.outputs["Color"], Gamma=1.25)
    col = g.mix(1.0, gam.outputs[0], (0.30, 0.245, 0.18, 1), "MULTIPLY")
    # faint woven gold fleck thread every few cm (classic grille cloth), very low contrast
    sep = g.node("ShaderNodeSeparateXYZ", Vector=vec)
    stripe = g.math("SINE", g.math("MULTIPLY", sep.outputs["Y"], 2 * math.pi * 26.0))
    stripe = g.mr(stripe, 0.92, 1.0, 0.0, 0.18)
    col = g.mix(stripe, col, (0.42, 0.32, 0.16, 1))
    cav = g.mr(g.ao(0.01, local=False), 0.4, 0.95, 0.6, 0.0)
    col = g.mix(cav, col, (0.10, 0.09, 0.075, 1))
    g.L.new(col, b.inputs["Base Color"])
    g.L.new(g.mr(rgh.outputs["Color"], 0, 1, 0.75, 1.0), b.inputs["Roughness"])
    setin(b, "Sheen Weight", 0.5)
    setin(b, "Sheen Roughness", 0.45)
    setin(b, "Sheen Tint", (0.9, 0.75, 0.5, 1))
    nm = g.node("ShaderNodeNormalMap", Strength=1.2, Color=nrm.outputs["Color"])
    g.L.new(nm.outputs["Normal"], b.inputs["Normal"])
    return m


def wall_mat():
    m, nt, b = node_mat("Wall")
    g = NB(nt)
    o = g.obj()
    tone = g.noise(o, 1.2, 3.0)
    col = g.mix(tone, (0.050, 0.043, 0.034, 1), (0.085, 0.070, 0.052, 1))
    col = g.mix(g.mr(g.noise(o, 9.0, 8.0), 0.3, 0.7, 0.0, 0.35), col, (0.04, 0.036, 0.03, 1))
    g.L.new(col, b.inputs["Base Color"])
    setin(b, "Roughness", 0.92)
    bump = g.node("ShaderNodeBump", Strength=0.25, Distance=0.002)
    g.L.new(g.noise(o, 60.0, 8.0), bump.inputs["Height"])
    g.L.new(bump.outputs["Normal"], b.inputs["Normal"])
    return m


def glass_mat():
    m, nt, b = node_mat("DialGlass")
    g = NB(nt)
    setin(b, "Base Color", (1, 1, 1, 1))
    setin(b, "Transmission Weight", 1.0)
    setin(b, "IOR", 1.52)
    sep = g.node("ShaderNodeSeparateXYZ", Vector=g.obj())
    u = g.math("ADD", g.math("DIVIDE", sep.outputs["X"], DIAL_RW), 0.5)
    v = g.math("ADD", g.math("DIVIDE", g.math("SUBTRACT", sep.outputs["Z"], DIAL_CZ), DIAL_RH), 0.5)
    cxyz = g.node("ShaderNodeCombineXYZ", X=u, Y=v)
    t = g.N.new("ShaderNodeTexImage")
    t.image = bpy.data.images.load(os.path.join(TEX, "glass_smudge.png"))
    t.image.colorspace_settings.name = "Non-Color"
    t.extension = "CLIP"
    g.L.new(cxyz.outputs[0], t.inputs["Vector"])
    smudge = t.outputs["Color"]
    g.L.new(g.math("MULTIPLY", smudge, 0.35, clamp=True), b.inputs["Roughness"])
    # soft window-like diagonal reflection, brighter where the glass is smudged
    vv = g.math("MULTIPLY_ADD", sep.outputs["Z"], 2.2, sep.outputs["X"])

    def band(c, w, amp):
        q = g.math("DIVIDE", g.math("SUBTRACT", vv, c), w)
        return g.math("MULTIPLY", g.math("EXPONENT", g.math("MULTIPLY", g.math("MULTIPLY", q, q), -1.0)), amp)

    glint = g.math("ADD", g.math("ADD", band(-0.10, 0.045, 1.0), band(-0.02, 0.012, 0.6)), band(0.20, 0.06, 0.5))
    strength = g.math("MULTIPLY", glint, g.math("MULTIPLY_ADD", smudge, 1.5, 1.0))
    strength = g.math("MULTIPLY_ADD", strength, GLASS_GLINT, g.math("MULTIPLY", smudge, 0.008))
    em = g.node("ShaderNodeEmission", Color=(0.85, 0.88, 0.95, 1), Strength=strength)
    add = g.N.new("ShaderNodeAddShader")
    g.L.new(b.outputs[0], add.inputs[0])
    g.L.new(em.outputs[0], add.inputs[1])
    g.L.new(add.outputs[0], nt.nodes.get("Material Output").inputs["Surface"])
    return m


def worn_paint_mat(name, col=(0.55, 0.40, 0.18)):
    """Gold-leaf/paint lettering, rubbed thin in places."""
    m, nt, b = node_mat(name)
    g = NB(nt)
    setin(b, "Base Color", (*col, 1))
    setin(b, "Metallic", 0.7)
    setin(b, "Roughness", 0.42)
    mask = g.mr(g.noise(g.obj(), 420.0, 4.0, 0.6), 0.33, 0.5, 0.0, 1.0)
    mask = g.math("MULTIPLY", mask, g.mr(g.noise(g.obj(), 40.0, 2.0), 0.3, 0.55, 0.55, 1.0), clamp=True)
    tr = g.N.new("ShaderNodeBsdfTransparent")
    mx = g.N.new("ShaderNodeMixShader")
    g.L.new(mask, mx.inputs[0])
    g.L.new(tr.outputs[0], mx.inputs[1])
    g.L.new(b.outputs[0], mx.inputs[2])
    g.L.new(mx.outputs[0], nt.nodes.get("Material Output").inputs["Surface"])
    return m
