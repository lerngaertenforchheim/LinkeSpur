-- Linke Spur: Rennen. Platz, Abstände und Zeiten im Spiel.
-- Jede Uhr startet erst, wenn das Auto nach dem Start über die Ziellinie fährt.
-- Läuft als Online-Skript im Custom Shaders Patch und kommt direkt vom Server.
-- RUNDEN kommt vom Server davor, 0: Rennen auf Zeit.

local MARKEN = 50  -- Messpunkte je Runde, an ihnen wird der Abstand gemessen
local SPRUNG = 60  -- m in einem Bild: das war ein Sprung an die Box, keine Fahrt
local B, KOPF, ZEILE, MAX = 440, 62, 24, 8

local sim = ac.getSim()
local WEISS, LEISE = rgbm(1, 1, 1, 1), rgbm(1, 1, 1, 0.55)
local GRUND, GELB, ICH = rgbm(0.07, 0.07, 0.08, 0.82), rgbm(1, 0.82, 0.12, 1), rgbm(1, 1, 1, 0.09)
local RENNEN = ac.SessionType and ac.SessionType.Race or 3

local an = ac.storage('linkespur/rennen', true)
local autos, liste, uhr = {}, {}, 0
local sitzung, rennen, gestartet, spaet, flagge

local function feld(ding, name, sonst)
  local ok, wert = pcall(function () return ding[name] end)
  if ok and wert ~= nil then return wert end
  return sonst
end

local function name(i)
  local ok, n = pcall(function () return ac.getDriverName(i) end)
  if ok and n and n ~= '' then return n end
  return 'Fahrer ' .. (i + 1)
end

-- Namen auf 18 Zeichen, ohne einen Umlaut zu zerschneiden.
local function kurz(t)
  if #t <= 18 then return t end
  local k = 18
  while k > 0 and t:byte(k + 1) >= 128 and t:byte(k + 1) < 192 do k = k - 1 end
  return t:sub(1, k)
end

-- Je Auto: wo es zuletzt war (s, ort), wie oft über die Linie (n), seit wann die
-- Uhr läuft (start), die laufende Runde, Messpunkte (marke, k) und wie oft es
-- wieder hinter die Linie geraten ist (zurueck).
local function neu() return { n = 0, marke = {}, zurueck = 0 } end

local function reset()
  autos, liste, uhr, gestartet, flagge = {}, {}, 0, false, false
end

-- Wie weit jemand ist, in Runden. Wer noch hinter der Linie steht, ist knapp unter null.
local function weit(a)
  if not a.start then return a.s > 0.5 and a.s - 1 or a.s end
  return a.n - 1 - a.zurueck + a.s
end

local function ueberLinie(a)
  if a.fertig then return end -- die Auslaufrunde zählt nicht mehr
  if a.zurueck > 0 then -- zurückgerollt oder aus der Box: zählt nicht noch einmal
    a.zurueck, a.runde = a.zurueck - 1, a.runde or uhr
    return
  end
  if not a.start then
    a.start, a.runde, a.n = uhr, uhr, 1
    return
  end
  if a.runde then a.letzte = uhr - a.runde end -- nach einem Sprung ohne Zeit
  a.runde, a.n = uhr, a.n + 1
  -- Nach dem Sieger ist für jeden an der Linie Schluss, auch für Überrundete.
  if rennen and RUNDEN > 0 and (flagge or a.n > RUNDEN) then a.fertig, a.ziel, flagge = uhr - a.start, uhr, true end
end

