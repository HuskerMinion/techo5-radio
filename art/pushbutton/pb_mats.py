"""Push-button radio materials (executed by scene.py after realism.py, so NB, node_mat, setin are in scope)."""


def body_mat(col=(0.16, 0.40, 0.355)):
    """Glossy seafoam Bakelite-style case: rubbed edges, dust in seams, faint fading."""
    m, nt, b = node_mat("BodySeafoam")
    g = NB(nt)
    o = g.obj()
    fade = g.mr(g.noise(o, 2.5, 3.0), 0.35, 0.7, 0.0, 0.35)
    c = g.mix(fade, (*col, 1), (col[0] * 1.15, col[1] * 1.05, col[2] * 0.95, 1))
    edge = g.mr(g.ao(0.004, inside=True), 0.62, 0.95, 1.0, 0.0)
    gn = g.node("ShaderNodeSeparateXYZ", Vector=g.N.new("ShaderNodeNewGeometry").outputs["Normal"])
    mx = g.math("MAXIMUM", g.math("MAXIMUM", g.math("ABSOLUTE", gn.outputs["X"]), g.math("ABSOLUTE", gn.outputs["Y"])), g.math("ABSOLUTE", gn.outputs["Z"]))
    edge = g.math("MAXIMUM", edge, g.mr(mx, 0.72, 0.93, 0.45, 0.0))
    wear = g.math("MULTIPLY", edge, g.mr(g.noise(o, 90.0, 6.0, 0.7), 0.42, 0.62, 0.0, 1.0), clamp=True)
    c = g.mix(wear, c, g.mix(1.0, c, (1.25, 1.2, 1.15, 1), "MULTIPLY"))
    cav = g.mr(g.ao(0.012, local=False), 0.35, 0.92, 1.0, 0.0)
    dust = g.math("MULTIPLY", g.math("MULTIPLY", cav, g.mr(g.noise(o, 220.0, 3.0), 0.35, 0.65, 0.3, 1.0), clamp=True), 0.55, clamp=True)
    c = g.mix(dust, c, (0.16, 0.15, 0.13, 1))
    g.L.new(c, b.inputs["Base Color"])
    g.L.new(g.math("ADD", 0.22, g.math("ADD", g.math("MULTIPLY", wear, 0.25), g.math("MULTIPLY", dust, 0.5)), clamp=True), b.inputs["Roughness"])
    g.L.new(g.math("SUBTRACT", 0.5, g.math("MULTIPLY", dust, 0.4), clamp=True), b.inputs["Coat Weight"])
    g.L.new(g.mr(g.noise(o, 14.0, 8.0), 0.3, 0.7, 0.04, 0.14), b.inputs["Coat Roughness"])
    setin(b, "Subsurface Weight", 0.04)
    return m


def chrome_mat(name="Chrome", rough=0.06):
    """Chrome plate with slight pitting and hazing, darker grime in crevices."""
    m, nt, b = node_mat(name)
    g = NB(nt)
    o = g.obj()
    pits = g.mr(g.noise(o, 900.0, 2.0, 0.5), 0.73, 0.80, 0.0, 0.5)
    haze = g.mr(g.noise(o, 25.0, 6.0), 0.4, 0.75, 0.0, 1.0)
    cav = g.mr(g.ao(0.003), 0.4, 0.95, 0.8, 0.0)
    c = g.mix(g.math("ADD", g.math("MULTIPLY", pits, 0.6), g.math("MULTIPLY", cav, 0.7), clamp=True), (0.86, 0.86, 0.85, 1), (0.30, 0.27, 0.22, 1))
    g.L.new(c, b.inputs["Base Color"])
    setin(b, "Metallic", 1.0)
    r = g.math("ADD", rough, g.math("ADD", g.math("MULTIPLY", haze, 0.10), g.math("MULTIPLY", pits, 0.35)), clamp=True)
    g.L.new(r, b.inputs["Roughness"])
    bump = g.node("ShaderNodeBump", Strength=0.04, Distance=0.0001)
    g.L.new(pits, bump.inputs["Height"])
    g.L.new(bump.outputs["Normal"], b.inputs["Normal"])
    return m


