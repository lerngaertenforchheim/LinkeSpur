-- Prüft rennen.lua mit einem nachgebauten Spiel. Aufruf: luajit rennen_test.lua rennen.lua
function vec2(x, y) return { x = x, y = y } end
function rgbm(r, g, b, m) return { r, g, b, m } end

local LANG, R = 1000, 1000 / (2 * math.pi)
local cars, weg, texte, speicher, menue, klick = {}, {}, {}, {}, nil, false
local sim = { carsCount = 2, currentSessionIndex = 0, isSessionStarted = true, isReplayActive = false }
local sitzung = { type = 2 }
ac = {
  SessionType = { Practice = 1, Qualify = 2, Race = 3 },
  getSim = function () return sim end, getCar = function (i) return cars[i] end,
  getSession = function () return sitzung end,
  getDriverName = function (i) return i == 1 and 'Tim Müller-Lüdenscheidt' or 'Ich' end,
  getUI = function () return { windowSize = vec2(1920, 1080) } end,
  storage = function (k, d)
    if speicher[k] == nil then speicher[k] = d end
    return { get = function () return speicher[k] end, set = function (_, v) speicher[k] = v end }
  end
}
ui = {
  Icons = { Info = 1 }, OnlineExtraFlags = { Tool = 1 },
  transparentWindow = function (_, _, _, _, _, f) f() end,
  drawRectFilled = function () end, pushDWriteFont = function () end, popDWriteFont = function () end,
  measureDWriteText = function (t, s) return vec2(#t * s / 2, s) end,
  dwriteDrawText = function (t) texte[#texte + 1] = t end, text = function () end,
  checkbox = function () return klick end,
  registerOnlineExtra = function (_, _, _, f) menue = f end
}
script = {}
RUNDEN = 3
dofile(arg[1])

-- Eine runde Strecke: die Linie liegt bei Meter 0.
local function setze(i, m)
  weg[i] = m
  local s = (m % LANG) / LANG
  local c = cars[i] or { isConnected = true, bestLapTimeMs = 0, lapCount = 0, isInPit = false, isInPitlane = false }
  c.splinePosition, c.position = s, { x = R * math.cos(s * 2 * math.pi), y = 0, z = R * math.sin(s * 2 * math.pi) }
  cars[i] = c
end
local function bild(dt)
  texte = {}
  script.update(dt or 0.02)
  script.drawUI()
  return table.concat(texte, '|')
end
local function fahre(sek, v0, v1)
  local t
  for _ = 1, math.floor(sek / 0.02 + 0.5) do
    setze(0, weg[0] + v0 * 0.02) setze(1, weg[1] + v1 * 0.02)
    t = bild()
  end
  return t
end

-- Qualifying: es zählt die beste Runde, die das Spiel kennt.
setze(0, 100) setze(1, 300)
cars[0].bestLapTimeMs, cars[1].bestLapTimeMs = 92345, 91000
local t = bild()
assert(t:find('P2 / 2', 1, true) and t:find('1:31,000', 1, true) and t:find('1:32,345', 1, true), t)
assert(t:find('Tim Müller', 1, true) and not t:find('Lüdenscheidt', 1, true), 'langer Name wird gekürzt: ' .. t)

-- Rennen: vor dem Start stehen beide hinter der Linie.
sim.currentSessionIndex, sim.isSessionStarted, sitzung = 1, false, { type = 3 }
cars = {}
setze(0, -10) setze(1, -18)
t = bild()
assert(t:find('Startplatz 1', 1, true) and t:find('ab der Ziellinie', 1, true), t)
assert(not t:find('s zurück', 1, true) and not t:find('s vorn', 1, true), 'vor dem Start kein Abstand: ' .. t)

-- Grün. Die Uhr läuft erst ab der Linie.
sim.isSessionStarted = true
t = fahre(0.1, 20, 18)
assert(t:find('P1 / 2', 1, true) and t:find('ab der Ziellinie', 1, true) and not t:find('Runde 1', 1, true), t)
t = fahre(2, 50, 48)
assert(t:find('Runde 1 / 3', 1, true) and t:find('s zurück', 1, true), t)

-- Nach einer Runde steht die Zeit da: 1000 m mit 50 m/s sind 20 Sekunden.
t = fahre(20, 50, 48)
assert(t:find('Runde 2 / 3', 1, true) and (t:find('0:20,0', 1, true) or t:find('0:19,9', 1, true)), t)
local vorn = t:match('(%d+,%d) s zurück')
vorn = vorn and tonumber((vorn:gsub(',', '.')))
assert(vorn and vorn > 0.8 and vorn < 1.3, 'Abstand (rund 1 s erwartet): ' .. t)

-- Zurückrollen über die Linie und wieder vor zählt nicht doppelt.
while (weg[0] % LANG) > 5 do fahre(0.02, 50, 48) end
local vorher = bild():match('Runde (%d)')
fahre(1, -20, 48) t = fahre(1, 20, 48)
assert(t:match('Runde (%d)') == vorher, 'gezählt: ' .. t)

-- Der andere überholt: er liegt vorn.
t = fahre(12, 30, 70)
assert(t:find('P2 / 2', 1, true) and t:find('s vorn', 1, true), t)

-- Zurück an die Box: die halbe Runde zählt nicht.
RUNDEN = 20
while math.abs(weg[0] % LANG - 500) > 5 do fahre(0.02, 30, 60) end -- mitten in der Runde
local runde = tonumber(bild():match('Runde (%d+)'))
cars[0].isInPit = true
setze(0, weg[0] - (weg[0] % LANG) + LANG - 30) -- weit gesprungen, kurz vor die Linie
fahre(0.1, 0, 60)
cars[0].isInPit = false
t = fahre(2, 30, 60)
assert(tonumber(t:match('Runde (%d+)')) == runde, 'aus der Box gezählt: ' .. t)
while (weg[0] % LANG) > 40 do fahre(0.02, 50, 60) end
t = fahre(17, 50, 60)
assert(tonumber(t:match('Runde (%d+)')) == runde, 'zu früh gezählt: ' .. t)
t = fahre(3, 50, 60)
assert(tonumber(t:match('Runde (%d+)')) == runde + 1, 'volle Runde nicht gezählt: ' .. t)

-- Bis ins Ziel: dann steht die Gesamtzeit, Reihenfolge nach Ankunft.
RUNDEN = runde + 2
t = fahre(80, 60, 70)
assert(t:find('Im Ziel', 1, true) and t:find('P2 / 2', 1, true), t)

-- Der Sieger ist da: ein Überrundeter ist an der Linie auch fertig, mit Rundenrückstand.
sim.currentSessionIndex, sim.isSessionStarted, RUNDEN = 7, false, 2
cars = {}
setze(0, -10) setze(1, -18) bild()
sim.isSessionStarted = true
t = fahre(48, 60, 20) -- ich fahre 2 Runden in gut 33 s, er schafft in 48 s keine ganze
assert(t:find('Im Ziel', 1, true) and t:find('P1 / 2', 1, true), t)
local zeitIch = t:match('Im Ziel|([%d:,]+)')
t = fahre(20, 60, 20) -- meine Auslaufrunde ändert nichts
assert(t:match('Im Ziel|([%d:,]+)') == zeitIch, 'Zeit nach dem Ziel verändert: ' .. t)
t = fahre(40, 60, 20)
assert(t:find('1 Runde zurück', 1, true) and t:find('P1 / 2', 1, true), t)

-- Neue Sitzung: alles auf Anfang.
sim.currentSessionIndex, sim.isSessionStarted = 2, false
setze(0, -10) setze(1, -18)
t = bild()
assert(t:find('Startplatz 1', 1, true) and not t:find('Im Ziel', 1, true), t)

-- Wer erst mitten im Rennen dazukommt, bekommt keine erfundene Gesamtzeit.
RUNDEN = 3
sim.currentSessionIndex, sim.isSessionStarted, sim.timeToSessionStart = 3, true, -90000
cars = {}
setze(0, 500) setze(1, 400)
cars[0].lapCount, cars[1].lapCount = 1, 1
t = fahre(1, 30, 30)
assert(t:find('Runde 2 / 3', 1, true) and not t:find('Gesamt', 1, true), t)
t = fahre(4, 30, 30)
assert(t:find('3,3 s zurück', 1, true) or t:find('3,4 s zurück', 1, true), 'Abstand nach dem Dazukommen: ' .. t)

-- Abschalten im Menü, nichts in der Wiederholung.
sim.isReplayActive = true assert(bild() == '') sim.isReplayActive = false
klick = true menue() klick = false
assert(bild() == '', 'ausgeschaltet bleibt es aus')
print('ok')
