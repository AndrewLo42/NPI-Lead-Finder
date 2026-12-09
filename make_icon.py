"""Draw the app icon (blue tile, white house with a medical cross) and write LeadFinder.icns."""
import os, subprocess, sys, tempfile
from PIL import Image, ImageDraw

S = 1024
img = Image.new("RGBA", (S, S), (0, 0, 0, 0))
d = ImageDraw.Draw(img)
# macOS-style tile with a soft vertical gradient
tile = Image.new("RGBA", (S, S))
td = ImageDraw.Draw(tile)
for y in range(S):
    t = y / S
    td.line([(0, y), (S, y)], fill=(int(40 + 10 * t), int(122 - 30 * t), int(245 - 40 * t), 255))
mask = Image.new("L", (S, S), 0)
ImageDraw.Draw(mask).rounded_rectangle([100, 100, S - 100, S - 100], radius=185, fill=255)
img.paste(tile, (0, 0), mask)
# house
white = (255, 255, 255, 255)
d.polygon([(512, 255), (790, 500), (234, 500)], fill=white)
d.rectangle([300, 480, 724, 770], fill=white)
# cross
blue = (31, 111, 235, 255)
d.rounded_rectangle([475, 530, 549, 730], radius=14, fill=blue)
d.rounded_rectangle([412, 593, 612, 667], radius=14, fill=blue)

out = sys.argv[1] if len(sys.argv) > 1 else "LeadFinder.icns"
tmp = tempfile.mkdtemp()
iconset = os.path.join(tmp, "LeadFinder.iconset")
os.mkdir(iconset)
for size in (16, 32, 128, 256, 512):
    img.resize((size, size), Image.LANCZOS).save(os.path.join(iconset, f"icon_{size}x{size}.png"))
    img.resize((size * 2, size * 2), Image.LANCZOS).save(os.path.join(iconset, f"icon_{size}x{size}@2x.png"))
subprocess.run(["iconutil", "-c", "icns", iconset, "-o", out], check=True)
img.save(out.replace(".icns", ".png"))
print("wrote", out)
