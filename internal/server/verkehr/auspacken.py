# Holt die Bausteine aus dem einen großen Serverprogramm (.NET Single-File-Bundle).
import struct, sys, zlib, os
src, out = sys.argv[1], sys.argv[2]
d = open(src, 'rb').read()
sig = bytes([0x8b,0x12,0x02,0xb9,0x6a,0x61,0x20,0x38,0x72,0x7b,0x93,0x02,0x14,0xd7,0xa0,0x32,
             0x13,0xf5,0xb9,0xe6,0xef,0xae,0x33,0x18,0xee,0x3b,0x2d,0xce,0x24,0xb3,0x6a,0xae])
p = d.find(sig)
off = struct.unpack_from('<q', d, p - 8)[0]
print('Kopf bei', off, 'von', len(d))
i = off
major, minor, n = struct.unpack_from('<IIi', d, i); i += 12
def text():
    global i
    ln = shift = 0
    while True:
        b = d[i]; i += 1
        ln |= (b & 0x7f) << shift; shift += 7
        if not b & 0x80: break
    s = d[i:i+ln].decode(); i += ln
    return s
bid = text()
i += 8 * 4 + 8
print('Version', major, minor, 'Dateien', n, bid)
for _ in range(n):
    o, size, comp = struct.unpack_from('<qqq', d, i); i += 24
    t = d[i]; i += 1
    name = text()
    if not name.endswith('.dll') or '..' in name or name.startswith('/'): continue
    raw = d[o:o+(comp or size)]
    if comp: raw = zlib.decompress(raw, -15)
    ziel = os.path.join(out, os.path.basename(name))
    open(ziel, 'wb').write(raw)
print(len(os.listdir(out)), 'Bausteine')
