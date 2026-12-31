"""Builds our own neZha in Blender and renders him.

blender -b --factory-startup -P nezha.py -- <pose> <mood> <size> <samples> <out.png> [yaw,pitch ...]

Poses: stand, throw, ride, head, ring, hoop, wheel. Moods: smirk, grin, lost.
With yaw,pitch pairs it renders one picture for each, named out-0.png and on.
"""
import math
import random
import sys

import bpy
from mathutils import Vector

pose, mood, size, samples, out, *looks = sys.argv[sys.argv.index("--") + 1:]
size, samples = int(size), int(samples)
random.seed(4)
bpy.ops.wm.read_factory_settings(use_empty=True)
scene = bpy.context.scene


def srgb(code):
    parts = [int(code[i:i + 2], 16) / 255 for i in (0, 2, 4)]
    return (*[c / 12.92 if c < .04045 else ((c + .055) / 1.055) ** 2.4 for c in parts], 1)


def material(name, color, rough=.5, sss=0, metal=0, coat=0, sheen=0, emit=0):
    m = bpy.data.materials.new(name)
    m.use_nodes = True
    b = m.node_tree.nodes["Principled BSDF"]
    b.inputs["Base Color"].default_value = srgb(color)
    b.inputs["Roughness"].default_value = rough
    b.inputs["Metallic"].default_value = metal
    b.inputs["Subsurface Weight"].default_value = sss
    b.inputs["Subsurface Radius"].default_value = (.12, .04, .02)
    b.inputs["Coat Weight"].default_value = coat
    b.inputs["Sheen Weight"].default_value = sheen
    if emit:
        b.inputs["Emission Color"].default_value = srgb(color)
        b.inputs["Emission Strength"].default_value = emit
    return m


SKIN = material("skin", "f7bd95", .46, sss=.3)
HAIR = material("hair", "1c1211", .46)


def strands(m):
    nodes, links = m.node_tree.nodes, m.node_tree.links
    where, scale, grain, bump = (nodes.new("ShaderNode" + n) for n in ("TexCoord", "Mapping", "TexNoise", "Bump"))
    scale.inputs["Scale"].default_value = (34, 34, 3)
    grain.inputs["Detail"].default_value = 3
    bump.inputs["Strength"].default_value = .35
    bump.inputs["Distance"].default_value = .02
    links.new(where.outputs["Object"], scale.inputs[0]); links.new(scale.outputs[0], grain.inputs[0])
    links.new(grain.outputs[0], bump.inputs["Height"]); links.new(bump.outputs[0], nodes["Principled BSDF"].inputs["Normal"])


def blushing():
    m = material("face", "f7bd95", .46, sss=.3)
    nodes, links = m.node_tree.nodes, m.node_tree.links
    where = nodes.new("ShaderNodeTexCoord")
    color = None
    for at, reach, much in (((-.52, -.68, -.36), .34, .60), ((.52, -.68, -.36), .34, .60), ((0, -.98, -.28), .16, .45), ((-1.15, 0, -.13), .3, .5), ((1.15, 0, -.13), .3, .5)):
        far, soft, mix = nodes.new("ShaderNodeVectorMath"), nodes.new("ShaderNodeMapRange"), nodes.new("ShaderNodeMix")
        far.operation, far.inputs[1].default_value = "DISTANCE", at
        soft.interpolation_type = "SMOOTHERSTEP"
        soft.inputs["From Min"].default_value, soft.inputs["From Max"].default_value = 0, reach
        soft.inputs["To Min"].default_value, soft.inputs["To Max"].default_value = much, 0
        mix.data_type = "RGBA"
        a, b = [s for s in mix.inputs if s.type == "RGBA"]
        a.default_value, b.default_value = srgb("f7bd95"), srgb("ee6a4e")
        links.new(where.outputs["Object"], far.inputs[0]); links.new(far.outputs["Value"], soft.inputs[0])
        links.new(soft.outputs[0], mix.inputs[0])
        if color:
            links.new(color, a)
        color = next(s for s in mix.outputs if s.type == "RGBA")
    links.new(color, nodes["Principled BSDF"].inputs["Base Color"])
    return m


strands(HAIR)
FACE = blushing()
BAND = material("band", "c4161c", .75, sheen=.4)
GOLD = material("gold", "f2a81d", .22, metal=1)
LIP = material("lip", "7a2a22", .5)
FOLD = material("fold", "c9774f", .6)
FRECKLE = material("freckle", "b8683f", .6)
MARK = material("mark", "e0231b", .4, emit=.5)
JACKET = material("jacket", "8e1218", .8, sheen=.5)


def iris():
    m = material("eye", "ffffff", .08, coat=1)
    nodes, links = m.node_tree.nodes, m.node_tree.links
    where, norm, split, ramp = (nodes.new("ShaderNode" + n) for n in ("TexCoord", "VectorMath", "SeparateXYZ", "ValToRGB"))
    norm.operation = "NORMALIZE"
    links.new(where.outputs["Object"], norm.inputs[0])
    links.new(norm.outputs[0], split.inputs[0])
    links.new(split.outputs["Y"], ramp.inputs[0])
    flip = nodes.new("ShaderNodeMath"); flip.operation = "MULTIPLY"; flip.inputs[1].default_value = -1
    links.new(split.outputs["Y"], flip.inputs[0]); links.new(flip.outputs[0], ramp.inputs[0])
    stops = ramp.color_ramp.elements
    stops[0].position, stops[0].color = 0, srgb("f7f1ea")
    stops[1].position, stops[1].color = .845, srgb("f7f1ea")
    for at, color in ((.853, "3a1404"), (.875, "8a3a06"), (.93, "f09a1c"), (.968, "c9650c"), (.973, "120806")):
        stops.new(at).color = srgb(color)
    links.new(ramp.outputs[0], nodes["Principled BSDF"].inputs["Base Color"])
    return m


