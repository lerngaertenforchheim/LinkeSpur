-- Linke Spur: Kurven-Anzeige. Oben klein die Straße vor dir, darunter nur die
-- nächste Kurve und wie scharf sie ist. Gemessen wird an der Linie, die die Map
-- für den Verkehr mitbringt. Läuft als Online-Skript im Custom Shaders Patch.

local SCHRITT = 6                -- m zwischen zwei Messpunkten
local HINTEN, VORN = 5, 70       -- so viele Punkte hinter und vor dem Auto
local WEIT = 300                 -- m, bis dahin wird angekündigt; gemessen weiter, damit die Kurve ganz ist
local B, H, ZEILE = 180, 160, 58 -- Bildpunkte: Breite, Karte, Zeile der Kurve
local KURVE = 1 / 350            -- ab dieser Krümmung (1 durch Halbmesser) zählt es
local UNTEN = H - 26             -- hier steht das Auto auf der Karte
local NAH = 55                   -- m, näher zoomt die Karte nicht ran

local sim = ac.getSim()
local WEISS, LEISE = rgbm(1, 1, 1, 1), rgbm(1, 1, 1, 0.4)
local GRUND = rgbm(0.07, 0.07, 0.08, 0.72)
local GELB, ORANGE, ROT = rgbm(1, 0.82, 0.12, 1), rgbm(1, 0.55, 0.1, 1), rgbm(1, 0.27, 0.2, 1)

local an = ac.storage('linkespur/kurven', true)
local takt, bahn, kurve = 0, nil, nil
local ziel, sicht = nil, nil     -- Zoom: wohin er will und wo er gerade steht

local function feld(ding, name, sonst)
  local ok, wert = pcall(function () return ding[name] end)
  if ok and wert ~= nil then return wert end
  return sonst
end

-- Richtung am Boden, Länge 1
local function flach(x, z)
  local n = math.sqrt(x * x + z * z)
  if n > 0.001 then return x / n, z / n end
end

local function farbe(r)
  return r < 45 and ROT or r < 85 and ORANGE or r < 170 and GELB or WEISS
end

local function grad(r, winkel)
  if winkel >= 135 and r < 70 then return 'Haarnadel' end
  return r < 45 and 'Sehr eng' or r < 85 and 'Eng' or r < 170 and 'Mittel' or 'Leicht'
end

-- Vorn ist die Blickrichtung. Rechts kommt aus den Vorderrädern (0 links, 1
-- rechts), so stimmt links und rechts in jeder Welt.
local function achsen(auto)
  local vx, vz = flach(auto.look.x, auto.look.z)
  local l, r = auto.wheels[0].position, auto.wheels[1].position
  local rx, rz = flach(r.x - l.x, r.z - l.z)
  if vx and rx then return vx, vz, rx, rz end
end

-- Die nächste Kurve ab dem Auto: wie weit, wie herum, wie weit gedreht und wie
-- eng. dreh[i] ist die Drehung an Punkt i, rechts herum ist positiv.
local function suche(dreh, k, n)
  local i = 0
  while i <= n and i * SCHRITT <= WEIT do
    if k[i] and math.abs(k[i]) > KURVE then
      local sinn = k[i] > 0 and 1 or -1
      local bis, eng, luecke, j = i, 0, 0, i
      while j <= n and luecke < 2 do
        local x = (k[j] or 0) * sinn
        if x > KURVE * 0.6 then bis, luecke, eng = j, 0, math.max(eng, x) else luecke = luecke + 1 end
        j = j + 1
      end
      local summe = 0
      for m = i, bis do summe = summe + (dreh[m] or 0) * sinn end
      local winkel = math.deg(summe)
      if winkel >= 12 then return { weg = i * SCHRITT, lang = (bis - i + 1) * SCHRITT, rechts = sinn > 0, winkel = math.min(winkel, 270), r = 1 / eng } end
      i = bis + 1
    else
      i = i + 1
    end
  end
end