local function messen(a, c, dt)
  local s, p = c.splinePosition, c.position
  if a.s then
    local dx, dz = p.x - a.ort.x, p.z - a.ort.z
    local weg = math.max(SPRUNG, 150 * dt) -- nach einem Ruckler darf es mehr sein
    if dx * dx + dz * dz > weg * weg then -- Sprung, etwa zurück an die Box
      a.runde = nil
      local box = feld(c, 'isInPit', false) or feld(c, 'isInPitlane', false)
      if a.start and (s - a.s > 0.5 or box and s > 0.5 and a.zurueck == 0) then
        a.zurueck = a.zurueck + 1 -- wieder vor der Linie: die angefangene Runde ist weg
      elseif a.s - s > 0.5 and a.zurueck > 0 then
        a.zurueck = a.zurueck - 1
      end
    elseif a.s > 0.75 and s < 0.25 then
      ueberLinie(a)
    elseif a.start and a.s < 0.25 and s > 0.75 then
      a.zurueck = a.zurueck + 1
    end
  end
  -- Wer erst mitten im Rennen auftaucht: Runden vom Spiel übernehmen, die Zeit davor fehlt.
  local runden = not a.s and rennen and feld(c, 'lapCount', 0) or 0
  if not a.s and rennen and (spaet or runden > 0) then a.start, a.n, a.spaet = uhr, runden + 1, true end
  a.s, a.ort = s, { x = p.x, z = p.z }
  if a.fertig then return end
  local k = math.floor(weit(a) * MARKEN)
  if not a.k or k > a.k then a.marke[k] = uhr end -- wann er hier ankam
  a.k = k
end

-- Sekunden zwischen mir und ihm, positiv: er liegt vorn.
local function abstand(ich, er)
  if ich.fertig and er.fertig then return ich.ziel - er.ziel end
  if ich.fertig or er.fertig then return nil end
  local vorn, hinten, vz = ich, er, -1
  if weit(er) > weit(ich) then vorn, hinten, vz = er, ich, 1 end
  local k = hinten.k
  if k and vorn.marke[k] and hinten.marke[k] then return vz * (hinten.marke[k] - vorn.marke[k]) end
end

local function vorher(x, y)
  local a, b = x.a, y.a
  if rennen then
    local wa, wb = a.fertig and a.n - 1 or weit(a), b.fertig and b.n - 1 or weit(b)
    if wa ~= wb then return wa > wb end
    if a.fertig and b.fertig then return a.ziel < b.ziel end
    if a.fertig or b.fertig then return a.fertig ~= nil end
  else -- im Training und Qualifying zählt die beste Runde
    local ba, bb = x.beste or math.huge, y.beste or math.huge
    if ba ~= bb then return ba < bb end
  end
  return x.i < y.i
end