EYE = iris()


def mesh(name, verts, faces, mat, smooth=True):
    data = bpy.data.meshes.new(name)
    data.from_pydata(verts, [], faces)
    data.update()
    o = bpy.data.objects.new(name, data)
    scene.collection.objects.link(o)
    data.materials.append(mat)
    if smooth:
        data.polygons.foreach_set("use_smooth", [True] * len(data.polygons))
    return o


def ball(at, scale, mat, name="ball", segments=48):
    bpy.ops.mesh.primitive_uv_sphere_add(segments=segments, ring_count=segments // 2, location=at)
    o = bpy.context.object
    o.name, o.scale = name, scale if hasattr(scale, "__len__") else (scale,) * 3
    o.data.materials.append(mat)
    bpy.ops.object.shade_smooth()
    return o


def smooth_path(points, steps=10):
    """Catmull-Rom through (x, y, z, radius)."""
    pts = [Vector(p) for p in points]
    pts = [pts[0] * 2 - pts[1], *pts, pts[-1] * 2 - pts[-2]]
    made = []
    for a, b, c, d in zip(pts, pts[1:], pts[2:], pts[3:]):
        for i in range(steps):
            t = i / steps
            made.append(.5 * (2 * b + (c - a) * t + (2 * a - 5 * b + 4 * c - d) * t * t + (3 * b - a - 3 * c + d) * t ** 3))
    return made + [pts[-2]]


def tube(points, mat, flat=1.0, face=None, around=14, name="tube", steps=10):
    """A tapered tube; flat squeezes it towards face, a point it wraps."""
    path = smooth_path(points, steps)
    verts, faces = [], []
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
    for i in range(len(path) - 1):
        for k in range(around):
            a, b = i * around + k, i * around + (k + 1) % around
            faces.append((a, b, b + around, a + around))
    faces += [tuple(range(around))[::-1], tuple(range(len(verts) - around, len(verts)))]
    return mesh(name, verts, faces, mat)


# ---- head -----------------------------------------------------------------
def skull(p):
    """Unit sphere point to head surface: soft cheeks, small chin, flat face."""
    x, y, z = p
    low = max(0, -z)
    wide = 1.0 + .07 * math.exp(-((z + .30) / .30) ** 2) - .36 * low ** 2.6
    deep = .93 - .08 * low ** 2
    if y < 0:
        deep -= .06 * math.exp(-(x / .8) ** 2 - ((z + .05) / .5) ** 2)
    at = Vector((x * wide, y * deep, z * (.96 if z > 0 else .88)))
    if y < 0:
        for cx, cz, w, h, out_ in ((-.50, -.42, .25, .20, .075), (.50, -.42, .25, .20, .085), (0, -.80, .17, .13, .07)):
            at += Vector((x * .5, -1, -.1)) * out_ * math.exp(-((x - cx) / w) ** 2 - ((z - cz) / h) ** 2)
    return at


bpy.ops.mesh.primitive_ico_sphere_add(subdivisions=6)
head = bpy.context.object
for v in head.data.vertices:
    v.co = skull(v.co)
head.data.materials.append(FACE)

EYES = {-1: Vector((-.375, -.635, -.10)), 1: Vector((.375, -.635, -.10))}
R = .285
parts = [head, ball((0, -.905, -.31), (.078, .075, .058), SKIN), ball((0, -.86, -.27), (.055, .06, .09), SKIN)]
for s in (-1, 1):
    ear = ball((s * 1.10, .0, -.13), (.075, .17, .235), SKIN)
    ear.rotation_euler = (0, s * .22, s * -.75)
    parts.append(ear)
bpy.ops.object.select_all(action="DESELECT")
for o in parts:
    o.select_set(True)
bpy.context.view_layer.objects.active = head
bpy.ops.object.join()
for kind, set_ in (("REMESH", {"mode": "VOXEL", "voxel_size": .018, "use_smooth_shade": True}), ("SMOOTH", {"factor": .6, "iterations": 14})):
    m = head.modifiers.new(kind, kind)
    for k, v in set_.items():
        setattr(m, k, v)
    bpy.ops.object.modifier_apply(modifier=kind)
# eye sockets
for v in head.data.vertices:
    for c in EYES.values():
        away = v.co - c
        if away.length < R * 1.04 or (away.y < 0 and (away.x / .93) ** 2 + (away.z / .58) ** 2 < R ** 2):
            v.co = c + away.normalized() * R * .88
head.data.materials.clear(); head.data.materials.append(FACE)
head.data.polygons.foreach_set("use_smooth", [True] * len(head.data.polygons))
bpy.context.view_layer.update()


def on_face(x, z, lift=0.0):
    hit, at, normal, _ = head.ray_cast(Vector((x, -3, z)), Vector((0, 1, 0)))
    return at + normal * lift if hit else Vector((x, -.8, z))


def drawn(points, mat, lift=.0, flat=.5, name="drawn"):
    return tube([(*on_face(x, z, lift), r) for x, z, r in points], mat, flat=flat, name=name)


for s in (-1, 1):  # the fold inside the ear
    fold = [(s * 1.10, -.150, .02, .006), (s * 1.19, -.150, .0, .014), (s * 1.215, -.125, -.12, .015), (s * 1.16, -.150, -.24, .008)]
    tube(fold, FOLD, name="fold")

# ---- eyes: ball, lids as strips of a slightly larger ball, lash line ---------
def lids(side, upper, lower, tilt):
    c, r = EYES[side], R * 1.05

    def point(lon, lat, r=r):
        if lat < 0:
            r *= 1 - .03 * min(1, -lat / .5)
        lat += tilt * math.sin(lon) * side
        return c + Vector((math.sin(lon) * math.cos(lat), -math.cos(lon) * math.cos(lat), math.sin(lat))) * r

    wide = math.radians(88)
    for edge, end in ((upper, 1.45), (-lower, -1.45)):
        verts, faces, n, m = [], [], 40, 14
        for i in range(n + 1):
            lon = -wide + 2 * wide * i / n
            start = edge * math.cos(lon / wide * math.pi / 2) ** .62
            for j in range(m + 1):
                verts.append(point(lon, start + (end - start) * j / m))
        for i in range(n):
            for j in range(m):
                a = i * (m + 1) + j
                faces.append((a, a + 1, a + m + 2, a + m + 1) if edge < 0 else (a, a + m + 1, a + m + 2, a + 1))
        lid = mesh("lid", verts, faces, SKIN)
        thick = lid.modifiers.new("t", "SOLIDIFY"); thick.thickness = .022; thick.offset = 0
        lid.modifiers.new("b", "BEVEL").width = .008
    line = []
    for i in range(13):
        lon = -wide * .93 + 2 * wide * .93 * i / 12
        t = (i / 12) if side > 0 else 1 - i / 12
        line.append((*point(lon, upper * math.cos(lon / wide * math.pi / 2) ** .62, r * 1.015), .008 + .017 * math.sin(math.pi * min(1, t * .85 + .12))))
    tube(line, HAIR, name="lash")
    o = 1 if side > 0 else -1
    for k, (lon, length) in enumerate(((1.12, .12), (1.3, .10))):
        a = point(lon * o, upper * math.cos(lon / wide * math.pi / 2) ** .62, r * 1.02)
        tube([(*a, .014), (*(a + Vector((o * length * .6, -.015, length * .3))), .009), (*(a + Vector((o * length, 0, length * .75))), .001)], HAIR)


gaze = Vector((.10, -1, -.02))
for s, up, low in ((-1, .50, .52), (1, .66, .54)) if mood == "smirk" else ((-1, .74, .56), (1, .74, .56)):
    e = ball(EYES[s], R, EYE, "eye", 64)
    e.rotation_euler = Vector((0, -1, 0)).rotation_difference(gaze).to_euler()
    lids(s, up, low, .10)

# ---- brows, mouth, freckles, flame mark --------------------------------------
brows = {
    "smirk": ([(-.10, .20), (-.24, .195), (-.44, .25), (-.64, .20)], [(.12, .30), (.26, .37), (.45, .46), (.66, .36)]),
    "grin": ([(-.12, .30), (-.26, .38), (-.46, .42), (-.66, .30)], [(.12, .30), (.26, .38), (.46, .42), (.66, .30)]),
    "lost": ([(-.10, .42), (-.24, .38), (-.44, .30), (-.62, .20)], [(.12, .30), (.26, .30), (.45, .25), (.62, .17)]),
}
for brow in brows[mood]:
    drawn([(*p, r) for p, r in zip(brow, (.012, .038, .034, .006))], HAIR, .012, .6, "brow")


def filled(shape, mat, lift, name):
    """A flat patch on the face, for an open mouth and teeth."""
    ring = [p.to_2d() for p in smooth_path([(*p, 0, 0) for p in shape + shape[:1]], 8)[:-1]]
    middle = sum(ring, Vector((0, 0))) / len(ring)
    verts, faces, n = [on_face(*middle, lift)], [], len(ring)
    for k in range(1, 9):
        verts += [on_face(*middle.lerp(p, k / 8), lift) for p in ring]
    for i in range(n):
        faces.append((0, 1 + i, 1 + (i + 1) % n))
        for k in range(7):
            a, b = 1 + k * n + i, 1 + k * n + (i + 1) % n
            faces.append((a, a + n, b + n, b))
    return mesh(name, verts, faces, mat)


if mood == "smirk":
    drawn([(-.17, -.555, .003), (-.08, -.578, .013), (.06, -.565, .016), (.19, -.505, .014), (.265, -.445, .004)], LIP, -.002, .5, "mouth")
    drawn([(.255, -.47, .003), (.29, -.435, .010), (.30, -.395, .003)], LIP, -.004, .4, "dimple")
elif mood == "grin":
    filled([(-.25, -.44), (-.12, -.475), (.03, -.48), (.17, -.465), (.28, -.42), (.24, -.55), (.13, -.65), (0, -.68), (-.13, -.65), (-.22, -.56)], LIP, .004, "mouth")
    filled([(-.20, -.468), (-.08, -.49), (.05, -.492), (.22, -.455), (.18, -.515), (.05, -.535), (-.08, -.532), (-.17, -.51)], material("teeth", "fff6ea", .25), .010, "teeth")
    filled([(-.10, -.625), (0, -.585), (.10, -.62), (.06, -.655), (-.05, -.66)], material("tongue", "e8735f", .4), .010, "tongue")
else:
    drawn([(-.13, -.56, .004), (-.06, -.53, .014), (.02, -.555, .015), (.10, -.535, .014), (.16, -.56, .004)], LIP, -.002, .5, "mouth")
for x, z in ((-.40, -.40), (-.31, -.44), (-.49, -.44), (-.41, -.49), (.42, -.41), (.34, -.45), (.51, -.44), (.43, -.50), (-.03, -.29), (.035, -.275)):
    f = ball(on_face(x, z, -.004), (.015, .008, .013), FRECKLE, "freckle", 12)


def flame(at, scale):
    shape = [(0, 1), (.16, .62), (.40, .42), (.30, .05), (.42, -.10), (.20, -.52), (0, -.62), (-.24, -.50), (-.40, -.12), (-.22, .02), (-.32, .34), (-.10, .50)]
    curve = [Vector((*p, 0, 0)) for p in shape]
    curve = smooth_path(curve + curve[:1], 6)[:-1]
    verts = [on_face(at[0] + p.x * scale, at[1] + p.y * scale, .010) for p in curve]
    verts.append(on_face(at[0], at[1], .022))
    n = len(curve)
    mesh("flame", verts, [(n, i, (i + 1) % n) for i in range(n)], MARK)


flame((0, .36), .10)

# ---- hair ----------------------------------------------------------------------
def scalp(lon, lat, r=1.0):
    """lon 0 is the face, lat 90 the crown."""
    p = Vector((math.sin(lon) * math.cos(lat), -math.cos(lon) * math.cos(lat), math.sin(lat)))
    return skull(p) * r


def hairline(lon):
    a = abs(math.degrees(lon))
    return math.radians(38 if a < 60 else max(-38, 45 - (a - 60) * 2.0))


verts, faces, n, m = [], [], 96, 24
for i in range(n):
    lon = -math.pi + 2 * math.pi * i / n
    for j in range(m + 1):
        verts.append(scalp(lon, hairline(lon) + (math.pi / 2 - hairline(lon)) * j / m, 1.045 if j else 1.0))
for i in range(n):
    for j in range(m):
        a, b = i * (m + 1) + j, ((i + 1) % n) * (m + 1) + j
        faces.append((a, b, b + 1, a + 1))
mesh("cap", verts, faces, HAIR)

d = math.radians


def lock(stops, width, flat=.45):
    """A clump over the scalp: (lon, lat, height above it), in degrees."""
    n = len(stops) - 1
    pts = []
    for i, (lon, lat, up) in enumerate(stops):
        t = i / n
        pts.append((*scalp(d(lon), d(lat), up), width * (.55 + .9 * t - 1.45 * t ** 2.4) if i < n else .001))
    tube(pts, HAIR, flat=flat, face=(0, .1, 0), name="lock")


# a messy fringe, parted off centre so the mark shows
for lon0, lon1, end, w in ((14, -14, 30, .10), (10, -26, 19, .13), (4, -40, 15, .14), (-4, -54, 9, .14), (-14, -66, 2, .13),
                           (18, 24, 33, .09), (22, 38, 24, .13), (28, 52, 17, .14), (36, 64, 8, .13), (15, 6, 34, .06),
                           (12, 2, 27, .09), (20, 14, 26, .10), (6, -8, 26, .10), (30, 30, 27, .11)):
    lock(((lon0 * 1.3, 74, 1.05), ((lon0 * 1.2 + lon1) / 2, 56, 1.12), (lon1 * .92, (56 + end) / 2, 1.13), (lon1 * 1.05, end, 1.07)), w)
# sides, in front of the ears and behind, and the back
for s in (-1, 1):
    lock(((s * 58, 50, 1.05), (s * 66, 20, 1.09), (s * 69, -8, 1.07), (s * 62, -34, 1.06)), .10)
for i in range(26):
    lon = 106 + i * (148 / 25)
    end = -46 + random.uniform(-9, 9)
    lock(((lon, 40, 1.05), (lon, 8, 1.10), (lon + random.uniform(-4, 4), -24, 1.11), (lon + random.uniform(-9, 9), end, 1.16 + random.uniform(0, .12))), .15)
for i in range(30):  # strokes over the cap towards each knot
    s = 1 if i % 2 else -1
    lon, lat = s * random.uniform(8, 175), random.uniform(28, 45) if i % 3 else 40
    if abs(lon) > 62:
        lock(((lon, lat, 1.05), ((lon + s * 52) / 2, 58, 1.085), (s * 58, 62, 1.08)), .10, .35)

# two uneven knots, tied with torn cloth
def knot(side, at, r, turns):
    ball(at, (r * .9, r * .9, r * .86), HAIR, "knot")
    axis = (Vector(at) - Vector((side * .25, .05, .2))).normalized()
    u = axis.cross(Vector((0, 1, 0))).normalized(); v = axis.cross(u)
    for k in range(5):
        pts = []
        for i in range(9):
            t = i / 8
            a = turns * t * math.pi * 2 + k * 2 * math.pi / 5
            lat = -1.05 + 2.35 * t
            p = Vector(at) + (u * math.cos(a) + v * math.sin(a)) * r * math.cos(lat) * 1.0 + axis * r * math.sin(lat)
            pts.append((*p, r * (.30 * math.sin(math.pi * (.16 + .74 * t)) + .02)))
        tube(pts, HAIR, flat=.6, face=at, name="coil")
    for _ in range(5):  # ends that escaped
        a = random.uniform(0, 6.28)
        way = (u * math.cos(a) + v * math.sin(a)) * .75 + axis * random.uniform(.4, 1)
        p = Vector(at) + way * r * .7
        tube([(*p, r * .14), (*(p + way * r * .55 + Vector((0, 0, .03))), r * .09), (*(p + way * r * 1.0 + Vector((side * .05, 0, -.02))), .001)], HAIR)
    base = Vector(at) - axis * r * .86
    for lift, tilt in ((0, .0), (.06, .10), (-.05, -.08)):
        ring = [(*(base + axis * (lift + tilt * math.sin(i / 12 * 2 * math.pi)) + (u * math.cos(i / 12 * 2 * math.pi) + v * math.sin(i / 12 * 2 * math.pi)) * r * .70), r * .13) for i in range(13)]
        tube(ring, BAND, flat=.7, face=base, name="tie")
    return base, axis


def ribbon(points, width, mat=BAND, twist=0.0, torn=True):
    path = smooth_path([(*p, width) for p in points], 12)
    verts, faces, n = [], [], 6
    for i, p in enumerate(path):
        along = (path[min(i + 1, len(path) - 1)].to_3d() - path[max(i - 1, 0)].to_3d()).normalized()
        side = along.cross(Vector((math.sin(twist * i / len(path)), -1, .25))).normalized()
        w = width * (.55 + .45 * min(1, i / 10))
        for k in range(n + 1):
            t = k / n - .5
            tear = along * random.uniform(-.05, .07) if torn and i == len(path) - 1 else Vector()
            verts.append(p.to_3d() + side * t * 2 * w + tear + along.cross(side) * .02 * math.sin(k * 1.4 + i * .25))
    for i in range(len(path) - 1):
        for k in range(n):
            a = i * (n + 1) + k
            faces.append((a, a + 1, a + n + 2, a + n + 1))
    o = mesh("ribbon", verts, faces, mat)
    o.modifiers.new("t", "SOLIDIFY").thickness = .014
    s = o.modifiers.new("s", "SUBSURF"); s.levels = s.render_levels = 2
    return o


base, _ = knot(-1, (-.72, .06, 1.02), .36, .55)
ribbon([base + Vector((-.14, -.22, .02)), base + Vector((-.36, -.32, -.02)), base + Vector((-.52, -.30, -.22)), base + Vector((-.70, -.26, -.30))], .075)
ribbon([base + Vector((-.14, -.22, 0)), base + Vector((-.30, -.36, -.14)), base + Vector((-.40, -.36, -.40))], .06)
base, _ = knot(1, (.66, .08, .98), .29, -.6)
ribbon([base + Vector((.12, -.20, .02)), base + Vector((.34, -.30, .06)), base + Vector((.55, -.28, -.08)), base + Vector((.80, -.24, -.06))], .07)
ribbon([base + Vector((.12, -.20, 0)), base + Vector((.27, -.34, -.14)), base + Vector((.34, -.34, -.38))], .055)

HEAD = list(scene.collection.objects)
neck = bpy.data.objects.new("neck", None)
neck.location = (0, .05, -.80)
scene.collection.objects.link(neck)
bpy.context.view_layer.update()
for o in HEAD:
    o.parent, o.matrix_parent_inverse = neck, neck.matrix_world.inverted()

# ---- body ------------------------------------------------------------------
GI = material("jacket", "a3161c", .85, sheen=.5)
TRIM = material("trim", "e0a02a", .45, metal=.6)
PANTS = material("pants", "2a2238", .85, sheen=.3)
SASH = material("sash", "d01a20", .55, sheen=.6)


def lathe(rings, mat, name, around=64, gap=None):
    """Rings of (z, half width, half depth, y); gap leaves the front open by that many degrees at each."""
    verts, faces = [], []
    rows = []
    path = smooth_path(rings, 8)
    gaps = smooth_path([(g, 0, 0, 0) for g in gap], 8) if gap else None
    for i, (z, w, dep, y) in enumerate(path):
        half = math.radians(gaps[i][0]) if gap else 0
        for k in range(around + 1):
            a = half + (2 * math.pi - 2 * half) * k / around
            verts.append(Vector((math.sin(a) * w, y - math.cos(a) * dep, z)))
    for i in range(len(path) - 1):
        for k in range(around):
            a = i * (around + 1) + k
            faces.append((a, a + 1, a + around + 2, a + around + 1))
    return mesh(name, verts, faces, mat)


def shell(o, thick):
    m = o.modifiers.new("t", "SOLIDIFY"); m.thickness = thick; m.offset = 1
    m = o.modifiers.new("b", "BEVEL"); m.width = thick * .4; m.segments = 3
    return o


def merge(objs, voxel=.016, turns=10):
    bpy.ops.object.select_all(action="DESELECT")
    for o in objs:
        o.select_set(True)
    bpy.context.view_layer.objects.active = objs[0]
    bpy.ops.object.join()
    o = bpy.context.object
    m = o.modifiers.new("r", "REMESH"); m.mode = "VOXEL"; m.voxel_size = voxel; m.use_smooth_shade = True
    m = o.modifiers.new("s", "SMOOTH"); m.factor = .6; m.iterations = turns
    return o


def hand(at, way, palm, curl=.9, thumb=1, size=1.0):
    """A fist or open hand: way is where the fingers go, palm where it faces."""
    way, palm = Vector(way).normalized(), Vector(palm).normalized()
    side = way.cross(palm).normalized()
    at = Vector(at)
    bits = [ball(at + way * .07 * size, (.105 * size,) * 3, SKIN, "palm", 24)]
    for k in range(4):
        root = at + way * .13 * size + side * (k - 1.5) * .056 * size
        p, dir_, pts = root, way.copy(), []
        for j in range(4):
            pts.append((*p, (.036 - .003 * j) * size))
            p = p + dir_ * (.062 if j else .05) * size
            dir_ = (dir_ * math.cos(curl) + palm * math.sin(curl)).normalized()
            palm_ = palm
        bits.append(tube(pts, SKIN, around=12))
    t = at + side * thumb * .085 * size + way * .02 * size
    bits.append(tube([(*t, .04 * size), (*(t + side * thumb * .05 * size + way * .06 * size + palm * .03 * size), .037 * size), (*(t + side * thumb * .02 * size + way * .13 * size + palm * .08 * size), .030 * size)], SKIN, around=12))
    return bits


def cuff(points, mat, r):
    return tube([(*p, r) for p in points], mat, name="cuff")


chest = lathe([(-.80, .13, .13, .06), (-1.0, .15, .14, .06), (-1.10, .34, .20, .06), (-1.35, .38, .25, .04), (-1.68, .37, .27, .02), (-1.95, .40, .28, .02)], SKIN, "chest")
gi = lathe([(-1.035, .20, .185, .07), (-1.12, .41, .245, .06), (-1.38, .445, .30, .04), (-1.68, .425, .32, .02), (-1.90, .45, .335, .02)], GI, "gi", gap=[34, 24, 17, 10, 9])
shell(gi, .035)
shirt = lathe([(-.98, .185, .175, .06), (-1.10, .355, .215, .06), (-1.35, .40, .27, .04), (-1.68, .385, .29, .02), (-1.95, .41, .30, .02)], material("shirt", "2a2238", .9), "shirt")
shell(shirt, .012)
n = 65
rows = [gi.data.vertices[i * n].co.copy() for i in range(len(gi.data.vertices) // n)]
other = [gi.data.vertices[i * n + n - 1].co.copy() for i in range(len(gi.data.vertices) // n)]
collar = [gi.data.vertices[k].co.copy() for k in range(0, n, 4)]
edge = rows[::-1][::3] + collar[1:-1] + other[::3]
tube([(*(p + Vector((0, -.02, 0))), .030) for p in edge], TRIM, name="trim", steps=4)
hips = lathe([(-1.84, .43, .315, .02), (-2.02, .47, .34, .02), (-2.16, .46, .34, .02), (-2.26, .30, .26, .02)], PANTS, "hips")
wrap = [(math.sin(a) * .475, .02 - math.cos(a) * .35, -1.90 + .012 * math.sin(3 * a)) for a in [i * 2 * math.pi / 24 for i in range(25)]]
for dz in (-.05, .0, .05):
    tube([(x, y, z + dz, .040) for x, y, z in wrap], SASH, flat=.7, name="belt", steps=3)
ball((.13, -.36, -1.90), (.085, .06, .08), SASH, "belt knot")
ribbon([(.13, -.40, -1.92), (.20, -.45, -2.10), (.17, -.46, -2.32), (.25, -.46, -2.50)], .065, SASH)
ribbon([(.13, -.40, -1.92), (.07, -.45, -2.08), (.09, -.47, -2.26)], .055, SASH)


def leg(hip, knee, ankle, toe):
    hip, knee, ankle, toe = map(Vector, (hip, knee, ankle, toe))
    mid = knee.lerp(ankle, .30)
    tube([(*hip, .22), (*hip.lerp(knee, .55), .225), (*knee, .20), (*mid, .185)], PANTS, around=28, name="pants")
    along = (ankle - knee).normalized()
    u = along.cross(Vector((0, 1, .1))).normalized(); v = along.cross(u)
    ring = [mid + (u * math.cos(a) + v * math.sin(a)) * .185 for a in [i * 2 * math.pi / 14 for i in range(15)]]
    cuff(ring, TRIM, .026)
    way = (toe - ankle).normalized()
    side = way.cross(Vector((0, 0, 1))).normalized()
    bits = [tube([(*knee, .10), (*mid, .115), (*knee.lerp(ankle, .7), .10), (*ankle, .085)], SKIN, around=20),
            tube([(*(ankle - way * .08 + Vector((0, 0, -.04))), .085), (*(ankle + way * .06 + Vector((0, 0, -.05))), .10), (*toe, .085)], SKIN, around=20, flat=.8)]
    for k in range(5):
        c = toe + side * (k - 2) * .042 + way * (.075 - .012 * abs(k - 1.5))
        bits.append(ball(c, (.034 if k else .036,) * 3, SKIN, "toe", 16))
    merge(bits, .013, 5)


def arm(shoulder, elbow, wrist, way, palm, curl, thumb):
    shoulder, elbow, wrist = map(Vector, (shoulder, elbow, wrist))
    end = shoulder.lerp(elbow, .88)
    tube([(*shoulder.lerp(Vector((0, .05, -1.2)), .25), .12), (*shoulder, .165), (*shoulder.lerp(elbow, .5), .165), (*end, .175)], GI, around=28, name="sleeve")
    along = (elbow - shoulder).normalized()
    u = along.cross(Vector((0, 1, .1))).normalized(); v = along.cross(u)
    ring = [end + (u * math.cos(a) + v * math.sin(a)) * .165 for a in [i * 2 * math.pi / 14 for i in range(15)]]
    cuff(ring, GI, .040); cuff([p - along * .05 for p in ring], TRIM, .016)
    w = Vector(way).normalized()
    merge([tube([(*shoulder.lerp(elbow, .6), .09), (*elbow, .090), (*elbow.lerp(wrist, .5), .088), (*wrist, .070), (*(wrist + w * .05), .07)], SKIN, around=20)] + hand(wrist + w * .02, way, palm, curl, thumb), .012, 6)
    along = (wrist - elbow).normalized()
    u = along.cross(Vector((0, 1, .1))).normalized(); v = along.cross(u)
    at = elbow.lerp(wrist, .86)
    for k in (0, .045):  # cloth round the wrist
        cuff([at - along * k + (u * math.cos(a) + v * math.sin(a)) * .078 for a in [i * 2 * math.pi / 12 for i in range(13)]], BAND, .026)


def hoop(at, normal, big, r=.060):
    """The ring: heavy gold, with a groove cut round it."""
    at, normal = Vector(at), Vector(normal).normalized()
    u = normal.cross(Vector((0, .2, 1))).normalized(); v = normal.cross(u)
    verts, faces, n, m = [], [], 160, 28
    for i in range(n):
        a = 2 * math.pi * i / n
        out_ = u * math.cos(a) + v * math.sin(a)
        for k in range(m):
            b = 2 * math.pi * k / m
            rr = r * (1 - .20 * math.exp(-((math.sin(b)) / .22) ** 2) * (1 if math.cos(b) > 0 else 0))
            verts.append(at + out_ * (big + math.cos(b) * rr) + normal * math.sin(b) * rr * 1.25)
    for i in range(n):
        for k in range(m):
            faces.append((i * m + k, i * m + (k + 1) % m, ((i + 1) % n) * m + (k + 1) % m, ((i + 1) % n) * m + k))
    return mesh("hoop", verts, faces, GOLD)


def wheel(at, r=.34):
    """Fire wheel: a spoked gold wheel with flames trailing round it."""
    at = Vector(at)
    hoop(at, (1, -.75, 0), r, .040)
    flat = Vector((.6, .8, 0))
    ball(at, .075, GOLD, "hub")
    for k in range(8):
        a = k * math.pi / 4
        way = flat * math.cos(a) + Vector((0, 0, 1)) * math.sin(a)
        tube([(*at, .022), (*(at + way * r), .022)], GOLD, name="spoke")
    for color, glow, long, wide, count in (("ff4a0c", 1.1, .42, .075, 22), ("ffb414", 1.4, .24, .055, 22)):
        fire = material("fire", color, .5, emit=glow)
        for k in range(count):
            a = 2 * math.pi * k / count + random.uniform(-.1, .1)
            far = long * random.uniform(.6, 1.15)
            pts = []
            for i, w in enumerate((.6, 1, .6, .02)):
                b = a + i * .20
                pts.append((*(at + (flat * math.cos(b) + Vector((0, 0, 1)) * math.sin(b)) * (r + .02 + far * i / 3)), wide * w))
            tube(pts, fire, flat=.6, name="fire")


if pose == "stand":
    leg((-.21, .02, -2.12), (-.29, -.06, -2.46), (-.31, .04, -2.88), (-.38, -.20, -2.96))
    leg((.21, .02, -2.12), (.33, -.08, -2.46), (.38, .02, -2.88), (.52, -.20, -2.96))
    arm((-.44, .05, -1.22), (-.80, .06, -1.52), (-.50, -.16, -1.78), (.75, -.25, -.35), (.3, .8, -.3), .5, -1)
    arm((.44, .05, -1.22), (.78, -.02, -1.56), (.92, -.34, -1.32), (.1, -.35, 1), (-.8, -.4, 0), 1.15, 1)
    hoop((1.02, -.36, -1.50), (.35, -1, .1), .44)
    ribbon([(-.55, .30, -1.25), (-1.05, .32, -1.0), (-1.45, .15, -1.35), (-1.30, -.10, -1.85), (-1.62, -.15, -2.25), (-1.35, -.1, -2.62), (-1.62, 0, -2.90)], .125, SASH, twist=2.2)
    ribbon([(-.55, .34, -1.25), (0, .52, -1.10), (.60, .42, -1.12), (1.15, .30, -.80), (1.55, .20, -1.15), (1.85, .1, -.85)], .125, SASH, twist=1.6)
elif pose == "throw":
    leg((-.21, .02, -2.12), (-.46, -.16, -2.42), (-.62, .06, -2.82), (-.80, -.14, -2.92))
    leg((.21, .02, -2.12), (.48, -.18, -2.40), (.74, -.02, -2.80), (.94, -.18, -2.90))
    arm((-.44, .05, -1.22), (-.86, .18, -1.38), (-1.12, .0, -1.12), (-.35, -.2, .9), (.5, -.8, 0), 1.0, -1)
    arm((.44, .05, -1.22), (.86, -.12, -1.12), (1.28, -.30, -.98), (1, -.25, .22), (0, -1, .1), .22, 1)
    ribbon([(-.50, .30, -1.25), (-1.0, .36, -1.55), (-1.45, .2, -1.30), (-1.85, .05, -1.70), (-2.25, .0, -1.45), (-2.6, 0, -1.72)], .125, SASH, twist=2.0)
    ribbon([(-.45, .36, -1.30), (-.95, .40, -1.95), (-1.4, .2, -2.05), (-1.8, .1, -2.45), (-2.2, 0, -2.30)], .115, SASH, twist=1.5)
elif pose == "ride":
    leg((-.21, .02, -2.12), (-.44, -.24, -2.30), (-.46, .02, -2.66), (-.60, -.18, -2.76))
    leg((.21, .02, -2.12), (.46, -.20, -2.36), (.50, .10, -2.74), (.66, -.10, -2.82))
    arm((-.44, .05, -1.22), (-.90, .08, -1.30), (-1.20, -.14, -1.06), (-.5, -.2, .8), (.2, -1, 0), .15, -1)
    arm((.44, .05, -1.22), (.84, -.04, -1.42), (1.02, -.30, -1.12), (.1, -.3, 1), (-.8, -.4, 0), 1.15, 1)
    hoop((1.12, -.32, -1.28), (.3, -1, .1), .44)
    wheel((-.52, -.02, -3.16)); wheel((.60, .04, -3.22))
    ribbon([(-.55, .30, -1.25), (-1.0, .36, -1.6), (-1.5, .2, -1.4), (-1.8, .05, -1.9), (-2.25, .0, -1.75), (-2.5, 0, -2.1)], .125, SASH, twist=2.2)
    ribbon([(-.55, .34, -1.25), (0, .55, -1.10), (.60, .45, -1.15), (1.3, .30, -1.75), (1.75, .20, -1.60), (2.15, .1, -2.0)], .125, SASH, twist=1.6)

if pose in ("head", "ring", "hoop", "wheel"):
    for o in list(scene.collection.objects):
        if o not in HEAD or pose != "head":
            if o is not neck:
                bpy.data.objects.remove(o)
if pose == "ring":  # the logo: the ring with the cloth through it
    hoop((0, 0, 0), (.10, -1, .12), 1.0, .15)
    ribbon([(-1.75, .10, -.62), (-1.30, -.28, -.30), (-.86, -.34, -.62), (-.40, .0, -.30), (.05, .30, -.05), (.52, .22, .40), (.86, -.26, .52), (1.22, -.36, .30), (1.70, -.1, .72)], .24, SASH, twist=.8)
if pose == "hoop":
    hoop((0, 0, 0), (0, -1, 0), 1.0, .11)
if pose == "wheel":
    wheel((0, 0, 0), .9)

# ---- light, camera ---------------------------------------------------------------
def area(at, power, big, color, look=(0, 0, 0)):
    data = bpy.data.lights.new("light", "AREA")
    data.energy, data.size, data.color = power, big, srgb(color)[:3]
    o = bpy.data.objects.new("light", data)
    o.location = at
    o.rotation_euler = (Vector(look) - Vector(at)).to_track_quat("-Z", "Y").to_euler()
    scene.collection.objects.link(o)


area((-3.2, -4, 3.2), 560, 3, "fff1df")
area((4, -3, .5), 200, 4, "ffe2d2")
area((3, 3.4, 2.6), 520, 1.6, "ffc27a")
area((-3.4, 2.6, 1.2), 260, 1.6, "ff8a6a")
scene.world = bpy.data.worlds.new("w")
scene.world.use_nodes = True
scene.world.node_tree.nodes["Background"].inputs[0].default_value = (.75, .8, 1, 1)
scene.world.node_tree.nodes["Background"].inputs[1].default_value = .35
cam = bpy.data.objects.new("cam", bpy.data.cameras.new("cam"))
cam.data.lens = 85
mid, wide = {"stand": ((.05, 0, -.80), 4.9), "throw": ((-.5, 0, -.80), 5.2), "ride": ((-.1, 0, -1.12), 5.6), "head": ((0, 0, .12), 3.1),
             "ring": ((0, 0, 0), 3.7), "hoop": ((0, 0, 0), 2.3), "wheel": ((0, 0, 0), 3.4)}[pose]
mid = Vector(mid)
cam.location = mid + Vector((0, -15.5, .25))
cam.data.sensor_width = 36
cam.data.lens = 36 * 15.5 / wide
cam.rotation_euler = (mid - cam.location).to_track_quat("-Z", "Y").to_euler()
scene.collection.objects.link(cam)
scene.camera = cam
r = scene.render
r.engine = "CYCLES"
r.film_transparent = True
r.resolution_x = r.resolution_y = size
scene.cycles.samples = samples
scene.cycles.use_denoising = True
scene.view_settings.view_transform = "Khronos PBR Neutral"
tilt = {"stand": -5, "throw": 6, "ride": -4}.get(pose, 0)
turned = [tuple(map(float, look.split(","))) for look in looks] or [(0, 0)]
for i, (yaw, pitch) in enumerate(turned):
    neck.rotation_euler = (math.radians(pitch), math.radians(tilt), math.radians(yaw))
    for e in [o for o in HEAD if o.name.startswith("eye")] if looks else []:
        way = Vector((math.sin(math.radians(yaw)), -1, -math.sin(math.radians(pitch))))
        e.rotation_euler = Vector((0, -1, 0)).rotation_difference(way).to_euler()
    r.filepath = out.replace(".png", f"-{i}.png") if looks else out
    bpy.ops.render.render(write_still=True)