def alu_mat():
    """Brushed aluminum faceplate: horizontal brush lines, anisotropic highlight, light grime."""
    m, nt, b = node_mat("BrushedAlu")
    g = NB(nt)
    o = g.obj()
    lines = g.noise(g.mapping(o, scale=(2.0, 1.0, 900.0)), 1.0, 6.0, 0.7)
    c = g.mix(g.mr(lines, 0.3, 0.7, 0.0, 1.0), (0.50, 0.50, 0.50, 1), (0.70, 0.70, 0.69, 1))
    cav = g.mr(g.ao(0.008, local=False), 0.4, 0.95, 0.8, 0.0)
    c = g.mix(g.math("MULTIPLY", cav, 0.7), c, (0.22, 0.21, 0.19, 1))
    g.L.new(c, b.inputs["Base Color"])
    setin(b, "Metallic", 1.0)
    g.L.new(g.mr(lines, 0.3, 0.7, 0.20, 0.30), b.inputs["Roughness"])
    setin(b, "Anisotropic", 0.8)
    tg = g.N.new("ShaderNodeTangent")
    tg.direction_type = "RADIAL"
    tg.axis = "Z"
    if "Tangent" in b.inputs:
        g.L.new(tg.outputs["Tangent"], b.inputs["Tangent"])
    bump = g.node("ShaderNodeBump", Strength=0.08, Distance=0.0002)
    g.L.new(lines, bump.inputs["Height"])
    g.L.new(bump.outputs["Normal"], b.inputs["Normal"])
    return m


def perf_mat():
    """Perforated metal speaker grille: satin silver sheet, round holes on a staggered grid, dark cloth behind."""
    m, nt, b = node_mat("PerfGrille")
    g = NB(nt)
    o = g.obj()
    pitch = 0.0052
    sep = g.node("ShaderNodeSeparateXYZ", Vector=o)
    xs = g.math("DIVIDE", sep.outputs["X"], pitch)
    zs = g.math("DIVIDE", sep.outputs["Y"], pitch * 0.866)  # plane lies in its local XY
    row = g.math("FLOOR", zs)
    off = g.math("MULTIPLY", g.math("MODULO", row, 2.0), 0.5)
    fx = g.math("SUBTRACT", g.math("FRACT", g.math("ADD", xs, off)), 0.5)
    fz = g.math("SUBTRACT", g.math("FRACT", zs), 0.5)
    d = g.math("SQRT", g.math("ADD", g.math("MULTIPLY", fx, fx), g.math("MULTIPLY", g.math("MULTIPLY", fz, fz), 0.75)))
    hole = g.mr(d, 0.27, 0.31, 1.0, 0.0)  # 1 inside a hole
    lines = g.noise(g.mapping(o, scale=(2.0, 1.0, 600.0)), 1.0, 4.0)
    metal = g.mix(g.mr(lines, 0.3, 0.7, 0.0, 1.0), (0.30, 0.30, 0.29, 1), (0.38, 0.38, 0.37, 1))
    cav = g.mr(g.ao(0.01, local=False), 0.4, 0.95, 0.7, 0.0)
    metal = g.mix(cav, metal, (0.14, 0.13, 0.12, 1))
    c = g.mix(hole, metal, (0.012, 0.011, 0.010, 1))
    g.L.new(c, b.inputs["Base Color"])
    g.L.new(g.math("MULTIPLY", g.math("SUBTRACT", 1.0, hole), 0.15), b.inputs["Metallic"])
    g.L.new(g.math("ADD", 0.55, g.math("MULTIPLY", hole, 0.4)), b.inputs["Roughness"])
    bump = g.node("ShaderNodeBump", Strength=0.6, Distance=0.0004)
    g.L.new(g.math("SUBTRACT", 1.0, hole), bump.inputs["Height"])
    g.L.new(bump.outputs["Normal"], b.inputs["Normal"])
    return m


def ivory_mat():
    m, nt, b = node_mat("IvoryKey")
    g = NB(nt)
    o = g.obj()
    c = g.mix(g.mr(g.noise(o, 60.0, 4.0), 0.3, 0.7, 0.0, 1.0), (0.66, 0.60, 0.47, 1), (0.60, 0.53, 0.38, 1))
    cav = g.mr(g.ao(0.004, local=False), 0.3, 0.9, 0.35, 0.0)
    c = g.mix(cav, c, (0.30, 0.26, 0.20, 1))
    g.L.new(c, b.inputs["Base Color"])
    setin(b, "Roughness", 0.25)
    setin(b, "Coat Weight", 0.5)
    setin(b, "Coat Roughness", 0.08)
    setin(b, "Subsurface Weight", 0.15)
    setin(b, "Subsurface Radius", (0.002, 0.0015, 0.001))
    return m
