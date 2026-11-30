"""Writes the destruction demo's village: a house OBJ, the ground and village.toml.

A stand-in for a Blender export, in exactly the format the plan asks the artist
for: one OBJ per house, every piece a separate convex loose part (no vertex
shared between two pieces), materials named wood, stone and plaster. Run from
anywhere:

    python3 assets/village/make_village.py

The OBJ is in the mesh's own space, y up as Blender's OBJ exporter writes it,
with its origin at the middle of the house's base.
"""

import os

HERE = os.path.dirname(os.path.abspath(__file__))

MATERIALS = {
    # name: (Kd colour, roughness)
    "stone": ((0.42, 0.42, 0.45), 0.9),
    "plaster": ((0.86, 0.80, 0.68), 0.85),
    "wood": ((0.40, 0.24, 0.12), 0.7),
    "roof": ((0.45, 0.13, 0.09), 0.75),
    "grass": ((0.24, 0.38, 0.16), 1.0),
}


class Obj:
    """Collects convex pieces and writes them as one OBJ, one loose part each."""

    def __init__(self):
        self.positions, self.normals = [], []
        self.faces = {}  # material -> list of triangles of (v, vn) pairs

    def piece(self, corners, polygons, material):
        """A convex piece from its corners and its polygons, each turned to face outward."""
        base = len(self.positions)
        self.positions.extend(corners)
        centre = tuple(sum(c[k] for c in corners) / len(corners) for k in range(3))
        for polygon in polygons:
            a, b, c = (corners[i] for i in polygon[:3])
            n = cross(sub(b, a), sub(c, a))
            # Outward from the piece's centre, whatever order the polygon was listed in
            if sum(x * y for x, y in zip(n, sub(a, centre))) < 0:
                polygon = polygon[::-1]
                a, b, c = (corners[i] for i in polygon[:3])
                n = cross(sub(b, a), sub(c, a))
            length = sum(x * x for x in n) ** 0.5
            self.normals.append(tuple(x / length for x in n))
            vn = len(self.normals)
            for i in range(1, len(polygon) - 1):
                tri = [(base + polygon[0] + 1, vn), (base + polygon[i] + 1, vn), (base + polygon[i + 1] + 1, vn)]
                self.faces.setdefault(material, []).append(tri)

    def box(self, lo, hi, material):
        (x0, y0, z0), (x1, y1, z1) = lo, hi
        corners = [(x, y, z) for z in (z0, z1) for y in (y0, y1) for x in (x0, x1)]
        # Bit 0 is x, bit 1 y, bit 2 z, as convex.Box numbers them
        self.piece(corners, [[0, 4, 6, 2], [1, 3, 7, 5], [0, 1, 5, 4], [2, 6, 7, 3], [0, 2, 3, 1], [4, 5, 7, 6]], material)

    def prism(self, triangle, x0, x1, material):
        """A triangle in the y-z plane extruded along x; piece orients the faces."""
        corners = [(x0, y, z) for y, z in triangle] + [(x1, y, z) for y, z in triangle]
        self.piece(corners, [[0, 1, 2], [3, 5, 4], [0, 3, 4, 1], [1, 4, 5, 2], [2, 5, 3, 0]], material)

    def write(self, name):
        meshes = os.path.join(HERE, "meshes")
        os.makedirs(meshes, exist_ok=True)
        with open(os.path.join(meshes, name + ".obj"), "w") as f:
            f.write("# Written by make_village.py\nmtllib %s.mtl\no %s\n" % (name, name))
            for p in self.positions:
                f.write("v %.6f %.6f %.6f\n" % p)
            f.write("vt 0 0\n")
            for n in self.normals:
                f.write("vn %.6f %.6f %.6f\n" % n)
            for material, triangles in self.faces.items():
                f.write("usemtl %s\n" % material)
                for tri in triangles:
                    f.write("f " + " ".join("%d/1/%d" % (v, vn) for v, vn in tri) + "\n")
        with open(os.path.join(meshes, name + ".mtl"), "w") as f:
            for material in self.faces:
                kd, rough = MATERIALS[material]
                f.write("newmtl %s\nKd %.3f %.3f %.3f\nPr %.3f\nPm 0.0\nd 1.0\n\n" % ((material,) + kd + (rough,)))


def sub(a, b):
    return tuple(x - y for x, y in zip(a, b))


def cross(a, b):
    return (a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0])


