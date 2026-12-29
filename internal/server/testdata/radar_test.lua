-- Prüft radar.lua mit einem nachgebauten Spiel. Aufruf: luajit radar_test.lua radar.lua
function vec3(x, y, z) return { x = x, y = y, z = z } end
function vec2(x, y) return { x = x, y = y } end
function rgbm(r, g, b, m) return { r, g, b, m } end

-- Wie im Spiel: ein Feld, das es nicht gibt, ist ein Fehler.
local function streng(t, was) return setmetatable(t, { __index = function (_, k) error(was .. ' hat kein Feld ' .. tostring(k)) end }) end

local cars, rechtecke, texte, speicher, menue, klick = {}, {}, {}, {}, nil, false
local sim = streng({ carsCount = 2, isReplayActive = false, focusedCar = 0 }, 'sim')
ac = {
  getSim = function () return sim end, getCar = function (i) return cars[i] end,
  getUI = function () return { windowSize = vec2(1920, 1080) } end,
  storage = function (k, d)
    if speicher[k] == nil then speicher[k] = d end
    return { get = function () return speicher[k] end, set = function (_, v) speicher[k] = v end }
  end
}
ui = {
  Icons = { Info = 1 }, OnlineExtraFlags = { Tool = 1 },
  transparentWindow = function (_, _, _, _, _, f) f() end,
  drawRectFilled = function (a, b, farbe) rechtecke[#rechtecke + 1] = { x = a.x, y = a.y, b = b.x - a.x, h = b.y - a.y, farbe = farbe } end,
  pushDWriteFont = function () end, popDWriteFont = function () end,
  measureDWriteText = function (t, s) return vec2(#t * s / 2, s) end,
  dwriteDrawText = function (t) texte[#texte + 1] = t end, text = function () end,
  checkbox = function () return klick end,
  registerOnlineExtra = function (_, _, _, f) menue = f end
}
script = {}
dofile(arg[1])

-- Ein Auto bei (x, z), das in Richtung (lx, lz) schaut. In dieser Welt liegt
-- rechts von +z bei -x, die Räder sagen das dem Skript.
local function car(x, z, kmh, lz, y)
  lz = lz or 1
  local function rad(dx) return streng({ position = vec3(x + dx * lz, 0.3, z + 1.3 * lz) }, 'Rad') end
  return streng({ position = vec3(x, y or 0, z), look = vec3(0, 0, lz), speedKmh = kmh, isConnected = true,
    aabbSize = vec3(1.8, 1.4, 4.5), wheels = { [0] = rad(0.8), [1] = rad(-0.8) } }, 'Auto')
end
local function bild(ich, anderer, dt)
  cars = { [0] = ich, anderer }
  rechtecke, texte = {}, {}
  script.update(dt or 0.016)
  script.drawUI()
end
-- Die Randstreifen sind 5 Punkte breit: links bei x = 0, rechts ganz außen.
local function streifen()
  local l, r
  for _, a in ipairs(rechtecke) do
    if a.b == 5 then if a.x == 0 then l = a.farbe else r = a.farbe end end
  end
  return l, r
end
local function leer() for _ = 1, 200 do bild(car(0, 0, 100), car(0, 5000, 100)) end end

local ich = car(0, 0, 150)
bild(ich, car(0, 500, 100))
assert(#rechtecke == 0, 'weit weg: nichts zeigen')

bild(ich, car(3.5, 0, 150)) -- +x ist hier links
local l, r = streifen()
assert(l and not r and l[2] > 0.5, 'links daneben: gelb links')
leer()
bild(ich, car(-3.5, 0, 150))
l, r = streifen()
assert(r and not l, 'rechts daneben: nur rechts')
leer()
bild(ich, car(2.0, 0, 150))
l = streifen()
assert(l and l[2] < 0.5, '20 cm Luft: rot')
leer()
bild(ich, car(7.5, 0, 150))
l, r = streifen()
assert(not l and not r and #rechtecke > 0, 'zwei Spuren weiter: zu sehen, aber keine Warnung')
leer()
bild(ich, car(3.5, 11, 150))
l, r = streifen()
assert(not l and not r, 'weiter vorn: nicht neben mir')

-- Auf den Kopf gedreht (Blick nach -z) bleibt rechts rechts.
leer()
bild(car(0, 0, 150, -1), car(3.5, 0, 150, -1))
l, r = streifen()
assert(r and not l, 'gedreht: +x ist jetzt rechts')

-- Brücke darüber
leer()
bild(ich, car(3.5, 0, 150, 1, 9))
assert(#rechtecke == 0, 'auf der Brücke zählt nicht')

-- Von hinten: nur wer deutlich schneller ist und in meine Richtung fährt
bild(ich, car(0, -40, 230))
assert(texte[1] == 'Von hinten, 40 m', tostring(texte[1]))
leer()
bild(ich, car(3, -30, 230))
assert(texte[1] == 'Hinten links, 30 m', tostring(texte[1]))
leer()
bild(ich, car(0, -40, 160))
assert(#rechtecke == 0, 'kaum schneller: still')
bild(ich, car(0, -40, 230, -1))
assert(#rechtecke == 0, 'Gegenverkehr: still')

-- Kurz nachlaufen, dann weg
bild(ich, car(3.5, 0, 150))
bild(ich, car(0, 500, 100), 0.5)
assert(#rechtecke > 0, 'läuft kurz nach')
bild(ich, car(0, 500, 100), 1.5)
assert(#rechtecke == 0, 'dann weg')

-- Im Replay und bei fremder Kamera nichts
sim.isReplayActive = true
bild(ich, car(3.5, 0, 150))
assert(#rechtecke == 0, 'Replay')
sim.isReplayActive, sim.focusedCar = false, 1
bild(ich, car(3.5, 0, 150))
assert(#rechtecke == 0, 'Kamera auf anderem Auto')
sim.focusedCar = 0

-- Abschalten über das Menü bleibt gespeichert
klick = true menue() klick = false
assert(speicher['linkespur/radar'] == false, 'nicht gespeichert')
bild(ich, car(3.5, 0, 150))
assert(#rechtecke == 0, 'aus heißt aus')
