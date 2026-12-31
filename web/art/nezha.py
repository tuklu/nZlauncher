"""Builds our own neZha in Blender, anime style, and renders him.

blender -b --factory-startup -P nezha.py -- <pose> <mood> <size> <samples> <out.png> [yaw,pitch ...]
blender -b --factory-startup -P nezha.py -- film:<name> <first:last> <size> <samples> <folder>

Poses: stand, throw, ride, storm, head, ring, hoop, wheel. Moods: smirk, grin, lost, fierce.
With yaw,pitch pairs it renders one picture for each, named out-0.png and on.
Films: throw, ride. The frames are named 00.png and on.
"""
import math
import random
import sys

import bmesh
import bpy
from mathutils import Matrix, Vector
from mathutils.bvhtree import BVHTree

pose, mood, size, samples, out, *looks = sys.argv[sys.argv.index("--") + 1:]
size, samples = int(size), int(samples)
random.seed(4)
STILL = pose in ("ring", "hoop", "wheel")
bpy.ops.wm.read_factory_settings(use_empty=True)
scene = bpy.context.scene
LIGHT = Vector((-.50, -.62, .60)).normalized()
BACK = Vector((.75, .35, .45)).normalized()


# ---- cel shading ------------------------------------------------------------
def srgb(code):
    parts = [int(code[i:i + 2], 16) / 255 for i in (0, 2, 4)]
    return (*[c / 12.92 if c < .04045 else ((c + .055) / 1.055) ** 2.4 for c in parts], 1)


class Graph:
    """Small shorthand for wiring shader nodes."""

    def __init__(self, name):
        self.m = bpy.data.materials.new(name)
        self.tree = self.m.node_tree
        self.tree.nodes.clear()

    def node(self, kind, *inputs, **settings):
        n = self.tree.nodes.new("ShaderNode" + kind)
        for k, v in settings.items():
            setattr(n, k, v)
        for i, value in enumerate(inputs):
            self.put(value, n.inputs[i])
        return n

    def put(self, value, socket):
        if value is None:
            return
        if isinstance(value, bpy.types.NodeSocket):
            self.tree.links.new(value, socket)
        else:
            socket.default_value = value

    def math(self, op, a, b=None):
        return self.node("Math", a, b, operation=op).outputs[0]

    def dot(self, a, b):
        return self.node("VectorMath", a, b, operation="DOT_PRODUCT").outputs["Value"]

    def step(self, value, edge, soft=.02):
        n = self.node("MapRange", value, edge - soft, edge + soft, 0.0, 1.0, interpolation_type="SMOOTHSTEP")
        return n.outputs[0]

    def mix(self, fac, a, b, blend="MIX"):
        n = self.node("Mix", data_type="RGBA", blend_type=blend)
        colors = [s for s in n.inputs if s.type == "RGBA"]
        self.put(fac, n.inputs[0]); self.put(a, colors[0]); self.put(b, colors[1])
        return next(s for s in n.outputs if s.type == "RGBA")

    def finish(self, color):
        glow = self.node("Emission", color)
        self.tree.links.new(glow.outputs[0], self.node("OutputMaterial").inputs[0])
        return self.m


def ramp(g, value, stops):
    n = g.node("ValToRGB", value)
    marks = n.color_ramp.elements
    marks[0].position, marks[0].color = stops[0][0], srgb(stops[0][1])
    marks[1].position, marks[1].color = stops[-1][0], srgb(stops[-1][1])
    for at, color in stops[1:-1]:
        marks.new(at).color = srgb(color)
    g.m["ramp"] = n.name
    return n.outputs[0]


def recolor(m, calm, wild, t):
    """Between two lists of as many color stops."""
    marks = m.node_tree.nodes[m["ramp"]].color_ramp.elements
    for mark, (a, c), (b, d) in zip(marks, calm, wild):
        mark.position = a + (b - a) * t
        mark.color = [p + (q - p) * t for p, q in zip(srgb(c), srgb(d))]


def toon(name, light, dark, edge=.12, stops=None, shine=None, shine_at=.93, rim="ffd9a8", rim_at=.70, face=False, band=None, cast=True):
    """Two flat tones with a hard edge, a cast shadow, a rim light and maybe a glint."""
    g = Graph(name)
    geo = g.node("NewGeometry")
    normal = geo.outputs["Normal"]
    if face:  # an even shape for the light, so the nose and cheeks leave no smudges
        where = g.node("TexCoord").outputs["Object"]
        even = g.node("VectorMath", where, (1, 1.0, .45), operation="MULTIPLY").outputs[0]
        turned = g.node("VectorTransform", even, vector_type="NORMAL", convert_from="OBJECT", convert_to="WORLD").outputs[0]
        normal = g.node("VectorMath", turned, operation="NORMALIZE").outputs[0]
    away = g.node("VectorMath", geo.outputs["Position"], tuple(LIGHT * .09), operation="ADD").outputs[0]
    ray = g.node("Raycast")
    g.put(away, ray.inputs["Position"]); g.put(tuple(LIGHT), ray.inputs["Direction"]); g.put(4.0, ray.inputs["Length"])
    open_ = g.math("SUBTRACT", 1.0, ray.outputs["Is Hit"])
    facing = g.dot(normal, tuple(LIGHT))
    lit = g.math("MULTIPLY", g.step(facing, edge), open_) if cast else g.step(facing, edge)
    base = ramp(g, g.node("Attribute", attribute_name="t").outputs["Fac"], stops) if stops else srgb(light)
    tint = tuple(min(1, b / max(a, .001)) for a, b in zip(srgb(light)[:3], srgb(dark)[:3])) + (1,)
    color = g.mix(g.math("SUBTRACT", 1.0, lit), base, tint, "MULTIPLY")
    if band:  # the broken ring of light on hair
        t = g.node("Attribute", attribute_name="t").outputs["Fac"]
        inside = g.math("MULTIPLY", g.step(t, band[0], .012), g.math("SUBTRACT", 1.0, g.step(t, band[1], .05)))
        up = g.step(g.dot(normal, tuple(Vector((-.25, -.85, .45)).normalized())), .80, .04)
        color = g.mix(g.math("MULTIPLY", inside, up), color, srgb(band[2]))
    if shine:
        half = tuple((LIGHT + Vector((0, -1, 0))).normalized())
        color = g.mix(g.step(g.dot(normal, half), shine_at, .01), color, srgb(shine))
    if rim:
        edge_on = g.step(g.node("LayerWeight", .5).outputs["Facing"], rim_at, .03)
        behind = g.step(g.dot(geo.outputs["Normal"], tuple(BACK)), .30, .04)
        color = g.mix(g.math("MULTIPLY", g.math("MULTIPLY", edge_on, behind), .85), color, srgb(rim))
    return g.finish(color)


def flat(name, color, stops=None):
    g = Graph(name)
    return g.finish(ramp(g, g.node("Attribute", attribute_name="t").outputs["Fac"], stops) if stops else srgb(color))


def ink(name="ink", color="1d1024"):
    """Seen only on the far side of the shell, which leaves a line round the shape."""
    g = Graph(name)
    side = g.node("NewGeometry").outputs["Backfacing"]
    mixed = g.node("MixShader", side, g.node("Emission", srgb(color)).outputs[0], g.node("BsdfTransparent").outputs[0])
    g.tree.links.new(mixed.outputs[0], g.node("OutputMaterial").inputs[0])
    return g.m


INK = ink()
SKIN = toon("skin", "ffd9b8", "ec9f86", edge=.05)
FACE = toon("face", "ffd9b8", "ec9f86", edge=-.12, face=True)
HAIR_CALM = [(0, "2b1a30"), (.35, "2b1a30"), (.75, "2b1a30"), (1, "2b1a30")]
HAIR_WILD = [(0, "3a1228"), (.35, "8f1026"), (.75, "e0341c"), (1, "ff9a2a")]
EMBER_CALM = [(0, "2b1a30"), (.48, "2b1a30"), (.66, "a3182a"), (.82, "f0461c"), (1, "ffc02e")]
EMBER_WILD = [(0, "2b1a30"), (.18, "5c1428"), (.42, "d9201c"), (.70, "ff7a1a"), (1, "ffe27a")]
HAIR = toon("hair", "2b1a30", "150b1b", edge=.0, stops=HAIR_CALM, rim="e8573a", rim_at=.62, band=(.30, .46, "7a4a78"))
EMBER = toon("ember", "ffffff", "9a7f96", edge=.0, stops=EMBER_CALM, rim="ff8a4a", rim_at=.66, band=(.20, .30, "7a4a78"))
GOLD = toon("gold", "ffc02e", "b8651a", edge=.18, shine="fff6cf", shine_at=.90, rim="fff0b0", rim_at=.62)
RED = toon("red", "e02a22", "8f1026", edge=.10, rim="ff9a6a")
SASH = toon("sash", "ea2a20", "9a1026", edge=.08, rim="ffa070")
CREAM = toon("cream", "fff3df", "cfaeb0", edge=.10, rim=None)
NIGHT = toon("night", "3b2c52", "20142f", edge=.08, rim="8a6ab0")
PETAL = toon("petal", "ffffff", "d08fa8", edge=.02, stops=[(0, "fff4e6"), (.40, "ffd0d2"), (.78, "f7768c"), (1, "e23a58")], rim=None)
JADE = toon("jade", "8fd6c4", "4a8f8c", edge=.10, rim=None)


