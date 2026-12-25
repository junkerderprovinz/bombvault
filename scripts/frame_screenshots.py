"""Sets screenshots into a tilted browser window or a row of one to three phones.

The frame is a matt solid rendered with Blender, on a transparent ground: dark
for GitHub's dark page, and with --light for its light one.

    frame_screenshots.py window page.png out.png
    frame_screenshots.py phones left.png [middle.png] [right.png] out.png

Needs the bpy and pillow packages. bpy comes from https://download.blender.org/pypi/
and wants Python 3.13.
"""

import argparse
import math
import tempfile
from pathlib import Path

import bpy
from mathutils import Vector
from PIL import Image

DARK = {"frame": "#454a52", "controls": "#747a84", "address": "#30343a"}
LIGHT = {"frame": "#cdd1d8", "controls": "#8d939d", "address": "#e6e8ec"}
GLASS = "#1b1c1e"

# Where the phones of a row stand and how far each one turns, the outer ones
# towards the middle.
ROWS = {
    1: ((0, -14),),
    2: ((-0.95, 18), (0.95, -18)),
    3: ((-1.85, 20), (0, 0), (1.85, -20)),
}

# Place, size and power of the lamps. The phones are lit evenly from both sides,
# or the outer two would look turned by different angles.
WINDOW_LAMPS = (((-19.2, 28.8, 32), 32, 10035), ((28.8, 6.4, 22.4), 32, 2458), ((-6.4, -25.6, 25.6), 32, 1536))
PHONE_LAMPS = (((0, 9, 10), 10, 980), ((-9, 2, 7), 10, 240), ((9, 2, 7), 10, 240), ((0, -8, 8), 10, 150))


def linear(hexcolor):
    channels = (int(hexcolor[i : i + 2], 16) / 255 for i in (1, 3, 5))
    return [c / 12.92 if c <= 0.04045 else ((c + 0.055) / 1.055) ** 2.4 for c in channels] + [1]


def matt(hexcolor):
    material = bpy.data.materials.new("matt")
    inputs = material.node_tree.nodes["Principled BSDF"].inputs
    inputs["Base Color"].default_value = linear(hexcolor)
    inputs["Roughness"].default_value = 0.9
    inputs["Specular IOR Level"].default_value = 0.12
    return material


def glowing(path):
    """The screenshot as a light of its own, so the lamps cannot tint it."""
    material = bpy.data.materials.new("screen")
    nodes, links = material.node_tree.nodes, material.node_tree.links
    nodes.clear()
    image = nodes.new("ShaderNodeTexImage")
    image.image = bpy.data.images.load(str(path.resolve()))
    image.interpolation = "Cubic"
    image.extension = "EXTEND"
    emission = nodes.new("ShaderNodeEmission")
    output = nodes.new("ShaderNodeOutputMaterial")
    links.new(image.outputs[0], emission.inputs[0])
    links.new(emission.outputs[0], output.inputs[0])
    return material


def rounded(width, height, radius, steps=24):
    corners = (
        (width / 2 - radius, height / 2 - radius, 0),
        (-width / 2 + radius, height / 2 - radius, 90),
        (-width / 2 + radius, -height / 2 + radius, 180),
        (width / 2 - radius, -height / 2 + radius, 270),
    )
    return [
        (cx + radius * math.cos(a), cy + radius * math.sin(a))
        for cx, cy, start in corners
        for a in (math.radians(start + 90 * i / steps) for i in range(steps + 1))
    ]


def place(name, data, parent, at):
    thing = bpy.data.objects.new(name, data)
    thing.location = at
    thing.parent = parent
    bpy.context.collection.objects.link(thing)
    return thing


def slab(parent, outline, at, depth, bevel, material, hole=None):
    curve = bpy.data.curves.new("slab", "CURVE")
    curve.dimensions = "2D"
    curve.fill_mode = "BOTH"
    curve.extrude = max(depth / 2 - bevel, 0.0005)
    curve.bevel_depth = bevel
    curve.bevel_resolution = 14
    curve.offset = -bevel
    for points in filter(None, (outline, hole)):
        spline = curve.splines.new("POLY")
        spline.points.add(len(points) - 1)
        spline.use_cyclic_u = True
        for point, (x, y) in zip(spline.points, points):
            point.co = (x, y, 0, 1)
    curve.materials.append(material)
    return place("slab", curve, parent, at)


def screen(parent, width, height, radius, z, path):
    points = rounded(width, height, radius)
    mesh = bpy.data.meshes.new("screen")
    mesh.from_pydata([(x, y, 0) for x, y in points], [], [list(range(len(points)))])
    uv = mesh.uv_layers.new()
    for loop in mesh.loops:
        x, y = points[loop.vertex_index]
        uv.data[loop.index].uv = (x / width + 0.5, y / height + 0.5)
    mesh.materials.append(glowing(path))
    place("screen", mesh, parent, (0, 0, z))


def tilted(at, degrees):
    pivot = bpy.data.objects.new("pivot", None)
    pivot.location = at
    pivot.rotation_euler = [math.radians(d) for d in degrees]
    bpy.context.collection.objects.link(pivot)
    return pivot