-- Punkte der Linie um das Auto, in Fahrtrichtung.
local function messen()
  local ich = ac.getCar(0)
  if not ich or not an:get() or feld(sim, 'isReplayActive', false) or feld(sim, 'focusedCar', 0) ~= 0 then return end
  local laenge = feld(sim, 'trackLengthM', 0)
  local ok, weg = pcall(ac.worldCoordinateToTrackProgress, ich.position)
  if not ok or not weg or weg < 0 or laenge < 300 or not feld(ac, 'trackProgressToWorldCoordinate') then return end
  local function ort(i) return ac.trackProgressToWorldCoordinate((weg + i * SCHRITT / laenge) % 1) end
  local p, da = ich.position, ort(0)
  -- Abseits der Linie (Parkplatz, Nebenstraße, andere Ebene) wird nichts gezeigt.
  if (da.x - p.x) ^ 2 + (da.z - p.z) ^ 2 > 40 ^ 2 or math.abs(da.y - p.y) > 8 then return end
  local vx, vz, rx, rz = achsen(ich)
  if not vx then return end
  local naechst = ort(1)
  local sinn = (naechst.x - da.x) * vx + (naechst.z - da.z) * vz >= 0 and 1 or -1
  local punkte, von, bis = { [0] = da }, 0, 0
  -- Wo die Linie springt (Ende einer Bergstrecke), hört das Messen auf.
  for i = 1, VORN do
    local q = ort(i * sinn)
    if (q.x - punkte[i - 1].x) ^ 2 + (q.z - punkte[i - 1].z) ^ 2 > (3 * SCHRITT) ^ 2 then break end
    punkte[i], bis = q, i
  end
  for i = -1, -HINTEN, -1 do
    local q = ort(i * sinn)
    if (q.x - punkte[i + 1].x) ^ 2 + (q.z - punkte[i + 1].z) ^ 2 > (3 * SCHRITT) ^ 2 then break end
    punkte[i], von = q, i
  end
  local hand = vx * rz - vz * rx >= 0 and 1 or -1
  local dreh, k = {}, {}
  for i = von + 1, bis - 1 do
    local ax, az = punkte[i].x - punkte[i - 1].x, punkte[i].z - punkte[i - 1].z
    local bx, bz = punkte[i + 1].x - punkte[i].x, punkte[i + 1].z - punkte[i].z
    dreh[i] = math.atan2(ax * bz - az * bx, ax * bx + az * bz) * hand
  end
  -- Über drei Punkte gemittelt, sonst zappelt die Anzeige auf unruhigen Linien.
  for i = von + 2, bis - 2 do k[i] = (dreh[i - 1] + dreh[i] + dreh[i + 1]) / (3 * SCHRITT) end
  return { punkte = punkte, k = k, von = von, bis = bis }, suche(dreh, k, bis - 2)
end

-- Wohin der Zoom will: bis zur Kurve und ein Stück hinein. Weit weg sieht man
-- viel Straße, kurz davor die Kurve groß, und der Pfeil darunter wächst mit.
local function blick(ich)
  local vx, vz, rx, rz = achsen(ich)
  if not vx then return end
  local weit = math.max(120, feld(ich, 'speedKmh', 0) * 1.5)
  if kurve then weit = kurve.weg + math.min(kurve.lang, 70) + 10 end
  local p, links, rechts, vorn = ich.position, 0, 0, NAH
  for i = 0, math.min(bahn.bis, math.ceil(math.min(weit, WEIT) / SCHRITT)) do
    local dx, dz = bahn.punkte[i].x - p.x, bahn.punkte[i].z - p.z
    local quer = dx * rx + dz * rz
    links, rechts = math.min(links, quer), math.max(rechts, quer)
    vorn = math.max(vorn, dx * vx + dz * vz)
  end
  local mass = math.min((UNTEN - 10) / vorn, (B - 24) / math.max(1, rechts - links))
  local nah = 1 - math.max(0, math.min(1, ((kurve and kurve.weg or 200) - 20) / 180))
  -- mass: Bildpunkte je Meter, x: wo das Auto quer steht, gross: Maß des Pfeils
  return { mass = mass, x = math.max(36, math.min(B - 36, B / 2 - (links + rechts) / 2 * mass)), gross = 0.75 + 0.45 * nah }
end

function script.update(dt)
  takt = takt - dt
  if takt <= 0 then
    takt = 0.1
    local war = kurve
    bahn, kurve = messen()
    -- Mittendrin bleibt ihr Name stehen, sonst würde die Haarnadel beim Durchfahren zu „Eng“.
    if war and kurve and kurve.weg == 0 and war.weg < 20 and war.rechts == kurve.rechts then
      kurve.winkel, kurve.r = math.max(kurve.winkel, war.winkel), math.min(kurve.r, war.r)
    end
    ziel = bahn and blick(ac.getCar(0))
  end
  if not ziel then sicht = nil return end
  if not sicht then sicht = { mass = ziel.mass, x = ziel.x, gross = ziel.gross } return end
  local t = 1 - math.exp(-dt * 3) -- gleitet in gut einer Sekunde hin, ohne Sprung
  for name, wert in pairs(ziel) do sicht[name] = sicht[name] + (wert - sicht[name]) * t end
end

local function strich(a, b, f, dick) ui.drawLine(a, b, f, dick) end

