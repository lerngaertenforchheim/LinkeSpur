-- Prüft kurven.lua mit einer nachgebauten Strecke. Aufruf: luajit kurven_test.lua kurven.lua
function vec3(x, y, z) return { x = x, y = y, z = z } end
function vec2(x, y) return { x = x, y = y } end
function rgbm(r, g, b, m) return { r, g, b, m } end

local function streng(t, was) return setmetatable(t, { __index = function (_, k) error(was .. ' hat kein Feld ' .. tostring(k)) end }) end

-- Ein Rundkurs aus vier Geraden und vier Rechtsbögen zu je 90 Grad. Rechts von
-- +z liegt in dieser Welt -x.
local GERADE, R, LAENGE, spur = 200, 120, 0, {}
local function baue(gerade, r)
  GERADE, R, spur = gerade, r, {}
  local x, z, w = 0, 0, 0
  local function geh(ds, dw)
    w = w + dw
    x, z = x - math.sin(w) * ds, z + math.cos(w) * ds
    spur[#spur + 1] = { x = x, z = z }
  end
  for _ = 1, 4 do
    for _ = 1, gerade * 2 do geh(0.5, 0) end
    local schritte = math.floor(r * math.pi / 2 * 2 + 0.5)
    for _ = 1, schritte do geh(r * math.pi / 2 / schritte, math.pi / 2 / schritte) end
  end
  LAENGE = #spur * 0.5
end
local function ort(w)
  local i = math.floor((w % 1) * #spur) + 1
  local p = spur[(i - 1) % #spur + 1]
  return vec3(p.x, 0, p.z)
end

local cars, linien, dreiecke, texte, speicher, menue, keineLinie = {}, {}, 0, {}, {}, nil, false
local autoX = 0 -- wo das erste Dreieck steht: das Auto auf der Karte
local simFelder = { isReplayActive = false, focusedCar = 0, trackLengthM = 0 }
local sim = setmetatable({}, { __index = function (_, k) local v = simFelder[k] if v == nil then error('sim hat kein Feld ' .. k) end return v end })
ac = {
  getSim = function () return sim end, getCar = function (i) return cars[i] end,
  getUI = function () return { windowSize = vec2(1920, 1080) } end,
  storage = function (k, d)
    if speicher[k] == nil then speicher[k] = d end
    return { get = function () return speicher[k] end, set = function (_, v) speicher[k] = v end }
  end,
  trackProgressToWorldCoordinate = ort,
  worldCoordinateToTrackProgress = function (p)
    if keineLinie then return -1 end
    local beste, wo = 1e18, 0
    for i, q in ipairs(spur) do
      local d = (q.x - p.x) ^ 2 + (q.z - p.z) ^ 2
      if d < beste then beste, wo = d, i end
    end
    return (wo - 1) / #spur
  end
}
ui = {
  Icons = { Info = 1 }, OnlineExtraFlags = { Tool = 1 },
  transparentWindow = function (_, _, _, _, _, f) f() end,
  drawRectFilled = function () end,
  drawLine = function (a, b, farbe, dick) linien[#linien + 1] = { a = a, b = b, farbe = farbe, dick = dick } end,
  drawTriangleFilled = function (spitze) dreiecke = dreiecke + 1 if dreiecke == 1 then autoX = spitze.x end end,
  pushDWriteFont = function () end, popDWriteFont = function () end,
  dwriteDrawText = function (t) texte[#texte + 1] = t end, text = function () end,
  checkbox = function () return true end,
  registerOnlineExtra = function (_, _, _, f) menue = f end
}
script = {}
dofile(arg[1])

-- Ein Auto bei Meter s der Linie, in Fahrtrichtung (vor = 1) oder dagegen.
local function setze(s, vor, abseits, kmh)
  local a, b = ort(s / LAENGE), ort((s + 2) / LAENGE)
  local lx, lz = (b.x - a.x) * vor, (b.z - a.z) * vor
  local n = math.sqrt(lx * lx + lz * lz)
  lx, lz = lx / n, lz / n
  local rx, rz = -lz, lx
  local x, z = a.x + rx * (abseits or 0), a.z + rz * (abseits or 0)
  local function rad(q) return streng({ position = vec3(x + rx * q + lx * 1.3, 0.3, z + rz * q + lz * 1.3) }, 'Rad') end
  cars[0] = streng({ position = vec3(x, 0, z), look = vec3(lx, 0, lz), speedKmh = kmh or 150, wheels = { [0] = rad(-0.8), [1] = rad(0.8) } }, 'Auto')
  simFelder.trackLengthM = LAENGE
end
local function bild()
  linien, dreiecke, texte = {}, 0, {}
  script.update(0.2)
  script.drawUI()
  return table.concat(texte, '|')
end
local function meter(t) return tonumber(t:match('in (%d+) m')) end
local function hat(farbe) for _, l in ipairs(linien) do if l.farbe[1] == farbe[1] and l.farbe[2] == farbe[2] and l.farbe[3] == farbe[3] then return true end end return false end

-- Auf der Geraden, die Kurve kommt.
baue(200, 120)
setze(100, 1)
local t = bild()
assert(t:match('Mittel rechts'), 'mittlere Rechtskurve: ' .. t)
assert(math.abs(meter(t) - 100) <= 20, 'Entfernung: ' .. t)
assert(#linien > 20 and dreiecke == 2, 'Karte, Auto und Pfeil: ' .. #linien .. ' ' .. dreiecke)
assert(hat({ 1, 0.82, 0.12 }), 'die Kurve ist auf der Karte gelb')
local function drin()
  for _, l in ipairs(linien) do
    for _, p in ipairs({ l.a, l.b }) do
      assert(p.x > 0 and p.x < 180 and p.y > 0 and p.y < 220, 'alles bleibt in der Anzeige')
      if l.dick == 4 then assert(p.x > 3.9 and p.x < 176.1 and p.y < 156.1, 'die Straße bleibt in ihrem Feld') end
    end
  end
end
drin()

-- Die Rechtskurve liegt auf der Karte auch rechts.
local rechts, links = 0, 0
for _, l in ipairs(linien) do
  if l.dick == 4 and l.b.x > autoX + 10 then rechts = rechts + 1 elseif l.dick == 4 and l.b.x < autoX - 10 then links = links + 1 end
end
assert(rechts > 0 and links == 0, 'Karte biegt nach rechts ab: ' .. rechts .. ' ' .. links)

-- Mitten in der Kurve.
setze(230, 1)
t = bild()
assert(t:match('rechts|jetzt'), 'in der Kurve: ' .. t)

-- Gegen die Linie gefahren wird aus rechts links.
setze(100, -1)
t = bild()
assert(t:match('Mittel links'), 'Gegenrichtung: ' .. t)
assert(math.abs(meter(t) - 100) <= 20, t)

-- Schärfen.
baue(200, 60)
setze(100, 1)
assert(bild():match('Eng rechts'), table.concat(texte, '|'))
baue(200, 30)
setze(120, 1)
assert(bild():match('Sehr eng rechts'), table.concat(texte, '|'))
baue(200, 260)
setze(100, 1)
assert(bild():match('Leicht rechts'), table.concat(texte, '|'))

-- Weit und breit keine Kurve.
baue(900, 120)
setze(100, 1)
assert(bild() == 'Gerade', table.concat(texte, '|'))

-- Zoom: weit weg viel Straße, kurz vor der Kurve nah dran, und der Pfeil wächst.
local function massstab() -- Bildpunkte je Meter, am längsten Stück Straße gemessen
  local m = 0
  for _, l in ipairs(linien) do
    if l.dick == 4 then m = math.max(m, math.sqrt((l.b.x - l.a.x) ^ 2 + (l.b.y - l.a.y) ^ 2)) end
  end
  return m / 6
end
local function stiel() -- der Schaft des Pfeils unter der Karte
  for _, l in ipairs(linien) do if l.b.y > 161 and l.a.x == l.b.x then return l.a.y - l.b.y end end
end
local function ruhe() for _ = 1, 80 do script.update(0.1) end return bild() end
baue(300, 40)
setze(40, 1) ruhe() drin()
local fern, klein = massstab(), stiel()
setze(285, 1) ruhe() drin()
local nah, gross = massstab(), stiel()
assert(nah > fern * 3, 'kurz davor zoomt die Karte ran: ' .. fern .. ' ' .. nah)
assert(gross > klein * 1.4, 'und der Pfeil wächst: ' .. klein .. ' ' .. gross)
assert(bild():match('Sehr eng rechts'), table.concat(texte, '|'))
setze(40, 1) bild() -- ein Schritt: er gleitet, er springt nicht
assert(massstab() > fern * 1.2 and massstab() < nah * 0.9, 'gleitet: ' .. massstab())
setze(320, 1) ruhe() drin() -- mitten in der Kurve bleibt sie groß im Bild
assert(massstab() > fern * 3, 'in der Kurve: ' .. massstab())

-- Auch weit weg ist die Kurve schon ganz vermessen: eine Haarnadel bleibt eine.
baue(300, 40)
spur = {}
do
  local x, z, w = 0, 0, 0
  local function geh(ds, dw) w = w + dw x, z = x - math.sin(w) * ds, z + math.cos(w) * ds spur[#spur + 1] = { x = x, z = z } end
  for _ = 1, 600 do geh(0.5, 0) end
  for _ = 1, 196 do geh(0.5, math.rad(165) / 196) end
  for _ = 1, 1800 do geh(0.5, 0) end
  LAENGE = #spur * 0.5
end
setze(20, 1) t = ruhe()
assert(t:match('Haarnadel rechts') and meter(t) >= 260, 'von weitem: ' .. t)
setze(295, 1) ruhe() setze(320, 1)
t = bild()
assert(t:match('Haarnadel rechts|jetzt'), 'mittendrin bleibt sie eine Haarnadel: ' .. t)

-- Nichts zeigen: ohne Linie, abseits, ausgeschaltet, in der Wiederholung.
baue(200, 120)
keineLinie = true setze(100, 1) assert(bild() == '' and #linien == 0) keineLinie = false
setze(100, 1, 90) assert(bild() == '' and #linien == 0, 'abseits der Straße')
simFelder.isReplayActive = true setze(100, 1) assert(bild() == '') simFelder.isReplayActive = false
setze(100, 1) menue() assert(bild() == '' and #linien == 0, 'ausgeschaltet bleibt es aus')
menue() assert(bild() ~= '', 'und wieder an')
print('ok')