def body(parent, width, height, radius, rim, depth, material, cy=0, hole=None):
    front = rounded(width + 2 * rim, height + 2 * rim, radius + rim)
    slab(parent, front, (0, cy, 0.02), 0.1, 0.022, material, hole)
    slab(parent, front, (0, cy, -0.02 - depth / 2), depth, 0.03, material)


def phone(x, turn, colours, path):
    width, height, radius, rim = 1.44, 3.168, 0.075, 0.045
    pivot = tilted((x, 0, 0), (-0.2 * abs(turn), turn, 0))
    frame = matt(colours["frame"])
    body(pivot, width, height, radius, rim, 0.2, frame, hole=rounded(width + 0.02, height + 0.02, radius + 0.01))
    slab(pivot, rounded(width + 0.03, height + 0.03, radius + 0.015), (0, 0, 0), 0.05, 0.01, matt(GLASS))
    screen(pivot, width, height, radius, 0.032, path)
    for y, length in ((0.62, 0.4), (0.16, 0.24)):
        key = slab(pivot, rounded(length, 0.07, 0.03), (width / 2 + rim + 0.012, y, -0.12), 0.05, 0.016, frame)
        key.rotation_euler = (math.radians(90), 0, math.radians(90))


def window(colours, path):
    with Image.open(path) as shot:
        height = 10.8 * shot.height / shot.width
    width, radius, rim, bar = 10.8, 0.06, 0.08, 0.42
    pivot = tilted((0, -0.2, 0), (-9, -13, 0))
    cy = bar / 2
    hole = [(x, y - cy) for x, y in rounded(width + 0.03, height + 0.03, radius + 0.01)]
    body(pivot, width, height + bar, radius, rim, 0.5, matt(colours["frame"]), cy, hole)
    slab(pivot, rounded(width + 0.05, height + 0.05, radius), (0, 0, 0), 0.05, 0.01, matt(GLASS))
    screen(pivot, width, height, radius, 0.03, path)
    y = height / 2 + bar / 2 + 0.03
    dot = rounded(0.17, 0.17, 0.0849)
    for i in range(3):
        slab(pivot, dot, (width / 2 - 0.2 - i * 0.29, y, 0.075), 0.03, 0.01, matt(colours["controls"]))
    slab(pivot, rounded(6.4, 0.24, 0.09), (0, y, 0.075), 0.03, 0.01, matt(colours["address"]))


def lamp(at, size, power):
    data = bpy.data.lights.new("lamp", "AREA")
    data.energy = power
    data.size = size
    light = place("lamp", data, None, at)
    light.rotation_euler = (-Vector(at)).to_track_quat("-Z", "Y").to_euler()


def stage(width, height, distance, view, lamps, samples):
    bpy.ops.wm.read_factory_settings(use_empty=True)
    scene = bpy.context.scene
    scene.render.engine = "CYCLES"
    scene.cycles.samples = samples
    scene.cycles.use_denoising = True
    scene.cycles.max_bounces = 6
    scene.render.film_transparent = True
    scene.view_settings.view_transform = "Standard"
    scene.render.resolution_x = width
    scene.render.resolution_y = height
    scene.render.image_settings.file_format = "PNG"
    scene.render.image_settings.color_mode = "RGBA"

    scene.world = bpy.data.worlds.new("world")
    sky = scene.world.node_tree.nodes["Background"].inputs
    sky[0].default_value = (1, 1, 1, 1)
    sky[1].default_value = 0.5

    camera = bpy.data.cameras.new("camera")
    camera.sensor_fit = "HORIZONTAL"
    camera.lens = camera.sensor_width * distance / view
    camera.clip_end = 500
    scene.camera = place("camera", camera, None, (0, 0, distance))

    for at, size, power in lamps:
        lamp(at, size, power)
    return scene


def render(scene, out):
    with tempfile.TemporaryDirectory() as folder:
        scene.render.filepath = str(Path(folder) / "render.png")
        bpy.ops.render.render(write_still=True)
        picture = Image.open(scene.render.filepath).convert("RGBA")
    picture.crop(picture.getchannel("A").getbbox()).save(out, optimize=True)


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--samples", type=int, default=64)
    parser.add_argument("--light", action="store_true")
    parser.add_argument("--width", type=int, default=1680, help="of three phones or a window, twice what GitHub gives a README")
    kinds = parser.add_subparsers(dest="kind", required=True)
    one = kinds.add_parser("window")
    one.add_argument("shots", type=Path, nargs=1)
    row = kinds.add_parser("phones")
    row.add_argument("shots", type=Path, nargs="+")
    for kind in (one, row):
        kind.add_argument("out", type=Path)
    args = parser.parse_args()

    colours = LIGHT if args.light else DARK
    height = args.width * 4 // 5
    if args.kind == "window":
        scene = stage(args.width, height, 46, 11.4, WINDOW_LAMPS, args.samples)
        window(colours, args.shots[0])
    else:
        places = ROWS[len(args.shots)]
        scene = stage(args.width * (len(places) + 1) // 4, height, 16, 1.4 * (len(places) + 1), PHONE_LAMPS, args.samples)
        for (x, turn), shot in zip(places, args.shots):
            phone(x, turn, colours, shot)
    render(scene, args.out)


if __name__ == "__main__":
    main()