-- Schneidet ein Stück Straße am Rand des Kartenfelds ab.
local function kante(p, q, t0, t1)
  if p == 0 then
    if q >= 0 then return t0, t1 end
    return
  end
  local t = q / p
  if p < 0 then t0 = math.max(t0, t) else t1 = math.min(t1, t) end
  if t0 <= t1 then return t0, t1 end
end

local function schnitt(x1, y1, x2, y2)
  local dx, dy = x2 - x1, y2 - y1
  local t0, t1 = kante(-dx, x1 - 4, 0, 1)
  if t0 then t0, t1 = kante(dx, B - 4 - x1, t0, t1) end
  if t0 then t0, t1 = kante(-dy, y1 - 4, t0, t1) end
  if t0 then t0, t1 = kante(dy, H - 4 - y1, t0, t1) end
  if t0 then return vec2(x1 + t0 * dx, y1 + t0 * dy), vec2(x1 + t1 * dx, y1 + t1 * dy) end
end

local function karte(ich)
  local vx, vz, rx, rz = achsen(ich)
  if not vx then return end
  local mass, mx, p = sicht.mass, sicht.x, ich.position
  local lx, ly
  for i = bahn.von, bahn.bis do
    local q = bahn.punkte[i]
    local dx, dz = q.x - p.x, q.z - p.z
    local x, y = mx + (dx * rx + dz * rz) * mass, UNTEN - (dx * vx + dz * vz) * mass
    if lx then
      local a, b = schnitt(lx, ly, x, y)
      if a then
        local k = math.abs(bahn.k[i] or 0)
        strich(a, b, i <= 0 and LEISE or k > 0 and farbe(1 / k) or WEISS, 4)
      end
    end
    lx, ly = x, y
  end
  ui.drawTriangleFilled(vec2(mx, UNTEN - 7), vec2(mx + 5, UNTEN + 5), vec2(mx - 5, UNTEN + 5), WEISS)
end

-- Ein Pfeil, der genau so weit abknickt wie die Kurve.
local function pfeil(x, y, winkel, rechts, f, g)
  local s, w, r = rechts and 1 or -1, math.rad(math.min(winkel, 180)), 11 * g
  local mitte = x + s * r
  local alt = vec2(x, y)
  strich(vec2(x, y + 14 * g), alt, f, 5)
  for i = 1, 8 do
    local t = w * i / 8
    local neu = vec2(mitte - s * r * math.cos(t), y - r * math.sin(t))
    strich(alt, neu, f, 5)
    alt = neu
  end
  local ex, ey = s * math.sin(w), -math.cos(w)
  local spitze, h = vec2(alt.x + ex * 9 * g, alt.y + ey * 9 * g), 7 * g
  ui.drawTriangleFilled(spitze, vec2(alt.x - ey * h, alt.y + ex * h), vec2(alt.x + ey * h, alt.y - ex * h), f)
end

local function zeile()
  local y = H + 2
  ui.drawRectFilled(vec2(0, y), vec2(B, y + ZEILE), GRUND, 2)
  if not kurve then
    ui.dwriteDrawText('Gerade', 20, vec2(16, y + 17), LEISE)
    return
  end
  local f = farbe(kurve.r)
  pfeil(kurve.rechts and 24 or 44, y + 30, kurve.winkel, kurve.rechts, f, sicht.gross) -- mittig in seinem Feld
  ui.dwriteDrawText(grad(kurve.r, kurve.winkel) .. (kurve.rechts and ' rechts' or ' links'), 17, vec2(70, y + 9), f)
  local weg = kurve.weg < 10 and 'jetzt' or string.format('in %d m', math.floor(kurve.weg / 10 + 0.5) * 10)
  ui.dwriteDrawText(weg, 15, vec2(70, y + 33), WEISS)
end

function script.drawUI()
  if not bahn or not sicht or not an:get() then return end
  local ich = ac.getCar(0)
  if not ich then return end
  local fenster = ac.getUI().windowSize
  -- Unten links neben der Mitte, gegenüber vom Radar.
  ui.transparentWindow('linkeSpurKurven', vec2(fenster.x / 2 - 230 - B, fenster.y - 190 - H - ZEILE - 2), vec2(B, H + ZEILE + 2), true, false, function ()
    ui.drawRectFilled(vec2(0, 0), vec2(B, H), GRUND, 2)
    karte(ich)
    ui.pushDWriteFont('Bahnschrift')
    zeile()
    ui.popDWriteFont()
  end)
end

pcall(function ()
  ui.registerOnlineExtra(ui.Icons.Info, 'Kurven', function () return true end, function ()
    if ui.checkbox('Kurven anzeigen', an:get()) then an:set(not an:get()) end
    ui.text('Gelb: Kurve. Orange: eng. Rot: sehr eng.')
  end, nil, ui.OnlineExtraFlags.Tool)
end)
