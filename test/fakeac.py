"""Baut ein nachgemachtes Assetto-Corsa-Verzeichnis zum Testen, ohne echte Spieldateien.
Aufruf: python3 fakeac.py ZIEL [--ohne auto1,auto2,map]"""
import json, math, os, random, struct, sys
from PIL import Image, ImageDraw, ImageFilter

root = sys.argv[1]
skip = set(sys.argv[3].split(",")) if len(sys.argv) > 3 else set()
random.seed(4)

def put(rel, data):
    p = os.path.join(root, rel)
    os.makedirs(os.path.dirname(p), exist_ok=True)
    with open(p, "wb") as f:
        f.write(data if isinstance(data, bytes) else data.encode())

def picture(rel, kind, hue):
    w, h = (1022, 575) if kind == "car" else (355, 200)
    img = Image.new("RGB", (w, h))
    d = ImageDraw.Draw(img)
    top, low = Image.new("HSV", (1, 1), (hue, 90, 70)).convert("RGB").getpixel((0, 0)), (14, 16, 20)
    for y in range(h):
        t = y / h
        d.line([(0, y), (w, y)], fill=tuple(int(a * (1 - t) + b * t) for a, b in zip(top, low)))
    if kind == "car":
        c = Image.new("HSV", (1, 1), (hue, 210, 200)).convert("RGB").getpixel((0, 0))
        d.ellipse([140, 430, 880, 490], fill=(6, 7, 9))
        d.polygon([(150, 400), (190, 330), (330, 310), (430, 230), (640, 225), (760, 305), (870, 330), (885, 410), (860, 440), (160, 440)], fill=c)
        d.polygon([(350, 308), (440, 243), (535, 240), (535, 306)], fill=(20, 26, 32))
        d.polygon([(550, 306), (550, 240), (632, 238), (730, 304)], fill=(20, 26, 32))
        for x in (290, 745):
            d.ellipse([x - 62, 375, x + 62, 499], fill=(12, 12, 14)); d.ellipse([x - 38, 399, x + 38, 475], fill=(120, 124, 130))
        img = img.filter(ImageFilter.GaussianBlur(1))
    else:
        d.polygon([(0, 200), (150, 95), (190, 95), (355, 200)], fill=(38, 41, 46))
        for i in range(6):
            y = 100 + i * i * 4; d.line([(170, y), (170, y + 4 + i * 2)], fill=(235, 235, 235), width=1 + i // 2)
        for _ in range(60):
            x, y = random.randrange(355), random.randrange(40, 95); d.rectangle([x, y, x + 1, y + 1], fill=(255, 214, 140))
    p = os.path.join(root, rel); os.makedirs(os.path.dirname(p), exist_ok=True); img.save(p)

def outline(rel, seed):
    r = random.Random(seed); img = Image.new("RGBA", (400, 400), (0, 0, 0, 0)); d = ImageDraw.Draw(img); pts = []
    a, b, c = r.uniform(.1, .3), r.uniform(.05, .2), r.random() * 6
    for i in range(361):
        t = math.radians(i); k = 140 * (1 + a * math.sin(2 * t + c) + b * math.sin(5 * t))
        pts.append((200 + k * math.cos(t), 200 + k * math.sin(t) * .8))
    d.line(pts, fill=(255, 255, 255, 255), width=8, joint="curve")
    p = os.path.join(root, rel); os.makedirs(os.path.dirname(p), exist_ok=True); img.save(p)

def spline(radius=900.0, lane=0.0):
    n = int(2 * math.pi * radius / 5); out = struct.pack("<4i", 7, n, 0, n)
    for i in range(n):
        t = 2 * math.pi * i / n; r = radius + lane
        out += struct.pack("<3ffi", r * math.cos(t), 10.0, r * math.sin(t), i * 5.0, i)
    out += struct.pack("<i", n)
    for _ in range(n):
        out += struct.pack("<18f", 50, 1, 0, 0, radius, 4, 4, 0, 1, 0, 1, 0, 5, 1, 0, 0, 0, 0)
    return out

CARS = [
    ("nissan_gtr_r34_tune", "Nissan Skyline GT-R R34", "Nissan", "street", 620, 4), ("toyota_supra_mk4_low", "Toyota Supra MK4", "Toyota", "street", 710, 5),
    ("bmw_m5_f90_cs", "BMW M5 CS F90", "BMW", "street", 635, 3), ("audi_rs6_c8", "Audi RS6 Avant C8", "Audi", "street", 600, 6),
    ("porsche_992_turbo_s", "Porsche 992 Turbo S", "Porsche", "street", 650, 4), ("vw_golf_7_r", "Volkswagen Golf VII R", "Volkswagen", "street", 310, 3),
    ("ks_mazda_mx5_nd", "Mazda MX-5 ND", "Mazda", "street", 160, 5), ("abarth500", "Abarth 500 EsseEsse", "Abarth", "street", 160, 4),
    ("ks_porsche_911_gt3_r_2016", "Porsche 911 GT3 R 2016", "Porsche", "race", 500, 5), ("bmw_m3_e92", "BMW M3 E92", "BMW", "street", 420, 4),
    ("traffic_vw_crafter", "Traffic VW Crafter", "Volkswagen", "traffic", 140, 3), ("traffic_mercedes_actros", "Traffic Mercedes Actros", "Mercedes", "traffic", 480, 2),
    ("traffic_audi_a4", "Traffic Audi A4", "Audi", "traffic", 190, 4), ("traffic_toyota_crown_taxi", "Traffic Toyota Crown Taxi", "Toyota", "traffic", 150, 2),
]
TRACKS = [
    ("a7_kassel", "A7 Kassel – Göttingen", "Germany", "Kassel", 98000, {"": 60}, True, True),
    ("shuto_nacht", "Shuto Ring", "Japan", "Tokyo", 63000, {"c1": 40, "wangan": 120}, True, True),
    ("landstrasse_eifel", "Landstraße Eifel", "Germany", "Adenau", 21500, {"": 24}, False, False),
    ("ks_nordschleife", "Nordschleife", "Germany", "Nürburg", 20800, {"touristenfahrten": 60, "endurance": 40}, False, True),
    ("monza", "Autodromo Nazionale Monza", "Italy", "Monza", 5793, {"": 32}, False, True),
]
for i, (id_, name, brand, cls, hp, skins) in enumerate(CARS):
    if id_ in skip: continue
    c = f"content/cars/{id_}/"
    put(c + "ui/ui_car.json", json.dumps({"name": name, "brand": brand, "class": cls, "tags": ["#" + cls, brand], "country": "Testland", "author": "fakeac", "year": 2020,
        "specs": {"bhp": f"{hp}bhp", "torque": f"{int(hp * 1.2)}Nm", "weight": f"{1100 + hp}kg", "topspeed": f"{180 + hp // 5}km/h", "acceleration": "4.1s 0-100", "pwratio": f"{(1100 + hp) / hp:.2f}kg/hp"},
        "description": f"Testauto {name}.<br><br>Kein echter Mod, nur Platzhalter mit allen Feldern, die ein richtiges Auto mitbringt."}))
    put(c + "data.acd", (id_ * 50).encode()); put(c + "collider.kn5", b"collider" + id_.encode()); put(c + id_ + ".kn5", os.urandom(300_000))
    for s in range(skins):
        put(c + f"skins/{s:02d}_farbe/ui_skin.json", json.dumps({"skinname": f"Farbe {s + 1}"}))
        picture(c + f"skins/{s:02d}_farbe/preview.jpg", "car", (i * 37 + s * 9) % 256)
for i, (id_, name, country, city, length, layouts, splined, pic) in enumerate(TRACKS):
    if id_ in skip: continue
    t = f"content/tracks/{id_}/"
    put(t + id_ + ".kn5", os.urandom(400_000))
    for l, pits in layouts.items():
        sub = l + "/" if l else ""
        label = name + (f" – {l.capitalize()}" if l else "")
        put(t + f"ui/{sub}ui_track.json", json.dumps({"name": label, "country": country, "city": city, "length": str(length), "pitboxes": str(pits), "tags": ["highway"] if splined else ["circuit"], "width": "11-14", "run": "clockwise", "author": "fakeac", "description": f"Teststrecke {name}. Kein echter Mod, nur Platzhalter."}))
        if pic: picture(t + f"ui/{sub}preview.png", "track", (i * 50 + 130) % 256)
        outline(t + f"ui/{sub}outline.png", id_ + l)
        put(t + (f"models_{l}.ini" if l else "models.ini"), "[MODEL_0]\r\nFILE=" + id_ + ".kn5\r\nPOSITION=0,0,0\r\nROTATION=0,0,0\r\n")
        put(t + sub + "data/surfaces.ini", "[SURFACE_0]\r\nKEY=ROAD\r\nFRICTION=0.98\r\nIS_VALID_TRACK=1\r\n")
        if splined:
            put(t + sub + "ai/fast_lane.ai", spline()); put(t + sub + "ai/fast_lane2.ai", spline(lane=3.5))
put("system/data/surfaces.ini", "[SURFACE_0]\r\nKEY=GRASS\r\nFRICTION=0.6\r\n")
put("dwrite.dll", b"x"); put("extension/config/data_manifest.ini", "[VERSION]\r\nSHADERS_PATCH=0.2.11\r\nSHADERS_PATCH_BUILD=3459\r\n")