def house():
    obj = Obj()
    W, D = 2.5, 2.0  # half width (x) and half depth (z)
    T = 0.2  # wall thickness
    base, top = 0.2, 2.6  # walls stand on the foundation, ceiling sits on them
    rows = [base, 1.0, 1.8, top]

    # A stone foundation, one tile per square metre, standing on the ground
    for i in range(5):
        for k in range(4):
            obj.box((-W + i, 0, -D + k), (-W + i + 1, base, -D + k + 1), "stone")

    # Front and back walls span the full width; the sides fit between them
    def wall_x(z0, z1, columns, gaps):
        for c in range(len(columns) - 1):
            for r in range(3):
                if (c, r) not in gaps:
                    obj.box((columns[c], rows[r], z0), (columns[c + 1], rows[r + 1], z1), "plaster")

    def wall_z(x0, x1, columns, gaps):
        for c in range(len(columns) - 1):
            for r in range(3):
                if (c, r) not in gaps:
                    obj.box((x0, rows[r], columns[c]), (x1, rows[r + 1], columns[c + 1]), "plaster")

    across = [-W, -1.5, -0.5, 0.5, 1.5, W]
    wall_x(D - T, D, across, gaps={(2, 0), (2, 1)})  # front, with a door
    wall_x(-D, -D + T, across, gaps={(1, 1), (3, 1)})  # back, two windows
    deep = [-D + T, -0.9, 0.0, 0.9, D - T]
    wall_z(-W, -W + T, deep, gaps={(1, 1)})  # left, a window
    wall_z(W - T, W, deep, gaps={(2, 1)})  # right, a window

    # Ceiling planks across the depth, resting on the front and back walls
    for i in range(10):
        x = -W + 0.5 * i
        obj.box((x, top, -D), (x + 0.5, top + 0.15, D), "wood")

    # A gable roof in metre-long segments, each two right-triangle prisms meeting at the ridge
    ceiling, ridge = top + 0.15, top + 1.6
    for i in range(5):
        x0, x1 = -W + i, -W + i + 1
        obj.prism([(ceiling, D), (ceiling, 0.0), (ridge, 0.0)], x0, x1, "roof")
        obj.prism([(ceiling, 0.0), (ceiling, -D), (ridge, 0.0)], x0, x1, "roof")

    # A table and a chair on the foundation, inside the front door
    leg = 0.08
    for x, z in [(-0.9, -0.6), (0.3, -0.6), (-0.9, 0.2), (0.3, 0.2)]:
        obj.box((x, base, z), (x + leg, base + 0.72, z + leg), "wood")
    obj.box((-0.95, base + 0.72, -0.65), (0.43, base + 0.78, 0.33), "wood")
    for x, z in [(0.8, -0.4), (1.2, -0.4), (0.8, 0.0), (1.2, 0.0)]:
        obj.box((x, base, z), (x + 0.06, base + 0.42, z + 0.06), "wood")
    obj.box((0.8, base + 0.42, -0.4), (1.26, base + 0.47, 0.06), "wood")
    obj.box((1.2, base + 0.47, -0.4), (1.26, base + 1.0, 0.06), "wood")
    obj.write("House")


def ground():
    obj = Obj()
    obj.box((-40, -0.5, -40), (40, 0, 40), "grass")
    obj.write("Ground")


SCENE = """# Written by make_village.py: positions in Blender's z-up axes, as the
# Blender add-on writes them. Three copies of one destructible house.

[camera]
name = "Camera"
type = "persp"
position = [3.0, -17.0, 5.5]
front = [-0.12, 0.96, -0.25]
up = [0.0, 0.0, 1.0]
fov = 50.0

[[mesh]]
name = "Ground"
position = [0.0, 0.0, 0.0]
rotation = [0.0, 0.0, 0.0]
obj = "Ground.obj"
mtl = "Ground.mtl"
castsShadow = false
%s
[[light]]
name = "Sun"
type = "sun"
position = [0.0, 0.0, 10.0]
direction = [-0.45, 0.55, -0.70]
color = [1.0, 0.96, 0.9]
diffuse = 1.0
intensity = 1.0
"""

HOUSE = """
[[mesh]]
name = "House%d"
position = [%.1f, 0.0, 0.0]
rotation = [0.0, 0.0, 0.0]
obj = "House.obj"
mtl = "House.mtl"
destructible = true
"""

if __name__ == "__main__":
    house()
    ground()
    houses = "".join(HOUSE % (i + 1, x) for i, x in enumerate([-6.5, 0.0, 6.5]))
    with open(os.path.join(HERE, "village.toml"), "w") as f:
        f.write(SCENE % houses)
    print("wrote", os.path.join(HERE, "village.toml"))