function script.update(dt)
  local i = feld(sim, 'currentSessionIndex', 0)
  local ok, s = pcall(function () return ac.getSession(i) end)
  local art = ok and s and feld(s, 'type') or feld(sim, 'raceSessionType')
  local los = feld(sim, 'isSessionStarted')
  if los == nil then los = feld(sim, 'timeToSessionStart', 0) <= 0 end
  if i ~= sitzung or (gestartet and not los) then reset() end
  sitzung, rennen = i, art == RENNEN
  uhr = uhr + dt
  liste = {}
  spaet = los and feld(sim, 'timeToSessionStart', 0) < -5000 -- läuft schon länger
  local gruen = rennen and los and not gestartet and not spaet
  for n = 0, sim.carsCount - 1 do
    local c = ac.getCar(n)
    if c and (n == 0 or c.isConnected) then
      local a = autos[n]
      if not a then a = neu() autos[n] = a end
      messen(a, c, dt)
      -- Wer beim Start schon vor der Linie steht, dessen Uhr läuft sofort.
      if gruen and not a.start and a.s <= 0.5 then a.start, a.runde, a.n = uhr, uhr, 1 end
      local gut = feld(c, 'bestLapTimeMs', 0)
      liste[#liste + 1] = { i = n, a = a, beste = gut > 0 and gut / 1000 or nil }
    else
      autos[n] = nil
    end
  end
  if los then gestartet = true end
  table.sort(liste, vorher)
end

local function zeit(s, stellen)
  local f = stellen == 3 and 1000 or 10
  s = math.floor(math.max(0, s) * f + 0.5) / f
  local form = stellen == 3 and '%d:%06.3f' or '%d:%04.1f'
  return (string.format(form, math.floor(s / 60), s % 60):gsub('%.', ','))
end
local function sek(s) return (string.format('%.1f', s):gsub('%.', ',')) end

local function lage(ich, er)
  if rennen and gestartet then
    local diff = weit(er) - weit(ich)
    if ich.fertig and er.fertig then diff = er.n - ich.n end
    local runden = math.floor(math.abs(diff))
    if runden >= 1 and (ich.fertig ~= nil) == (er.fertig ~= nil) then
      return runden .. (runden == 1 and ' Runde ' or ' Runden ') .. (diff > 0 and 'vorn' or 'zurück')
    end
    local d = abstand(ich, er)
    if not d then return '' end
    return sek(math.abs(d)) .. (d > 0 and ' s vorn' or ' s zurück')
  end
  return ''
end

local function text(t, groesse, x, y, farbe, rechts)
  if rechts then x = x - ui.measureDWriteText(t, groesse).x end
  ui.dwriteDrawText(t, groesse, vec2(x, y), farbe)
end

function script.drawUI()
  if not an:get() or feld(sim, 'isReplayActive', false) then return end
  local mein, platz
  for p, e in ipairs(liste) do
    if e.i == 0 then mein, platz = e, p end
  end
  if not mein then return end
  local zeigen = math.min(#liste, MAX)
  local ab = math.max(1, math.min(platz - MAX + 3, #liste - zeigen + 1)) -- ich bleibe im Bild
  local h = KOPF + zeigen * ZEILE + 8
  local fenster = ac.getUI().windowSize
  ui.transparentWindow('linkeSpurRennen', vec2(fenster.x / 2 - B / 2, 24), vec2(B, h), true, false, function ()
    ui.pushDWriteFont('Bahnschrift')
    ui.drawRectFilled(vec2(0, 0), vec2(B, h), GRUND, 2)
    local a = mein.a
    text('P' .. platz .. ' / ' .. #liste, 30, 14, 10, GELB)
    if rennen and not gestartet then
      text('Startplatz ' .. platz, 20, B - 14, 10, WEISS, true)
      text('Die Zeit läuft ab der Ziellinie', 13, B - 14, 38, LEISE, true)
    elseif a.fertig then
      text('Im Ziel', 14, B / 2 - 50, 8, LEISE)
      text(a.spaet and '-' or zeit(a.fertig, 3), 26, B / 2 - 50, 26, WEISS)
    elseif not a.start then
      text('Die Zeit läuft ab der Ziellinie', 16, B - 14, 20, LEISE, true)
    else
      text(a.runde and zeit(uhr - a.runde) or '-', 32, B / 2 - 60, 12, WEISS)
      if rennen then
        local r = math.max(1, RUNDEN > 0 and math.min(a.n, RUNDEN) or a.n)
        text('Runde ' .. r .. (RUNDEN > 0 and ' / ' .. RUNDEN or ''), 18, B - 14, 10, WEISS, true)
        if not a.spaet then text('Gesamt ' .. zeit(uhr - a.start), 13, B - 14, 38, LEISE, true) end
      elseif a.letzte then
        text('Letzte ' .. zeit(a.letzte, 3), 15, B - 14, 20, LEISE, true)
      end
    end
    for z = 0, zeigen - 1 do
      local e = liste[ab + z]
      if not e then break end
      local y, ich = KOPF + z * ZEILE, e.i == 0
      if ich then ui.drawRectFilled(vec2(4, y), vec2(B - 4, y + ZEILE), ICH, 2) end
      local farbe = ich and GELB or WEISS
      text(tostring(ab + z), 16, 14, y + 4, farbe)
      text(ich and 'Du' or kurz(name(e.i)), 16, 40, y + 4, farbe)
      if not ich then text(lage(a, e.a), 15, 336, y + 4, LEISE, true) end
      local t
      if rennen then t = e.a.fertig and not e.a.spaet and zeit(e.a.fertig, 3) or e.a.letzte and zeit(e.a.letzte, 3)
      else t = e.beste and zeit(e.beste, 3) end
      text(t or '-', 16, B - 14, y + 4, farbe, true)
    end
    ui.popDWriteFont()
  end)
end

pcall(function ()
  ui.registerOnlineExtra(ui.Icons.Info, 'Rennanzeige', function () return true end, function ()
    if ui.checkbox('Rennanzeige zeigen', an:get()) then an:set(not an:get()) end
    ui.text('Rechts steht die letzte Runde, im Training und Qualifying die beste.')
  end, nil, ui.OnlineExtraFlags.Tool)
end)
