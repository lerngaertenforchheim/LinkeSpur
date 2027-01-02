-- Prüft regen.lua mit einem nachgebauten Spiel. Aufruf: luajit regen_test.lua regen.lua
local vmt = {}
vmt.__add = function (a, b) return vec3(a.x + b.x, a.y + b.y, a.z + b.z) end
function vec3(x, y, z) return setmetatable({ x = x, y = y, z = z }, vmt) end
function vec2(x, y) return { x = x, y = y } end
function rgbm(r, g, b, m) return { r = r, g = g, b = b, mult = m } end

-- Wie im Spiel: ein Feld, das es nicht gibt, ist ein Fehler.
local function streng(t, was) return setmetatable(t, { __index = function (_, k) error(was .. ' hat kein Feld ' .. tostring(k)) end }) end

local speicher, geteilt, menue, klick = {}, {}, nil, false
local striche, flaechen, kauf, dach = {}, 0, false, -1
local wetter = streng({ rainIntensity = 0 }, 'Wetter')
local sim = streng({ focusedCar = 0, frame = 100, isInMainMenu = false, isVRConnected = false, weatherConditions = wetter }, 'sim')
local auto = streng({ position = vec3(0, 0, 0), speedKmh = 0 }, 'Auto')
ac = {
  getSim = function () return sim end, getCar = function () return auto end,
  getUI = function () return { windowSize = vec2(1920, 1080) } end,
  load = function (k) return geteilt[k] end,
  CSPModuleID = { RainFX = 'rain_fx' },
  isModuleActive = function () return kauf end,
  storage = function (k, d)
    if speicher[k] == nil then speicher[k] = d end
    return { get = function () return speicher[k] end, set = function (_, v) speicher[k] = v end }
  end
}
physics = { raycastTrack = function () return dach end }
ui = {
  Icons = { Info = 1 }, OnlineExtraFlags = { Tool = 1 },
  transparentWindow = function (_, _, _, _, _, f) f() end,
  drawRectFilled = function () flaechen = flaechen + 1 end,
  drawLine = function (a, b, farbe, dick)
    assert(a.x == a.x and a.y == a.y and b.x == b.x and b.y == b.y, 'keine Zahl')
    assert(farbe.mult >= 0 and farbe.mult <= 1 and dick > 0)
    striche[#striche + 1] = { x = a.x, y = a.y, bx = b.x, by = b.y }
  end,
  text = function () end, checkbox = function () return klick end,
  registerOnlineExtra = function (_, _, _, f) menue = f end
}
script = {}
dofile(arg[1])

local function bild(sekunden)
  for _ = 1, (sekunden or 2) * 60 do
    striche, flaechen = {}, 0
    sim.frame = sim.frame + 1
    script.update(1 / 60)
    script.drawUI()
  end
  return #striche
end

assert(bild() == 0, 'trocken: nichts malen')

wetter.rainIntensity = 0.3
local leicht = bild()
assert(leicht > 60, 'leichter Regen: Striche fehlen')
wetter.rainIntensity = 1
local stark = bild()
assert(stark > leicht and stark <= 520, 'Wolkenbruch: mehr Striche')
for _, s in ipairs(striche) do assert(s.by > s.y, 'im Stand fällt er nach unten') end

-- Bei Tempo kommt er von vorn, also auch nach oben weg
auto.speedKmh = 200
bild()
local hoch = 0
for _, s in ipairs(striche) do if s.by < s.y then hoch = hoch + 1 end end
assert(hoch > 20, 'bei Tempo kommt nichts entgegen')
auto.speedKmh = 0

-- Wer selbst Tropfen malt, dem wird nicht dazwischengemalt
for _ = 1, 120 do
  striche = {}
  sim.frame = sim.frame + 1
  geteilt['linkespur.regen'] = sim.frame
  script.update(1 / 60)
  script.drawUI()
end
assert(#striche == 0, 'die Filmkamera malt schon')
assert(bild() > 0, 'Kamera weg: wieder malen')

dach = 4
assert(bild() == 0, 'im Tunnel regnet es nicht')
dach = -1
assert(bild() > 0)

sim.isInMainMenu = true
assert(bild() == 0, 'im Menü nicht')
sim.isInMainMenu = false

klick = true
menue()
klick = false
assert(bild() == 0, 'abgeschaltet')
klick = true
menue()
klick = false
assert(bild() > 0, 'wieder an')

-- Darf das Skript keinen Strahl schießen, regnet es trotzdem
physics = nil
assert(bild() > 0)

-- Nennt das Spiel keine Regenstärke, zählt die Wetterart
sim.weatherConditions = nil
sim.weatherType = 7
assert(bild() > 0, 'Regenwetter ohne Stärke')
sim.weatherType = 15
assert(bild() == 0, 'klarer Himmel')
sim.weatherConditions, sim.weatherType = wetter, 7

-- Mit dem Kaufpatch bleibt alles beim Spiel
kauf = true
script, striche = {}, {}
dofile(arg[1])
assert(bild() == 0, 'RainFX malt selbst')
print('ok')