# ---- shapes -------------------------------------------------------------------
def mesh(name, verts, faces, mat, line=.020, along=None):
    data = bpy.data.meshes.new(name)
    data.from_pydata(verts, [], faces)
    b = bmesh.new(); b.from_mesh(data)
    bmesh.ops.recalc_face_normals(b, faces=b.faces)
    b.to_mesh(data); b.free()
    if along:
        data.attributes.new("t", "FLOAT", "POINT").data.foreach_set("value", along)
    o = bpy.data.objects.new(name, data)
    scene.collection.objects.link(o)
    data.materials.append(mat)
    data.polygons.foreach_set("use_smooth", [True] * len(data.polygons))
    return outline(o, line)


def outline(o, line=.020):
    if line:
        o.data.materials.append(INK)
        m = o.modifiers.new("line", "SOLIDIFY")
        m.thickness, m.offset, m.use_flip_normals, m.use_rim, m.material_offset = line, 1, True, False, 1
    return o


def ball(at, scale, mat, name="ball", segments=32, line=.020):
    bpy.ops.mesh.primitive_uv_sphere_add(segments=segments, ring_count=segments // 2, location=at)
    o = bpy.context.object
    o.name, o.scale = name, scale if hasattr(scale, "__len__") else (scale,) * 3
    bpy.ops.object.transform_apply(location=False, rotation=False, scale=True)
    o.data.materials.append(mat)
    bpy.ops.object.shade_smooth()
    return outline(o, line)


def smooth_path(points, steps=10):
    """Catmull-Rom through points of any length."""
    pts = [Vector(p) for p in points]
    pts = [pts[0] * 2 - pts[1], *pts, pts[-1] * 2 - pts[-2]]
    made = []
    for a, b, c, d in zip(pts, pts[1:], pts[2:], pts[3:]):
        for i in range(steps):
            t = i / steps
            made.append(.5 * (2 * b + (c - a) * t + (2 * a - 5 * b + 4 * c - d) * t * t + (3 * b - a - 3 * c + d) * t ** 3))
    return made + [pts[-2]]


def tube(points, mat, flat=1.0, face=None, around=14, name="tube", steps=10, line=.020):
    """A tapered tube through (x, y, z, radius); flat squeezes it towards face, a point it wraps."""
    path = smooth_path(points, steps)
    verts, faces, along_ = [], [], []
    for i, p in enumerate(path):
        at = p.to_3d()
        along = (path[min(i + 1, len(path) - 1)].to_3d() - path[max(i - 1, 0)].to_3d()).normalized()
        out_ = (at - Vector(face)) if face else Vector((0, -1, .01))
        side = along.cross(out_).normalized()
        up = side.cross(along).normalized()
        r = max(p[3], .0015)
        for k in range(around):
            a = 2 * math.pi * k / around
            verts.append(at + side * math.cos(a) * r + up * math.sin(a) * r * flat)
            along_.append(i / (len(path) - 1))
    for i in range(len(path) - 1):
        for k in range(around):
            a, b = i * around + k, i * around + (k + 1) % around
            faces.append((a, b, b + around, a + around))
    faces += [tuple(range(around))[::-1], tuple(range(len(verts) - around, len(verts)))]
    return mesh(name, verts, faces, mat, line, along_)


def tuft(points, width, mat, squeeze=.5, face=None, line=.018, root=.62):
    """A lock of hair or a tongue of fire: fat near the root, sharp at the end."""
    n = len(points) - 1
    return tube([(*p, width * ((.62 if i else root) + 1.1 * (i / n) - 1.72 * (i / n) ** 2) if i < n else .001) for i, p in enumerate(points)],
                mat, flat=squeeze, face=face, name="lock", line=line)


def ribbon(points, width, mat=None, twist=0.0, line=.020):
    """A long strip of cloth that narrows to a point like a tongue of fire."""
    path = smooth_path(points, 14)
    verts, faces, along_, n = [], [], [], 6
    for i, p in enumerate(path):
        t_ = i / (len(path) - 1)
        along = (path[min(i + 1, len(path) - 1)] - path[max(i - 1, 0)]).normalized()
        turn = twist * math.sin(t_ * math.pi * 3)
        side = along.cross(Vector((math.sin(turn), -math.cos(turn), .3))).normalized()
        w = width * (.45 + .55 * min(1, t_ * 6)) * min(1, (1 - t_) * 5 + .04)
        for k in range(n + 1):
            t = k / n - .5
            verts.append(p + side * t * 2 * w + along.cross(side) * w * .35 * math.sin(t * 5 + i * .16))
            along_.append(t_)
    for i in range(len(path) - 1):
        for k in range(n):
            a = i * (n + 1) + k
            faces.append((a, a + 1, a + n + 2, a + n + 1))
    o = mesh("ribbon", verts, faces, mat or SASH, 0, along_)
    m = o.modifiers.new("t", "SOLIDIFY"); m.thickness, m.offset = .02, 0
    return outline(o, line)


def petal(at, way, out_, length, width, curl=.35, mat=None):
    """A lotus petal from at, growing along way, its back to out_, its tip turned out."""
    way, out_ = Vector(way).normalized(), Vector(out_).normalized()
    side = way.cross(out_).normalized(); out_ = side.cross(way).normalized()
    verts, faces, along_, n, m = [], [], [], 18, 10
    for i in range(n + 1):
        t = i / n
        w = width * (math.sin(math.pi * min(1, t * .62 + .19)) ** .8) * (1 - t ** 3.2) + .002
        for k in range(m + 1):
            u = 2 * k / m - 1
            verts.append(Vector(at) + way * length * t + side * u * w + out_ * (length * curl * (t ** 3 - .35 * math.sin(math.pi * t) * -1) - .35 * w * u * u))
            along_.append(min(1, t + .22 * abs(u) ** 3))
    for i in range(n):
        for k in range(m):
            a = i * (m + 1) + k
            faces.append((a, a + 1, a + m + 2, a + m + 1))
    o = mesh("petal", verts, faces, mat or PETAL, 0, along_)
    s = o.modifiers.new("t", "SOLIDIFY"); s.thickness, s.offset = .03, 0
    return outline(o, .018)


def merge(objs, voxel=.016, turns=8, line=.020):
    bpy.ops.object.select_all(action="DESELECT")
    for o in objs:
        o.select_set(True)
    bpy.context.view_layer.objects.active = objs[0]
    bpy.ops.object.join()
    o = bpy.context.object
    m = o.modifiers.new("r", "REMESH"); m.mode, m.voxel_size, m.use_smooth_shade = "VOXEL", voxel, True
    m = o.modifiers.new("s", "SMOOTH"); m.factor, m.iterations = .6, turns
    return outline(o, line)


def ring_round(at, along, r, count=16):
    along = Vector(along).normalized()
    u = along.cross(Vector((0, 1, .1))).normalized(); v = along.cross(u)
    return [Vector(at) + (u * math.cos(a) + v * math.sin(a)) * r for a in [i * 2 * math.pi / count for i in range(count + 1)]]


def cuff(at, along, r, thick, mat):
    return tube([(*p, thick) for p in ring_round(at, along, r)], mat, name="cuff", steps=4, line=.016)


# ---- head ----------------------------------------------------------------------
def skull(p):
    """Unit sphere to an anime head: round above, a narrow jaw, a small sharp chin."""
    x, y, z = p
    low = max(0, -z)
    wide = .93 * (1 - .40 * low ** 1.9) + .035 * math.exp(-((z + .30) / .22) ** 2)
    deep = 1.0 if y > 0 else .93
    at = Vector((x * wide, y * deep, z * (1.0 if z > 0 else 1.06)))
    if y < 0:
        at.y -= .20 * low ** 2.2 * (1 - x * x)
    return at


bpy.ops.mesh.primitive_ico_sphere_add(subdivisions=6)
head = bpy.context.object
head.name = "face"
for v in head.data.vertices:
    v.co = skull(v.co)
    nose = math.exp(-(v.co.x / .055) ** 2 - ((v.co.z + .43) / (.12 if v.co.z > -.43 else .045)) ** 2)
    if v.co.y < 0:
        v.co.y -= .05 * nose
head.data.materials.append(FACE)
bpy.ops.object.shade_smooth()
bpy.context.view_layer.update()


def bare(o):
    """The shape without its outline, to lay things on."""
    return BVHTree.FromPolygons([v.co.copy() for v in o.data.vertices], [tuple(p.vertices) for p in o.data.polygons])


def on(tree, x, z, lift=0.0):
    at, normal, _, _ = tree.ray_cast(Vector((x, -6, z)), Vector((0, 1, 0)))
    return at - normal * lift * math.copysign(1, normal.y) if at else Vector((x, -.8, z))


FRONT = bare(head)


outline(head, .024)
FLAT = {}


def paint(color):
    if color not in FLAT:
        FLAT[color] = flat("flat " + color, color)
    return FLAT[color]


def patch(shape, mat, lift, name="patch", steps=8, sharp=False):
    """A flat shape lying on the face."""
    ring = [Vector(p) for p in shape] if sharp else [p for p in smooth_path([(*p, 0) for p in shape + shape[:1]], steps)[:-1]]
    ring = [Vector((p[0], p[1])) for p in ring]
    middle = sum(ring, Vector((0, 0))) / len(ring)
    verts, faces, n, deep = [on(FRONT, *middle, lift)], [], len(ring), 7
    for k in range(1, deep + 1):
        verts += [on(FRONT, *middle.lerp(p, k / deep), lift) for p in ring]
    for i in range(n):
        faces.append((0, 1 + i, 1 + (i + 1) % n))
        for k in range(deep - 1):
            a, b = 1 + k * n + i, 1 + k * n + (i + 1) % n
            faces.append((a, a + n, b + n, b))
    return mesh(name, verts, faces, mat, 0)


def stroke(points, color, lift=.012, name="stroke"):
    """A brush line on the face through (x, z, half width)."""
    path = smooth_path(points, 10)
    verts, faces = [], []
    for i, p in enumerate(path):
        way = (path[min(i + 1, len(path) - 1)] - path[max(i - 1, 0)]).to_2d().normalized()
        side = Vector((-way.y, way.x)) * max(p[2], .001)
        verts += [on(FRONT, p.x + side.x * k, p.y + side.y * k, lift) for k in (-1, 0, 1)]
    for i in range(len(path) - 1):
        a = i * 3
        faces += [(a, a + 1, a + 4, a + 3), (a + 1, a + 2, a + 5, a + 4)]
    return mesh(name, verts, faces, paint(color), 0)


# how far each eye is open, brows as (inner, middle, peak, outer) heights over the eye
MOODS = {
    "smirk": ((.74, 1.0), ((.20, .19, .20, .13), (.21, .30, .36, .26))),
    "grin": ((1.05, 1.05), ((.20, .29, .33, .23), (.20, .29, .33, .23))),
    "lost": ((1.12, 1.12), ((.36, .33, .27, .17), (.30, .28, .23, .14))),
    "fierce": ((.86, .86), ((.13, .20, .30, .27), (.13, .20, .30, .27))),
}
EYE_AT = (.365, -.19)
BIG = 1.22
UPPER = [(-.185, -.075), (-.12, .055), (.0, .130), (.115, .120), (.205, .040)]
LOWER = [(.165, -.075), (.06, -.135), (-.08, -.130)]


def inside(center, ring, rx, rz, count=40, turn=0.0):
    """An ellipse cut off where the eye ends."""
    made = []
    for i in range(count):
        a = 2 * math.pi * i / count
        way = Vector((math.cos(a) * rx, math.sin(a) * rz))
        reach = 1.0
        for p, q in zip(ring, ring[1:] + ring[:1]):
            e = q - p
            cross = way.x * e.y - way.y * e.x
            if abs(cross) < 1e-9:
                continue
            w = p - center
            t, u = (w.x * e.y - w.y * e.x) / cross, (w.x * way.y - w.y * way.x) / cross
            if t > 0 and 0 <= u <= 1:
                reach = min(reach, t)
        made.append(center + way * reach)
    return made


def eyes(mood, gaze, blink=1.0):
    made = []
    for i, s in enumerate((-1, 1)):
        wide = MOODS[mood][0][i] * blink
        place = lambda x, z: (EYE_AT[0] * s + x * BIG * s, EYE_AT[1] + z * BIG)
        upper = [place(x, z * wide if z > 0 else z) for x, z in UPPER]
        lower = [place(x, z) for x, z in LOWER]
        ring = [Vector((p[0], p[1])) for p in smooth_path([(*p, 0) for p in upper], 8) + smooth_path([(*p, 0) for p in [upper[-1], *lower, upper[0]]], 8)[1:-1]]
        made.append(patch(ring, paint("fffaf2"), .010, "white", sharp=True))
        c = Vector(place(-.004, -.006)) + Vector(gaze)
        glow = mood == "fierce"
        for rx, rz, dx, dz, color, lift in (
                (.128, .150, 0, 0, "3a0f1c", .013), (.110, .132, 0, 0, "ff5a1a" if glow else "b8380f", .016), (.098, .090, 0, -.036, "ffb01f", .019),
                (.066, .044, 0, -.072, "ffe98a", .022), (.044, .078, 0, .010, "fff2b0" if glow else "24101f", .025)):
            made.append(patch(inside(c + Vector((dx, dz)) * BIG, ring, rx * BIG, rz * BIG), paint(color), lift, "iris", sharp=True))
        shade = ring[:33] + [Vector((p.x, p.y - .045 * math.sin(math.pi * k / 32))) for k, p in reversed(list(enumerate(ring[:33])))]
        verts = [on(FRONT, *p, .028) for p in shade]
        made.append(mesh("lidshade", verts, [(k, k + 1, 64 - k, 65 - k) for k in range(32)], paint("7a4a68" if not glow else "8f1026"), 0))
        for dx, dz, r in ((-.048, .062, .036), (.050, -.060, .017)):  # both glints on the same side, as one lamp would
            made.append(patch(inside(c + Vector((dx, dz * min(1, wide))) * BIG, ring, r * BIG, r * 1.2 * BIG, 20), paint("ffffff"), .032, "glint", sharp=True))
        lash = [(*p, r) for p, r in zip(upper, (.012, .029, .038, .039, .026))] + [(*place(.232, .052 * wide), .003)]
        made.append(stroke(lash, "1d1024", .036, "lash"))
        made.append(stroke([(*place(.165, -.072), .013), (*place(.09, -.125), .008), (*place(.0, -.140), .002)], "1d1024", .036, "lash"))
        made.append(stroke([(*place(-.10, .115 * wide + .012), .001), (*place(.02, .185 * wide), .007), (*place(.15, .165 * wide), .002)], "b0605a", .012, "crease"))
    return made


WHITE, DARK, TONGUE = "fffaf2", "5a1426", "f0685e"


def face(mood, gaze=None, blink=1.0):
    """Everything that shows how he feels, as a list of parts to swap."""
    made = eyes(mood, {"smirk": (.052, .004), "lost": (-.02, .05)}.get(mood, (0, 0)) if gaze is None else gaze, blink)
    for s, heights in zip((-1, 1), MOODS[mood][1]):
        made += [stroke([(s * x, EYE_AT[1] + h, r) for x, h, r in zip((.12, .27, .47, .68), [h + .055 for h in heights], (.040, .062, .048, .003))], "1d1024", .030, "brow")]
    made += [stroke([(.022, -.425, .002), (.034, -.455, .016), (.004, -.475, .003)], "d98270", .010, "nose")]
    for s in (-1, 1):  # a flush of three quick strokes
        for k in range(3):
            x = s * (.44 + .065 * k)
            made += [stroke([(x - s * .015, -.425, .002), (x + s * .004, -.395, .008), (x + s * .022, -.365, .002)], "f0826e", .010, "flush")]

    if mood == "smirk":
        made += [stroke([(-.13, -.680, .002), (-.03, -.700, .011), (.10, -.690, .013), (.215, -.630, .012), (.262, -.580, .003)], "3a0f1c", .012, "mouth")]
        made += [patch([(.115, -.688), (.185, -.655), (.158, -.745)], paint("3a0f1c"), .013, "fang", sharp=True)]
        made += [patch([(.124, -.690), (.177, -.665), (.156, -.728)], paint(WHITE), .017, "fang", sharp=True)]
    elif mood in ("grin", "fierce"):
        z = -.02 if mood == "fierce" else 0
        mouth = [(-.215, -.590 + z), (-.10, -.620), (.03, -.628), (.15, -.610), (.265, -.545 + z), (.225, -.690), (.12, -.800), (0, -.830), (-.12, -.775), (-.19, -.68)]
        made += [patch([(x * 1.07 + .0, (y + .69) * 1.10 - .69) for x, y in mouth], paint("1d1024"), .010, "lips")]
        made += [patch(mouth, paint(DARK), .013, "mouth")]
        made += [patch([(-.10, -.755), (0, -.725), (.11, -.750), (.09, -.795), (0, -.815), (-.08, -.785)], paint(TONGUE), .017, "tongue")]
        made += [patch([(-.195, -.603 + z), (-.10, -.628), (.03, -.636), (.15, -.618), (.245, -.562 + z), (.215, -.628), (.14, -.668), (.03, -.680), (-.09, -.672), (-.17, -.645)], paint(WHITE), .018, "teeth")]
        for x, w in ((.165, .034), *(((-.125, .030),) if mood == "fierce" else ())):
            made += [patch([(x - w, -.655), (x + w, -.640), (x + .004, -.735)], paint(WHITE), .019, "fang", sharp=True)]
    else:
        made += [stroke([(-.12, -.700, .002), (-.06, -.672, .011), (.01, -.695, .012), (.08, -.672, .011), (.14, -.700, .002)], "3a0f1c", .012, "mouth")]
    return made


def mark(at, scale):
    shape = [(0, 1.1), (.10, .55), (.42, .60), (.34, .1), (.40, -.30), (0, -.75), (-.40, -.30), (-.34, .1), (-.42, .60), (-.10, .55)]
    patch([(at[0] + x * scale, at[1] + z * scale) for x, z in shape], paint("d9201c"), .012, "mark", 5)
    patch([(at[0] + x * scale * .45, at[1] - .025 + z * scale * .45) for x, z in shape], paint("ffc02e"), .016, "mark", 5)


mark((-.03, .265), .125)
for s in (-1, 1):
    ear = ball((s * .925, .06, -.20), (.07, .15, .22), SKIN, "ear")
    ear.rotation_euler = (.15, s * .25, s * -.55)
    tube([(s * .955, -.05, -.10, .004), (s * 1.0, -.055, -.13, .010), (s * .99, -.045, -.26, .004)], paint("c9705f"), line=0)
    bpy.ops.mesh.primitive_torus_add(location=(s * .96, -.02, -.50), rotation=(math.pi / 2, 0, s * .5), major_radius=.085, minor_radius=.018)
    bpy.context.object.data.materials.append(GOLD); outline(bpy.context.object, .014)


# ---- hair ------------------------------------------------------------------------
def scalp(lon, lat, r=1.0):
    """lon 0 is the face, lat 90 the crown, in degrees."""
    lon, lat = math.radians(lon), math.radians(lat)
    return skull(Vector((math.sin(lon) * math.cos(lat), -math.cos(lon) * math.cos(lat), math.sin(lat)))) * r


verts, faces, n, m = [], [], 72, 16
for i in range(n):
    lon = -180 + 360 * i / n
    low = 47 if abs(lon) < 50 else max(-42, 47 - (abs(lon) - 50) * 1.9)
    verts += [scalp(lon, low + (90 - low) * j / m, 1.06 if j else 1.0) for j in range(m + 1)]
for i in range(n):
    for j in range(m):
        a, b = i * (m + 1) + j, ((i + 1) % n) * (m + 1) + j
        faces.append((a, b, b + 1, a + 1))
mesh("cap", verts, faces, HAIR, .02, [.6] * len(verts))


def lock(stops, width, mat=HAIR, squeeze=.42):
    tuft([scalp(lon, lat, up) for lon, lat, up in stops], width, mat, squeeze, (0, .1, 0))


# the fringe: a few big blades, parted round the mark
for stops, w in ((((24, 78, 1.08), (-2, 58, 1.19), (-23, 33, 1.24), (-30, 3, 1.18)), .23),
                 (((10, 80, 1.08), (-24, 58, 1.18), (-45, 30, 1.22), (-55, -6, 1.19)), .24),
                 (((-20, 76, 1.08), (-48, 54, 1.16), (-66, 24, 1.17), (-70, -16, 1.16)), .20),
                 (((14, 76, 1.09), (6, 58, 1.21), (-6, 40, 1.24), (-13, 24, 1.20)), .12),
                 (((16, 78, 1.08), (22, 58, 1.20), (25, 34, 1.25), (15, 6, 1.20)), .20),
                 (((22, 78, 1.08), (36, 56, 1.18), (46, 30, 1.23), (45, -3, 1.20)), .23),
                 (((36, 76, 1.08), (56, 52, 1.16), (66, 24, 1.18), (68, -10, 1.16)), .20)):
    lock(stops, w)
for s in (-1, 1):  # blades by the ears, flicked out
    lock(((s * 60, 52, 1.05), (s * 73, 18, 1.15), (s * 77, -14, 1.17), (s * 70, -40, 1.16)), .15)
    lock(((s * 74, 48, 1.05), (s * 88, 14, 1.14), (s * 94, -16, 1.22), (s * 92, -22, 1.62)), .24, EMBER)
    lock(((s * 80, 40, 1.05), (s * 98, 4, 1.14), (s * 100, -26, 1.26), (s * 96, -34, 1.72)), .23, EMBER)
for i in range(13):  # the back, thrown out in points
    lon = 104 + i * 152 / 12
    out_ = 1.22 + .12 * (i % 3)
    lock(((lon, 46, 1.04), (lon, 10, 1.12), (lon + 4 * (i % 2 * 2 - 1), -24, 1.22), (lon + 9 * (i % 2 * 2 - 1), -40, out_ + .30)), .30, EMBER)
for i in range(22):  # drawn up to the knots
    s = 1 if i % 2 else -1
    lon = s * (14 + 7.6 * i)
    if abs(lon) > 60:
        lock(((lon, 30, 1.05), ((lon + s * 50) / 2 + s * 14, 52, 1.09), (s * 74, 64, 1.12)), .15, HAIR, .3)


LICKS = []  # the burning ends of the knots, and where each grows from


def knot(side, at, r):
    """A tied knot of hair whose ends stand up like flames."""
    at = Vector(at)
    axis = (at - Vector((side * .18, .05, .05))).normalized()
    u = axis.cross(Vector((0, 1, 0))).normalized(); v = axis.cross(u)
    ball(at, (r, r, r * .92), HAIR, "knot")
    for k in range(6):
        a0, pts = k * math.pi / 3, []
        for i in range(8):
            t = i / 7
            a, lat = a0 + side * t * 2.6, -1.1 + 2.3 * t
            pts.append((*(at + (u * math.cos(a) + v * math.sin(a)) * r * 1.02 * math.cos(lat) + axis * r * math.sin(lat)), r * (.36 * math.sin(math.pi * (.14 + .76 * t)) + .02)))
        tube(pts, HAIR, flat=.55, face=at, name="coil", line=.016)
    for a, lean, long in ((.3, .35, 1.0), (1.4, 1.0, .85), (2.5, .9, .95), (3.6, 1.1, .75), (4.6, .9, .9), (5.6, .8, .8)):
        out_ = u * math.cos(a) + v * math.sin(a)
        way = (axis + out_ * lean).normalized()
        p, up = at + axis * r * .55 + out_ * r * .35, Vector((side * -.10, 0, .30))
        LICKS.append((p, tuft([p, p + way * r * .8 * long, p + (way * 1.5 + up) * r * long, p + (way * 1.9 + up * 2.2 + Vector((side * .5, 0, 0))) * r * long], r * .52, EMBER, .7)))
    base = at - axis * r * .80
    for lift in (-.05, .04):
        cuff(base + axis * lift, axis, r * .80, r * .17, RED)
    return base, axis


for s, r in ((-1, .33), (1, .30)):
    base, axis = knot(s, (s * .64, .10, .98), r)
    p = base + Vector((s * .22, -.16, 0))
    ribbon([p, p + Vector((s * .28, -.04, .02)), p + Vector((s * .46, 0, -.20)), p + Vector((s * .74, 0, -.26)), p + Vector((s * .92, 0, -.52))], .075, RED, .5, .016)
    ribbon([p, p + Vector((s * .16, -.08, -.16)), p + Vector((s * .34, 0, -.42)), p + Vector((s * .36, 0, -.72))], .062, RED, .4, .016)

HEAD = list(scene.collection.objects)
neck = bpy.data.objects.new("neck", None)
neck.location = (0, .08, -.86)
scene.collection.objects.link(neck)
bpy.context.view_layer.update()
for o in HEAD:
    o.parent, o.matrix_parent_inverse = neck, neck.matrix_world.inverted()


# ---- body --------------------------------------------------------------------------
def lathe(rings, mat, name, around=48, line=.022):
    """Rings of (z, half width, half depth, x, y)."""
    path, verts, faces = smooth_path(rings, 8), [], []
    for z, w, deep, x, y in path:
        verts += [Vector((x + math.sin(a) * w, y - math.cos(a) * deep, z)) for a in [2 * math.pi * k / around for k in range(around)]]
    for i in range(len(path) - 1):
        for k in range(around):
            a, b = i * around + k, i * around + (k + 1) % around
            faces.append((a, b, b + around, a + around))
    faces += [tuple(range(around)), tuple(range(len(verts) - around, len(verts)))]
    return mesh(name, verts, faces, mat, line)


# A grip is how far each joint turns: four fingers of three, then the thumb (out, over the palm, bent), then the spread.
GRIPS = {
    "shaft": ((1.05, 1.45, .75),) * 4 + ((.55, .75, 1.0), 0),
    "spin": ((.02, .06, .04), (1.45, 1.6, 1.0), (1.5, 1.65, 1.0), (1.5, 1.6, 1.0), (.55, 1.0, 1.0), .05),
    "rim": ((.95, 1.2, .7),) * 4 + ((.7, .7, .6), 0),
    "open": ((.0, .10, .10), (.05, .12, .10), (.10, .16, .12), (.16, .20, .15), (1.0, .05, .15), .22),
    "fling": ((-.12, .05, .05), (.0, .15, .10), (.18, .30, .20), (.32, .45, .3), (1.0, .15, .1), .16),
    "cup": ((.30, .40, .25), (.38, .42, .28), (.40, .45, .30), (.36, .42, .30), (.95, .45, .2), .12),
    "seal": ((.0, .05, .03), (.0, .05, .03), (1.35, 1.6, 1.0), (1.4, 1.6, 1.0), (.45, 1.0, 1.0), 0),
}


def aim(way, palm):
    """Fingers along way, palm square to them."""
    way = Vector(way).normalized()
    palm = Vector(palm)
    return way, (palm - way * palm.dot(way)).normalized()


def hand(at, way, palm, grip, thumb, size=1.45):
    """Returns the palm, to be joined to the arm; the fingers stand on their own so ink runs between them."""
    at, side = Vector(at), way.cross(palm).normalized() * thumb
    spread = grip[5]
    place = lambda w, s_, p: at + (way * w + side * s_ + palm * p) * size
    bits = []
    for k, (reach, across) in enumerate(((.195, .070), (.208, .024), (.198, -.024), (.172, -.068))):
        bits.append(tube([(*place(-.02, across * .55, 0), .044 * size), (*place(reach * .55, across * .9, -.004), .047 * size), (*place(reach, across, 0), .041 * size)], SKIN, around=12, line=0))
        turn, p = 0, place(reach - .012, across, 0)
        base = (way + side * (1.5 - k) * spread * .8).normalized()
        long, fat = ((.092, .068, .050), (.102, .074, .052), (.095, .068, .050), (.074, .054, .044))[k], (.039, .040, .038, .034)[k]
        pts = [(*p, fat * size)]
        for j in range(3):
            turn += grip[k][j]
            dir_ = base * math.cos(turn) + palm * math.sin(turn)
            for t in (.5, 1):
                q = p + dir_ * long[j] * t * size
                pts.append((*q, fat * (1 - .09 * (j + t)) * size))
            p = p + dir_ * long[j] * size
        pts.append((*(p + dir_ * .020 * size), fat * .52 * size))
        tube(pts, SKIN, around=14, name="finger", steps=5, line=.015)
    out_, over, bent = grip[4]
    bits.append(tube([(*place(.0, .035, .01), .050 * size), (*place(.075, .068, .022), .056 * size), (*place(.13, .050, .02), .045 * size)], SKIN, around=12, line=0))
    p = place(.055, .072, .024)
    flat_ = way * math.cos(out_) + side * math.sin(out_)
    pts = [(*p, .046 * size)]
    for j, (step, fat) in enumerate(((.085, .043), (.070, .040), (.050, .034))):
        a = over * (.55 + .45 * min(j, 1))
        dir_ = flat_ * math.cos(a) + palm * math.sin(a)
        b = bent * j * .62
        dir_ = (dir_ * math.cos(b) - side * math.sin(b)).normalized()
        p = p + dir_ * step * size
        pts.append((*p, fat * size))
    pts.append((*(p + dir_ * .018 * size), .018 * size))
    tube(pts, SKIN, around=14, name="thumb", steps=6, line=.015)
    return bits


def held(wrist, way, palm):
    """Where a shaft lies in a closed hand."""
    return Vector(wrist) + way * .335 + palm * .115


def arm(shoulder, elbow, wrist, way, palm, grip, petals=True, thick=1.0):
    shoulder, elbow, wrist = map(Vector, (shoulder, elbow, wrist))
    s = 1 if shoulder.x > 0 else -1
    merge([tube([(*(shoulder - Vector((s * .16, 0, .02))), .15 * thick), (*shoulder, .165 * thick), (*shoulder.lerp(elbow, .5), .145 * thick), (*elbow, .115 * thick), (*elbow.lerp(wrist, .35), .125 * thick), (*wrist, .078 * thick), (*(wrist + way * .06), .075 * thick)], SKIN, around=20, line=0)]
          + hand(wrist + way * .05, way, palm, grip, -s, 1.45 * thick), .014, 5)
    up, fore = (elbow - shoulder).normalized(), (wrist - elbow).normalized()
    at = shoulder.lerp(elbow, .62)
    cuff(at, up, .150 * thick, .034 * thick, GOLD); cuff(at + up * .07, up, .143 * thick, .018 * thick, GOLD)
    for k in range(5):  # cloth wound round the wrist
        cuff(elbow.lerp(wrist, .50 + .10 * k), fore + Vector((0, 0, .12 * (-1) ** k)), (.118 - .008 * k) * thick, .036 * thick, RED)
    if petals:
        for turn, long in ((.50, .50), (-.62, .56), (-.08, .66)):
            out_ = Vector((s * .75, turn * 1.2 - .25, .55))
            petal(shoulder + Vector((-s * .10, turn * .14, .16 + (.03 if turn == -.08 else 0))), up + Vector((s * .35, turn * .45, .18)), out_, long, .25, .20)


def leg(hip, knee, ankle, toe):
    hip, knee, ankle, toe = map(Vector, (hip, knee, ankle, toe))
    shin = (ankle - knee).normalized()
    tube([(*hip, .30), (*hip.lerp(knee, .5), .315), (*knee, .265), (*knee.lerp(ankle, .28), .29), (*knee.lerp(ankle, .50), .20), (*knee.lerp(ankle, .56), .14)], NIGHT, around=28, name="trousers", line=.022)
    for k in range(5):
        cuff(knee.lerp(ankle, .54 + .085 * k), shin + Vector((.12 * (-1) ** k, 0, 0)), .135 - .009 * k, .038, RED)
    cuff(ankle - shin * .02, shin, .115, .028, GOLD)
    way = (toe - ankle).normalized()
    side = way.cross(Vector((0, 0, 1))).normalized() * (1 if hip.x < ankle.x else -1)  # towards the little toe
    side = side if side.x * (ankle.x - hip.x) > 0 else -side
    up = side.cross(way); up = up if up.z > 0 else -up
    ball_ = toe - way * .06
    foot = [tube([(*knee.lerp(ankle, .8), .09), (*ankle, .098), (*(ankle - up * .07 - way * .03), .10)], SKIN, around=16, line=0),
            tube([(*(ankle - way * .11 - up * .09), .085), (*(ankle + way * .05 - up * .05), .115), (*(ball_ - side * .070), .078)], SKIN, around=20, line=0),
            tube([(*(ankle - up * .08), .095), (*(ball_ + side * .020), .074)], SKIN, around=16, line=0),
            tube([(*(ankle - up * .10), .080), (*(ball_ + side * .115 - way * .03), .060)], SKIN, around=16, line=0)]
    # each toe starts deep in the foot at the foot's own thickness, so the skin runs on without a seam
    for across, long, fat in ((-.104, .165, .050), (-.012, .168, .032), (.060, .148, .030), (.126, .122, .028), (.186, .094, .026)):
        root = ball_ + side * across * .82 - up * .012 + way * (.01 - .16 * max(0, across))
        ahead = (way + side * (across - .03) * 1.3).normalized()
        tip = root + ahead * long
        foot.append(tube([(*(root - ahead * .10 + up * .004), .056), (*root, max(fat * 1.05, .034)), (*(root + ahead * long * .5 + up * .014), fat * .86), (*(tip - ahead * fat * .3), fat), (*(tip + ahead * fat * .45 - up * .008), fat * .72)], SKIN, around=16, steps=6, line=0))
    merge(foot, .0075, 6, .014)


def torso(sway=0.0):
    """Chest over hips; sway pushes the hips to one side."""
    tube([(0, .08, -.80, .19), (0, .08, -1.05, .175), (0, .06, -1.30, .20)], SKIN, around=24)
    chest = lathe([(-1.16, .24, .19, 0, .06), (-1.27, .46, .25, 0, .05), (-1.42, .57, .31, 0, .04), (-1.80, .55, .34, sway * .1, .02), (-2.20, .43, .28, sway * .5, .02), (-2.55, .43, .29, sway * .9, .02), (-2.75, .47, .31, sway, .02)], CREAM, "tunic")
    front = bare(chest)

    def band(points, mat, r, lift_=.0):
        tube([(*on(front, x + sway * max(0, min(1, (-1.75 - z) / .9)), z, lift_), r) for x, z in points], mat, flat=.35, name="trim", line=.014, face=(0, .1, -1.8))
    band([(-.24, -1.20), (-.12, -1.45), (.02, -1.66)], RED, .075, .02)
    band([(.25, -1.20), (.10, -1.50), (-.10, -1.80), (-.30, -2.12), (-.37, -2.40)], RED, .080, .03)
    band([(.17, -1.20), (.03, -1.48), (-.17, -1.78), (-.36, -2.06)], GOLD, .024, .03)
    tube([(math.sin(a) * .33, .05 - math.cos(a) * .27, -1.24 - .10 * math.cos(a), .045) for a in [i * 2 * math.pi / 20 for i in range(21)]], GOLD, name="collar", steps=4)
    ball((0, -.25, -1.42), (.10, .06, .10), GOLD, "locket"); ball((0, -.30, -1.42), (.05, .035, .05), JADE, "stone", line=.012)
    lathe([(-2.62, .46, .32, sway, .02), (-2.85, .52, .36, sway, .02), (-3.10, .50, .35, sway, .02), (-3.30, .30, .26, sway, .02)], NIGHT, "hips")
    # two rows of petals for a skirt of armor, open in front
    for z, count, long, wide, start in ((-2.62, 9, .86, .27, 26), (-2.60, 8, .60, .25, 42)):
        for k in range(count):
            a = math.radians(start + (360 - 2 * start) * k / (count - 1))
            out_ = Vector((math.sin(a), -math.cos(a), 0))
            petal((sway + out_.x * .43, .02 + out_.y * .31, z), Vector((out_.x * .42, out_.y * .42, -1)), out_ + Vector((0, 0, .3)), long, wide, .26)
    for dz, r in ((-.09, .060), (0, .066), (.09, .060)):
        tube([(sway + math.sin(a) * .47, .02 - math.cos(a) * .345, -2.58 + dz + .012 * math.sin(3 * a), r) for a in [i * 2 * math.pi / 24 for i in range(25)]], SASH, flat=.7, name="belt", steps=3)
    x = sway + .10
    ball((x, -.37, -2.58), (.115, .08, .11), GOLD, "clasp")
    ball((x, -.44, -2.58), (.06, .04, .055), JADE, "stone", line=.012)
    ribbon([(x, -.38, -2.64), (x + .08, -.52, -2.95), (x - .02, -.56, -3.30), (x + .14, -.55, -3.72), (x + .06, -.52, -4.05)], .12, SASH, .3)
    ribbon([(x, -.38, -2.64), (x - .10, -.50, -2.90), (x - .08, -.55, -3.18), (x - .22, -.53, -3.50)], .10, SASH, .3)


# ---- what he carries -----------------------------------------------------------------
def hoop(at, normal, big, r=.075, turn=0.0):
    """The ring: heavy gold, a groove round it, marks cut in the face."""
    at, normal = Vector(at), Vector(normal).normalized()
    u = normal.cross(Vector((0, .2, 1))).normalized(); v = normal.cross(u)
    verts, faces, n, m = [], [], 128, 20
    for i in range(n):
        a = 2 * math.pi * i / n
        out_ = u * math.cos(a) + v * math.sin(a)
        for k in range(m):
            b = 2 * math.pi * k / m
            verts.append(at + out_ * (big + math.cos(b) * r) + normal * math.sin(b) * r * .8)
    for i in range(n):
        for k in range(m):
            faces.append((i * m + k, i * m + (k + 1) % m, ((i + 1) % n) * m + (k + 1) % m, ((i + 1) % n) * m + k))
    o = mesh("hoop", verts, faces, GOLD, max(.018, r * .22))
    front = normal if normal.y < 0 else -normal
    for i in range(12):
        a = 2 * math.pi * i / 12 + turn
        spots = [at + (u * math.cos(a + d) + v * math.sin(a + d)) * (big + e * r) + front * r * .84 for d, e in ((-.07, -.1), (-.02, .28), (.03, -.28), (.08, .1))]
        tube([(*p, r * .10) for p in spots], paint("8f3a12"), name="mark", line=0)
    return o


FIRE = [flat("fire%d" % i, c) for i, c in enumerate(("e02a1c", "ff7a1a", "ffc02e", "fff0a0"))]
SCORCH = ink("scorch", "8f1026")


def tongue(points, width, level):
    o = tuft(points, width, FIRE[level], .35, line=0, root=.05)
    if level == 0:
        o.data.materials.append(SCORCH)
        m = o.modifiers.new("line", "SOLIDIFY")
        m.thickness, m.offset, m.use_flip_normals, m.use_rim, m.material_offset = .022, 1, True, False, 1
    return o


def fire(at, way, long, wide, count=5, spread=.5):
    """A burst of flames from at towards way, hot in the middle."""
    at, way = Vector(at), Vector(way).normalized()
    side = way.cross(Vector((0, -1, 0))).normalized()
    for level, (l, w) in enumerate(((1, 1), (.74, .72), (.50, .48))):
        for k in range(count):
            u = 2 * k / (count - 1) - 1 if count > 1 else 0
            tall = long * l * (1 - .55 * abs(u)) * random.uniform(.85, 1.1)
            root = at + side * u * wide * w * .55 + Vector((0, -.05 * level, 0))
            bend = side * wide * .35 * (-1) ** k
            tongue([root - way * wide * .3, root + way * tall * .35 + side * u * spread * tall * .25 + bend * .5, root + way * tall * .7 + side * u * spread * tall * .4 - bend * .5, root + way * tall + side * u * spread * tall * .35 + bend * .4], wide * .62 * w, level)


def wheel(at, r=.52, yaw=.55, drift=1, spin=0.0, burn=1.0):
    """A fire wheel: spoked gold, with flames streaming back round the rim."""
    at = Vector(at)
    normal = Vector((math.sin(yaw), -math.cos(yaw), 0))
    flat_, up = Vector((math.cos(yaw), math.sin(yaw), 0)), Vector((0, 0, 1))
    spin *= -drift
    hoop(at, normal, r, .070 * r / .52, spin)
    hoop(at, normal, r * .36, .040 * r / .52, spin)
    ball(at, .10 * r / .52, GOLD, "hub", 24)
    for k in range(6):
        a = k * math.pi / 3 + .3 + spin
        way = flat_ * math.cos(a) + up * math.sin(a)
        petal(at + way * .08, way, normal, r * .86, .085 * r / .52, .05, GOLD)
    for level, long, wide, count in ((0, 1.0, .19, 11), (1, .70, .14, 11), (2, .42, .09, 11)) if burn > .05 else ():
        for k in range(count):
            a = 2 * math.pi * k / count + .12 * level + spin * .8
            far = long * (.72 + .38 * ((k * 7) % 5) / 4) * r * 1.35 * burn
            pts = []
            for i in range(5):
                b = a + drift * i * .22
                p = at + (flat_ * math.cos(b) + up * math.sin(b)) * (r - .02 + far * (i / 4) ** 1.2) - normal * (.30 - .09 * level)
                pts.append(p + Vector((0, 0, .10 * r * (i / 4) ** 2)))
            tongue(pts, wide * r / .52 * (.4 + .6 * burn), level)


def spear(low, high, tick=0):
    """The fire-tipped spear."""
    low, high = Vector(low), Vector(high)
    way = (high - low).normalized()
    side = way.cross(Vector((0, -1, 0))).normalized()
    front = side.cross(way).normalized()
    front = front if front.y < 0 else -front
    tube([(*low, .045), (*low.lerp(high, .5), .045), (*high, .045)], NIGHT, name="shaft")
    for t in (0, .03, .93, .97, 1):
        p = low.lerp(high, t)
        cuff(p, way, .045, .034, GOLD)
    for k in range(9):  # red horsehair under the blade
        a = 2 * math.pi * k / 9
        out_ = side * math.cos(a) + front * math.sin(a)
        p = low.lerp(high, .97)
        tuft([p, p + out_ * .16 - way * .10, p + out_ * .22 - way * .34, p + out_ * .14 - way * .60], .07, RED, .7)
    blade = [p for p in smooth_path([(.05, 0, 0), (.13, .10, 0), (.25, .26, 0), (.17, .44, 0), (.18, .62, 0), (.11, .88, 0), (0, 1.25, 0)], 6)]
    for half, color in ((-1, "fff4e0"), (1, "f0a04a")):
        verts = []
        for x, z, _ in blade:
            verts += [high + side * half * x * side.x / abs(side.x) + way * (z + .04), high + way * (z + .04) + front * .05]
        o = mesh("blade", verts, [(2 * i, 2 * i + 1, 2 * i + 3, 2 * i + 2) for i in range(len(blade) - 1)], paint(color), 0)
        m = o.modifiers.new("t", "SOLIDIFY"); m.thickness, m.offset = .02, 0
        outline(o, .020)
    random.seed(9 + tick // 2)
    fire(high + way * .25 + Vector((0, .15, 0)), way + Vector((0, 0, .5)), 1.55, .26, 5, .7)


# ---- poses ------------------------------------------------------------------------------
# Every pose has the same shape, so two of them can be mixed. An arm is (shoulder, elbow, wrist, way the
# fingers go, way the palm looks, grip), his right first. The spear is (its slant, length below, length above).
def pose_(**changes):
    return {**POSES["stand"], **changes}


POSES = {}
POSES["stand"] = {
    "sway": .16, "tilt": -9, "turn": 0, "nod": 0,
    "legs": (((-.10, .02, -3.05), (-.50, -.16, -4.06), (-.80, .10, -5.08), (-1.00, -.26, -5.27)),
             ((.42, .02, -3.05), (.62, -.16, -4.10), (.62, .10, -5.16), (.80, -.28, -5.35))),
    "arms": (((-.62, .05, -1.45), (-1.12, .06, -2.02), (-1.44, -.24, -1.60), (-1, 0, .1), (0, -1, 0), GRIPS["shaft"]),
             ((.62, .05, -1.38), (1.20, .04, -1.76), (1.56, -.34, -1.26), (.12, -.06, 1), (-.25, -1, 0), GRIPS["spin"])),
    "spear": ((-.07, 0, 1), 3.75, 2.15),
    "hoop": ((1.66, -.44, -.03), (.32, -1, .16), .56), "ring": 1.0, "roll": 0.0,
    "cloth": (((-.30, .42, -1.30), (-.95, .62, -.95), (-1.75, .66, -1.50), (-2.05, .5, -2.5), (-1.55, .45, -3.3), (-1.95, .4, -4.2), (-2.55, .35, -4.35), (-2.7, .3, -5.0)),
              ((.20, .42, -1.30), (.95, .65, -1.0), (1.60, .66, -1.75), (2.05, .5, -2.6), (1.60, .45, -3.3), (2.05, .4, -4.0), (2.75, .35, -3.7), (3.0, .3, -3.0))),
    "wave": 0.0, "wheels": 0.0, "burn": 1.0, "spin": 0.0, "rage": 0.0,
}
POSES["show"] = pose_(  # the ring held high
    sway=-.04, tilt=6, turn=10, nod=-6,
    legs=(((-.26, .02, -3.05), (-.64, -.20, -4.04), (-.92, .10, -5.06), (-1.12, -.26, -5.25)),
          ((.24, .02, -3.05), (.58, -.24, -4.06), (.74, .10, -5.12), (.94, -.28, -5.31))),
    arms=(((-.62, .05, -1.45), (-1.18, .10, -1.98), (-1.52, -.20, -1.54), (-1, 0, .1), (0, -1, 0), GRIPS["shaft"]),
          ((.62, .05, -1.32), (1.22, .02, -1.02), (1.52, -.22, -.38), (.10, -.06, 1), (-.25, -1, 0), GRIPS["spin"])),
    spear=((-.16, 0, 1), 3.3, 2.15), hoop=((1.61, -.32, .87), (.20, -1, .10), .58), roll=1.0)
POSES["wind"] = pose_(  # drawn back across himself
    sway=-.16, tilt=5, turn=22,
    legs=(((-.42, .02, -3.05), (-.98, -.36, -3.92), (-1.12, .10, -4.92), (-1.34, -.24, -5.10)),
          ((.10, .02, -3.05), (.52, -.40, -3.98), (.86, .08, -4.98), (1.10, -.26, -5.16))),
    arms=(((-.62, .08, -1.45), (-1.18, .26, -1.86), (-1.62, .10, -1.42), (-1, 0, .1), (0, -1, 0), GRIPS["shaft"]),
          ((.58, -.02, -1.48), (.72, -.62, -2.02), (.10, -.92, -1.72), (-1, -.15, .05), (0, .5, -1), GRIPS["rim"])),
    spear=((-.34, .05, 1), 2.6, 2.3),
    hoop=((-.62, -1.12, -1.66), (.10, -.80, .62), .56), roll=-1.2,
    cloth=(((-.30, .42, -1.30), (-.90, .66, -1.1), (-1.60, .66, -1.9), (-1.75, .5, -2.8), (-1.35, .45, -3.5), (-1.75, .4, -4.3), (-2.25, .35, -4.5), (-2.5, .3, -5.0)),
           ((.20, .42, -1.30), (.95, .65, -1.2), (1.45, .66, -2.0), (1.35, .5, -2.9), (.95, .45, -3.5), (1.35, .4, -4.2), (1.95, .35, -4.2), (2.3, .3, -3.7))))
POSES["throw"] = pose_(  # let go
    sway=-.10, tilt=7, turn=8,
    legs=(((-.38, .02, -3.05), (-.95, -.30, -3.90), (-1.40, .12, -4.88), (-1.62, -.20, -5.07)),
          ((.18, .02, -3.05), (.86, -.38, -3.84), (1.42, -.02, -4.80), (1.66, -.36, -4.97))),
    arms=(((-.62, .05, -1.42), (-1.22, .22, -1.66), (-1.74, .02, -1.30), (-1, 0, .15), (0, -1, 0), GRIPS["shaft"]),
          ((.62, .05, -1.42), (1.25, -.18, -1.18), (1.88, -.45, -.98), (1, -.15, .28), (.1, -1, -.25), GRIPS["fling"])),
    spear=((-.62, .05, 1), 2.3, 2.1),
    hoop=((2.9, -.5, -.6), (.10, -1, .16), .56), ring=0.0, roll=1.6,
    cloth=(((-.35, .42, -1.30), (-1.1, .6, -1.9), (-1.9, .5, -1.6), (-2.4, .4, -2.3), (-2.9, .3, -1.9), (-3.3, .3, -2.4), (-3.7, .2, -2.2), (-4.0, .2, -2.6)),
           ((-.25, .46, -1.35), (-.9, .6, -2.5), (-1.6, .5, -2.9), (-2.0, .4, -3.4), (-2.6, .3, -3.2), (-3.0, .3, -3.7), (-3.4, .2, -3.5), (-3.7, .2, -3.9))))
POSES["crouch"] = pose_(
    sway=.04, tilt=0, turn=6, nod=8,
    legs=(((-.26, .02, -3.05), (-.95, -.55, -3.55), (-.72, .05, -4.42), (-.92, -.30, -4.60)),
          ((.30, .02, -3.05), (.98, -.55, -3.60), (.80, .05, -4.46), (1.00, -.30, -4.64))),
    arms=(((-.62, .05, -1.45), (-1.16, .10, -2.04), (-1.52, -.26, -1.72), (-1, 0, .1), (0, -1, 0), GRIPS["shaft"]),
          ((.62, .05, -1.42), (1.20, .22, -1.98), (1.52, -.02, -2.40), (.5, -.2, -1), (-1, -.4, 0), GRIPS["open"])),
    spear=((-.42, 0, 1), 2.4, 2.2), hoop=((1.70, -.44, -.36), (.32, -1, .16), .56), ring=0.0)
POSES["ride"] = pose_(
    sway=.04, tilt=-5, turn=0,
    legs=(((-.22, .02, -3.05), (-.86, -.48, -3.45), (-.72, .02, -4.30), (-.92, -.30, -4.46)),
          ((.30, .02, -3.05), (.74, -.42, -3.72), (1.08, .10, -4.55), (1.30, -.22, -4.72))),
    arms=(((-.62, .05, -1.42), (-1.20, .10, -1.72), (-1.56, -.28, -1.30), (-1, 0, .1), (0, -1, 0), GRIPS["shaft"]),
          ((.62, .05, -1.42), (1.18, -.02, -1.84), (1.55, -.36, -1.38), (.12, -.06, 1), (-.25, -1, 0), GRIPS["spin"])),
    spear=((-.46, .10, 1), 2.35, 2.0), hoop=((1.66, -.44, -.15), (.32, -1, .16), .56),
    cloth=(((-.30, .42, -1.30), (-1.0, .7, -1.0), (-1.8, .6, -1.9), (-2.3, .5, -1.8), (-2.6, .4, -2.5), (-3.0, .3, -2.4), (-3.3, .3, -3.0), (-3.7, .3, -3.0)),
           ((.20, .42, -1.30), (1.0, .7, -1.0), (1.75, .6, -2.0), (2.3, .5, -2.1), (2.45, .4, -2.8), (2.9, .3, -2.9), (3.1, .3, -3.5), (3.5, .3, -3.6))),
    wheels=1.0)
POSES["storm"] = pose_(  # three heads and six arms, as the old stories have him in a rage
    sway=0.0, tilt=0,
    legs=(((-.26, .02, -3.05), (-.92, -.46, -3.50), (-.84, .04, -4.36), (-1.04, -.28, -4.52)),
          ((.26, .02, -3.05), (.92, -.46, -3.50), (.84, .04, -4.36), (1.04, -.28, -4.52))),
    arms=(((-.62, .10, -1.36), (-1.42, .10, -1.10), (-2.02, -.30, -.50), (-1, 0, .2), (0, -1, 0), GRIPS["shaft"]),
          ((.62, .10, -1.36), (1.42, .10, -1.10), (2.04, -.30, -.50), (.12, -.06, 1), (-.25, -1, 0), GRIPS["spin"])),
    spear=((-.16, 0, 1), 2.1, 1.75), hoop=((2.14, -.40, .76), (.25, -1, .1), .58),
    cloth=(((-.25, .5, -1.30), (-1.1, .8, -2.2), (-2.1, .7, -2.3), (-2.5, .6, -3.3), (-2.0, .5, -4.0), (-2.5, .4, -4.8), (-3.0, .35, -4.7), (-3.4, .3, -4.2)),
           ((.25, .5, -1.30), (1.1, .8, -2.2), (2.1, .7, -2.3), (2.5, .6, -3.3), (2.0, .5, -4.0), (2.5, .4, -4.8), (3.0, .35, -4.7), (3.4, .3, -4.2))),
    wheels=1.0, rage=1.0)
# the four arms that come with the rage
MORE = [((s * .62, .16, -1.50), (s * 1.32, .16, -1.76), (s * 1.96, -.20, -1.98), (s, -.35, .12), (0, -.35, 1), GRIPS["cup"]) for s in (-1, 1)]
SEAL = [((s * .60, .02, -1.52), (s * .98, -.28, -2.16), (s * .34, -.72, -2.10), (-s * .42, -.10, 1), (-s, .1, -.4), GRIPS["seal"]) for s in (-1, 1)]


def mixed(a, b, t):
    if isinstance(a, dict):
        return {k: mixed(a[k], b[k], t) for k in a}
    if isinstance(a, tuple):
        return tuple(mixed(p, q, t) for p, q in zip(a, b))
    return a + (b - a) * t


def body(p, tick=0):
    """Everything below the chin, for one moment."""
    random.seed(4 + tick // 2)
    rage = p["rage"]
    torso(p["sway"])
    for one in p["legs"]:
        leg(*one)
    for i, (shoulder, elbow, wrist, way, palm, grip) in enumerate(p["arms"]):
        way, palm = aim(way, palm)
        if i == 0:  # the hand closes square to the shaft
            shaft = Vector(p["spear"][0]).normalized()
            way = (way - shaft * way.dot(shaft)).normalized()
            palm = shaft.cross(way)
            at = held(wrist, way, palm)
            spear(at - shaft * p["spear"][1], at + shaft * p["spear"][2], tick=tick)
        arm(shoulder, elbow, wrist, way, palm, grip)
    if p["ring"] > .5:
        hoop(p["hoop"][0], p["hoop"][1], p["hoop"][2], turn=p["roll"])
    for path in p["cloth"]:
        ribbon([(x + .05 * math.sin(p["wave"] + i * 1.3) * i / 3, y, z + .09 * math.sin(p["wave"] * 1.0 + i * .9) * i / 3) for i, (x, y, z) in enumerate(path)], .24, SASH, .9)
    if p["wheels"] > .08:
        for (_, _, ankle, toe), yaw in zip(p["legs"], (.55, .55 - 1.10 * rage)):
            r_ = .52 * p["wheels"]
            foot = (Vector(ankle) + Vector(toe)) / 2
            wheel((foot.x, foot.y + .20, min(ankle[2], toe[2]) - .13 - r_), r_, yaw, -1 if rage > .5 and foot.x < 0 else 1, p["spin"], p["burn"])
    if rage > .04:
        for shoulder, elbow, wrist, way, palm, grip in MORE + SEAL:
            way, palm = aim(way, palm)
            root = Vector(shoulder)
            arm(root, root.lerp(Vector(elbow), rage), root.lerp(Vector(wrist), rage), way, palm, grip, False, .35 + .65 * rage)
        for s in (-1, 1):
            fire((s * 2.30, -.32, -1.74), (s * .15, 0, 1), .95 * rage, .22 * rage)


def head_(p, mood, gaze=None, blink=1.0):
    """Turns and lights the head, and sets the face; the rage brings two more."""
    rage = p["rage"]
    neck.rotation_euler = (math.radians(p["nod"]), math.radians(p["tilt"]), math.radians(p["turn"]))
    recolor(HAIR, HAIR_CALM, HAIR_WILD, rage); recolor(EMBER, EMBER_CALM, EMBER_WILD, rage)
    for (root, o), rest in zip(LICKS, LICK_REST):
        o.data.vertices.foreach_set("co", [c for v in rest for c in root + (v - root) * (1 + .55 * rage)])
        o.data.update()
    parts = face(mood, gaze, blink)
    for o in parts:
        o.parent, o.matrix_parent_inverse = neck, Matrix.Translation(-neck.location)
    if rage > .04:
        for s in (-1, 1):  # his other two faces look left and right
            other = bpy.data.objects.new("other", None)
            other.location = neck.location + Vector((s * 1.06 * rage, .75, .42 * rage))
            other.rotation_euler = (0, math.radians(s * 16 * rage), math.radians(s * 48 * rage))
            other.scale = (.55 + .33 * rage,) * 3
            scene.collection.objects.link(other)
            for o in HEAD + parts:
                twin = o.copy()
                scene.collection.objects.link(twin)
                twin.parent = other


LICK_REST = [[v.co.copy() for v in o.data.vertices] for _, o in LICKS]
KEEP = {o.name for o in scene.collection.objects}


def clear():
    """Takes away what the last frame made."""
    for o in [o for o in scene.collection.objects if o.name not in KEEP]:
        data = o.data
        bpy.data.objects.remove(o)
        if data and not data.users:
            bpy.data.meshes.remove(data)


# ---- films ------------------------------------------------------------------------------
# frame: (pose, mood); between two of these he eases from one to the other
FILMS = {
    "throw": (32, {0: ("stand", "smirk"), 7: ("show", "grin"), 9: ("show", "grin"), 17: ("wind", "smirk"), 19: ("wind", "smirk"), 23: ("throw", "grin"), 31: ("throw", "grin")}),
    "ride": (36, {0: ("throw", "grin"), 4: ("crouch", "smirk"), 10: ("ride", "grin"), 20: ("ride", "grin"), 29: ("storm", "fierce"), 35: ("storm", "fierce")}),
}


def moment(film, i):
    keys = sorted(film[1])
    a = max(k for k in keys if k <= i)
    b = min((k for k in keys if k > i), default=a)
    t = (i - a) / (b - a) if b > a else 0
    t = t * t * (3 - 2 * t)
    now = mixed(POSES[film[1][a][0]], POSES[film[1][b][0]], t)
    return now, film[1][a if t < .5 else b][1]


if STILL:
    for o in HEAD:
        bpy.data.objects.remove(o)
if pose == "ring":  # the logo: the ring with the cloth through it
    hoop((0, 0, 0), (.10, -1, .12), 1.0, .15)
    ribbon([(-1.75, .10, -.62), (-1.30, -.28, -.30), (-.86, -.34, -.62), (-.40, .0, -.30), (.05, .30, -.05), (.52, .22, .40), (.86, -.26, .52), (1.22, -.36, .30), (1.70, -.1, .72)], .26, SASH, .4)
if pose == "wheel":
    wheel((0, 0, 0), 1.0, 0.0)
if pose == "hoop":
    hoop((0, 0, 0), (0, -1, 0), 1.0, .11)

# ---- camera ---------------------------------------------------------------------------
cam = bpy.data.objects.new("cam", bpy.data.cameras.new("cam"))
mid, wide = {"stand": ((.10, 0, -1.75), 8.4), "throw": ((-.75, 0, -1.70), 8.2), "ride": ((-.05, 0, -2.25), 9.3), "storm": ((0, 0, -1.80), 10.3), "head": ((0, 0, .22), 3.9),
             "ring": ((0, 0, 0), 3.7), "hoop": ((0, 0, 0), 2.4), "wheel": ((0, 0, 0), 5.2), "film:throw": ((-.35, 0, -1.75), 8.6), "film:ride": ((0, 0, -1.80), 10.3)}[pose]
mid = Vector(mid)
cam.location = mid + Vector((0, -24, .3))
cam.data.sensor_width, cam.data.lens = 36, 36 * 24 / wide
cam.rotation_euler = (mid - cam.location).to_track_quat("-Z", "Y").to_euler()
scene.collection.objects.link(cam)
KEEP.add(cam.name)
scene.camera = cam
r = scene.render
r.engine = "CYCLES"
r.film_transparent = True
r.resolution_x = r.resolution_y = size
scene.cycles.samples = samples
scene.cycles.use_denoising = False
scene.cycles.transparent_max_bounces = 128
scene.cycles.max_bounces = 0
scene.view_settings.view_transform = "Standard"


def shoot(name):
    r.filepath = name
    bpy.ops.render.render(write_still=True)


if pose.startswith("film:"):
    film = FILMS[pose[5:]]
    first, last = map(int, mood.split(":"))
    for i in range(first, min(last + 1, film[0])):
        clear()
        now, feels = moment(film, i)
        now["wave"], now["spin"] = i * .42, i * .30
        now["roll"] += i * .28
        if pose == "film:throw":
            now["ring"] = i <= 20
            if 9 < i < 17:  # the ring goes round in front of his face
                out_ = -.9 * math.sin(math.pi * (i - 9) / 8)
                near = lambda p: (p[0], p[1] + out_, p[2])
                at, *rest = now["hoop"]
                now["hoop"] = (near(at), *rest)
                shoulder, elbow, wrist, *rest = now["arms"][1]
                now["arms"] = (now["arms"][0], (shoulder, (elbow[0], elbow[1] + out_ * .6, elbow[2]), near(wrist), *rest))
        else:
            now["ring"], now["burn"] = i > 9, min(1, max(0, (i - 4) / 6))
        body(now, i)
        head_(now, feels, blink=.12 if (pose, i) in (("film:throw", 3), ("film:ride", 16)) else 1)
        shoot(f"{out}/{i:02}.png")
elif looks:
    for i, (yaw, nod) in enumerate(tuple(map(float, look.split(","))) for look in looks):
        clear()  # the eyes run ahead of the head
        head_({"rage": 0, "tilt": 0, "turn": yaw, "nod": nod}, mood, (yaw / 34 * .06, -nod / 16 * .045))
        shoot(out.replace(".png", f"-{i}.png"))
else:
    if pose in POSES:
        body(POSES[pose])
    if not STILL:
        head_(POSES.get(pose, {"rage": 0, "tilt": 0, "turn": 0, "nod": 0}), mood)
    shoot(out)
