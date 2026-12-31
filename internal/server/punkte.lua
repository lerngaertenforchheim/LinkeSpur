-- Linke Spur: Punkte fürs Überholen im Verkehr.
-- Läuft als Online-Skript im Custom Shaders Patch und kommt direkt vom Server.
-- Die Tabelle REGELN setzt der Launcher vor diesen Text: darin stehen die Ränge
-- und was ein Crash kostet (ein Leben, die Kombi oder nichts).

local TEMPO = 80                    -- ab hier zählen Überholer
local LANGSAM, ERHOLUNG = 8, 20     -- so viele Sekunden darunter beenden den Lauf, nach einem Crash mehr
local KOMBI_MAX, LEBEN = 10, REGELN.leben or 3
local CRASH = REGELN.crash or 'leben' 
local HALTEN = 4                    -- Sekunden, bis die Kombi sinkt

local ARTEN = {
  { id = 'sprint', name = 'Sprint', zeit = 180, text = '3 Minuten' },
  { id = 'lang', name = 'Lang', zeit = 600, text = '10 Minuten' },
  { id = 'endlos', name = 'Endlos', text = CRASH ~= 'leben' and 'solange du Tempo hältst' or LEBEN == 1 and 'bis zum ersten Crash' or 'bis zum ' .. LEBEN .. '. Crash' },
  { id = 'frei', name = 'Nur fahren', text = 'ohne Punkte und ohne Anzeige' }
}

local sim = ac.getSim()

local WEISS, LEISE = rgbm(1, 1, 1, 1), rgbm(1, 1, 1, 0.62)
local GRUND, FLAECHE = rgbm(0.07, 0.07, 0.08, 0.88), rgbm(1, 1, 1, 0.12)
local GELB, GRUEN, ROT = rgbm(1, 0.82, 0.12, 1), rgbm(0.31, 0.82, 0.55, 1), rgbm(1, 0.42, 0.34, 1)

-- Felder und Funktionen, die es in alten Fassungen des Custom Shaders Patch
-- noch nicht gab, dürfen das Skript nicht anhalten.
local function feld(ding, name, sonst)
  local ok, wert = pcall(function () return ding[name] end)
  if ok and wert ~= nil then return wert end
  return sonst
end

local function zahl(n)
  local r = tostring(math.floor(math.abs(n))):reverse():gsub('(%d%d%d)', '%1.'):reverse():gsub('^%.', '')
  return (n < 0 and '-' or '') .. r
end
local function komma(n, stellen) return (string.format('%.' .. (stellen or 1) .. 'f', n):gsub('%.', ',')) end
local function uhr(s) s = math.max(0, math.floor(s)) return string.format('%d:%02d', math.floor(s / 60), s % 60) end

-- Was gespeichert bleibt -----------------------------------------------------

local MAP = ac.getTrackFullID and ac.getTrackFullID('-') or 'map'

local function speicher(name, sonst)
  local ok, s = pcall(ac.storage, name, sonst)
  if ok and s then return s end
  local wert = sonst
  return { get = function () return wert end, set = function (_, w) wert = w end }
end

local rekord, woche, verlauf = {}, {}, {}
for _, a in ipairs(ARTEN) do
  -- „Endlos“ heißt wie vor Version 1.8, damit alte Rekorde weiter gelten.
  local n = a.id == 'endlos' and MAP or a.id .. '.' .. MAP
  rekord[a.id], woche[a.id], verlauf[a.id] = speicher('bestleistung.' .. n, 0), speicher('woche.' .. n, ''), speicher('verlauf.' .. n, '')
end
local gewaehlt, anzeige = speicher('spielart', 'endlos'), speicher('anzeige', 'voll')

local function spielart()
  for i, a in ipairs(ARTEN) do if a.id == gewaehlt:get() then return a, i end end
  return ARTEN[3], 3
end

-- Montag bis Sonntag, gezählt wie im Launcher
local function wochenzahl()
  local ok, t = pcall(os.time)
  return ok and tonumber(t) and math.floor((t + 259200) / 604800) or 0
end

local function wochenbeste(art)
  local w, p = tostring(woche[art]:get()):match('^(%d+):(%d+)$')
  return tonumber(w) == wochenzahl() and tonumber(p) or 0
end

-- Rang: Nummer, Name, Punkte bis zum nächsten
local function rang(art, punkte)
  local stufen, n = REGELN.raenge[art] or {}, 1
  for i, ab in ipairs(stufen) do if punkte >= ab then n = i + 1 end end
  return n, REGELN.namen[n] or '', stufen[n] and stufen[n] - punkte
end

-- Lauf -----------------------------------------------------------------------

local lauf, bericht = nil, nil
local autos, nahe = {}, {}          -- Zustand je Auto, und wer gerade in der Nähe ist
local andere = {}                   -- Punkte der Mitspieler
local boni, bonus = {}, 1
local zettel = { text = '', farbe = WEISS, alter = 99 }
local pause, blick, sendezeit, zeitlos = 0, 99, 0, 0
local letzter = nil                 -- zuletzt überholt: Seite und Zeit
local tempi = {}                    -- kurze Historie, um Einschläge zu erkennen
local hier = nil                    -- wo das Auto im letzten Bild war

local function melde(text, farbe) zettel.text, zettel.farbe, zettel.alter = text, farbe or WEISS, 0 end

-- Eine Strafe steht groß mitten im Bild, die sieht man auch bei 250.
local knall = { text = '', alter = 99 }
local function strafe(text) knall.text, knall.alter = text, 0 end

local funk = ac.OnlineEvent({
  key = ac.StructItem.key('linkeSpurPunkte2'),
  punkte = ac.StructItem.int32(),
  beste = ac.StructItem.int32(),
  art = ac.StructItem.byte(),
  leben = ac.StructItem.byte()
}, function (von, d)
  if von and von.index ~= 0 then
    andere[von.index] = { punkte = d.punkte, beste = d.beste, art = d.art, leben = d.leben, alter = 0 }
  end
end)

local function sende()
  sendezeit = 0
  local a, nr = spielart()
  funk({ punkte = lauf and math.floor(lauf.punkte) or 0, beste = math.floor(rekord[a.id]:get()), art = nr, leben = lauf and lauf.leben or 0 })
end

local function beende(grund, farbe)
  local l = lauf
  lauf = nil
  if not l or l.punkte <= 0 then return end
  local id, p = l.art.id, math.floor(l.punkte)
  local schnitt = l.zeit > 0 and l.weg / l.zeit * 3.6 or 0
  local vorher, was = rekord[id]:get(), nil
  if p > vorher then
    was = 'Bestleistung'
    rekord[id]:set(p)
    verlauf[id]:set(table.concat(l.verlauf, ','))
  elseif p > wochenbeste(id) then
    was = 'Beste Fahrt der Woche'
  end
  if was then
    woche[id]:set(wochenzahl() .. ':' .. p)
    -- Steht im Chat für alle, und der Launcher liest daraus die Bestenliste.
    pcall(function ()
      ac.sendChatMessage(string.format('%s: %s Punkte (%s, %s min, %s km, %d km/h, %d überholt, Kombi %s)', was, zahl(p), l.art.name,
        uhr(l.zeit), komma(l.weg / 1000), schnitt, l.zahl, komma(l.hoch)))
    end)
  end
  local alt, neu = rang(id, vorher), rang(id, math.max(vorher, p))
  bericht = { art = l.art, grund = grund, farbe = farbe, was = was, punkte = p, vorher = vorher, zeit = l.zeit, weg = l.weg, schnitt = schnitt,
    zahl = l.zahl, nah = l.nah, hoch = l.hoch, aufstieg = neu > alt, alter = 0 }
  zettel.alter = 99
  sende()
end

local function waehle(id)
  if gewaehlt:get() == id then return end
  beende('Neue Spielart', LEISE)
  gewaehlt:set(id)
  sende()
end

-- Wo stand der beste Lauf nach so vielen Sekunden?
local function soll(l)
  local a = math.floor(l.zeit / 10)
  local von, bis = a == 0 and 0 or l.soll[a], l.soll[a + 1]
  if not von or not bis then return nil end
  return von + (bis - von) * (l.zeit / 10 - a)
end

local function starte(a)
  bericht = nil
  lauf = { art = a, punkte = 0, kombi = 1, hoch = 1, leben = LEBEN, zeit = 0, weg = 0, zahl = 0, nah = 99, ruhe = 0, langsam = 0, geduld = LANGSAM, verlauf = {}, soll = {} }
  for p in tostring(verlauf[a.id]:get()):gmatch('%d+') do lauf.soll[#lauf.soll + 1] = tonumber(p) end
end

-- Beobachten -----------------------------------------------------------------

local function istVerkehr(i) return (ac.getDriverName(i) or ''):sub(1, 8) == 'Verkehr ' end

local function masse(c)
  local m = feld(c, 'aabbSize')
  local breit, lang = feld(m, 'x', 0), feld(m, 'z', 0)
  return breit > 1.2 and breit < 3.2 and breit or 1.85, lang > 2.5 and lang < 20 and lang or 4.6
end

-- Viermal in der Sekunde: Wer ist in der Nähe? Danach muss in jedem Bild nur
-- noch die Handvoll geprüft werden.
local function umschau(ich)
  local p = ich.position
  nahe = {}
  for i = 1, sim.carsCount - 1 do
    local c, s = ac.getCar(i), autos[i]
    if c and (c.isConnected or c.speedKmh > 1) then
      local q = c.position
      if not s then
        s = { x = q.x, z = q.z, nah = 99, verkehr = istVerkehr(i) }
        s.breit, s.lang = masse(c)
        autos[i] = s
      end
      -- Neu hingestellt oder weit weg gewesen: zählt wieder.
      local fern = (q.x - p.x) ^ 2 + (q.z - p.z) ^ 2
      if (q.x - s.x) ^ 2 + (q.z - s.z) ^ 2 > 3600 or fern > 160000 then s.gezaehlt, s.vorn, s.nah = false, false, 99 end
      s.x, s.z = q.x, q.z
      if fern < 8100 then nahe[#nahe + 1] = i end
    elseif s then
      autos[i] = nil
    end
  end

  boni, bonus = {}, 1
  local function dazu(text, mal, wer)
    boni[#boni + 1] = { text = text, mal = mal, wer = wer }
    bonus = bonus * mal
  end
  local mit = {}
  for i in pairs(andere) do
    local c = ac.getCar(i)
    if c and c.isConnected and c.speedKmh > TEMPO * 0.75 and (c.position.x - p.x) ^ 2 + (c.position.z - p.z) ^ 2 < 4900 then mit[#mit + 1] = ac.getDriverName(i) or '?' end
  end
  table.sort(mit)
  if #mit > 0 then dazu('Zusammen', 1 + 0.2 * math.min(3, #mit), table.concat(mit, ', ')) end
  if feld(sim, 'cameraMode', -1) == feld(feld(ac, 'CameraMode', {}), 'Cockpit', 0) and feld(sim, 'focusedCar', 0) == 0 then dazu('Cockpit', 1.1) end
  if feld(sim, 'rainIntensity', 0) > 0.05 then dazu('Regen', 1.15) end
end

-- Tempoverlust in den letzten 0,2 Sekunden
local function abfall(v, dt)
  local hoch = v
  for i = #tempi, 1, -1 do
    tempi[i].t = tempi[i].t + dt
    if tempi[i].t > 0.2 then table.remove(tempi, i) else hoch = math.max(hoch, tempi[i].v) end
  end
  tempi[#tempi + 1] = { v = v, t = 0 }
  return hoch - v
end

local function ueberholt(s, c, ich, seite)
  local v = ich.speedKmh
  local naehe = 1 + 2.2 * math.max(0, 1 - math.max(0, s.nah) / 3) ^ 1.5
  local text, farbe = 'Überholt', LEISE
  if s.nah < 0.5 then text, farbe = 'Haarscharf', GELB elseif s.nah < 1.2 then text, farbe = 'Eng', WEISS end
  if math.dot(c.look, ich.look) < -0.2 then naehe, text, farbe = naehe * 2, 'Gegenverkehr', GELB end
  if letzter and letzter.seite ~= seite and zeitlos - letzter.zeit < 0.8 and s.nah < 3 and letzter.nah < 3 then
    naehe, text, farbe = naehe * 1.5, 'Durch die Lücke', GELB
  end
  letzter = { seite = seite, zeit = zeitlos, nah = s.nah }
  if not lauf then starte((spielart())) end
  local p = math.floor(naehe * v * lauf.kombi * bonus + 0.5)
  lauf.punkte, lauf.zahl, lauf.ruhe = lauf.punkte + p, lauf.zahl + 1, 0
  lauf.kombi = math.min(KOMBI_MAX, lauf.kombi + 0.08 * naehe * v / 150)
  lauf.hoch, lauf.nah = math.max(lauf.hoch, lauf.kombi), math.min(lauf.nah, math.max(0, s.nah))
  melde(text .. '  +' .. zahl(p), farbe)
end

local function crash()
  pause = 2
  if not lauf then return end
  lauf.geduld, lauf.langsam = ERHOLUNG, 0 -- Zeit, wieder auf Tempo zu kommen
  if CRASH == 'egal' then return end
  lauf.kombi = 1
  if CRASH == 'kombi' then return strafe('Crash, Kombi weg') end
  lauf.leben = lauf.leben - 1
  if lauf.leben <= 0 then
    local ende = LEBEN == 3 and 'Dritter Crash' or 'Letzter Crash'
    strafe(ende)
    return beende(ende, ROT)
  end
  strafe('Crash, noch ' .. (lauf.leben == 1 and 'ein Leben' or lauf.leben .. ' Leben'))
end

local function gesprungen()
  tempi, autos, nahe, blick, letzter = {}, {}, {}, 99, nil
  pause = 0.5
  if lauf then lauf.kombi, lauf.geduld, lauf.langsam = 1, ERHOLUNG, 0 end
end

function script.update(dt)
  local ich = ac.getCar(0)
  if not ich or sim.isPaused or feld(sim, 'isReplayActive', false) then return end
  local v, p, l = ich.speedKmh, ich.position, ich.look

  zeitlos, zettel.alter, sendezeit = zeitlos + dt, zettel.alter + dt, sendezeit + dt
  knall.alter = knall.alter + dt
  if bericht then
    bericht.alter = bericht.alter + dt
    if bericht.alter > 14 then bericht = nil end
  end
  if sendezeit > 2 then sende() end
  for i, o in pairs(andere) do
    o.alter = o.alter + dt
    if o.alter > 10 then andere[i] = nil end
  end

  local weit = hier and math.sqrt((p.x - hier.x) ^ 2 + (p.y - hier.y) ^ 2 + (p.z - hier.z) ^ 2) or 0
  hier = hier or {}
  hier.x, hier.y, hier.z = p.x, p.y, p.z
  if weit > 20 + v * dt then return gesprungen() end

  local verlust = abfall(v, dt)
  local art = spielart()
  if art.id == 'frei' then return end

  if lauf then
    lauf.zeit, lauf.weg = lauf.zeit + dt, lauf.weg + weit
    if lauf.zeit >= (#lauf.verlauf + 1) * 10 and #lauf.verlauf < 180 then lauf.verlauf[#lauf.verlauf + 1] = math.floor(lauf.punkte) end
    if art.zeit and lauf.zeit >= art.zeit then return beende('Zeit um', GELB) end
  end

  blick = blick + dt
  if blick >= 0.25 then
    blick = 0
    umschau(ich)
  end

  if pause > 0 then
    pause = pause - dt
    return
  end

  if lauf then
    if v < TEMPO then
      lauf.langsam, lauf.kombi = lauf.langsam + dt, math.max(1, lauf.kombi - dt)
      if lauf.langsam > lauf.geduld then return beende('Zu langsam', LEISE) end
    else
      lauf.langsam, lauf.geduld, lauf.ruhe = 0, LANGSAM, lauf.ruhe + dt
      if lauf.ruhe > HALTEN then lauf.kombi = math.max(1, lauf.kombi - dt * 0.25) end
    end
  end

  local beruehrt = ich.collisionDepth > 0
  local boese = beruehrt and verlust > 12
  local breit, lang = masse(ich)
  for _, i in ipairs(nahe) do
    local c, s = ac.getCar(i), autos[i]
    if c and s then
      local q = c.position
      local dx, dy, dz = q.x - p.x, q.y - p.y, q.z - p.z
      local laengs = dx * l.x + dy * l.y + dz * l.z
      if laengs > -30 and laengs < 60 then
        local quer = math.sqrt(math.max(0, dx * dx + dy * dy + dz * dz - laengs * laengs))
        local luft, reicht = quer - (breit + s.breit) / 2, (lang + s.lang) / 2
        if math.abs(laengs) < reicht then s.nah = math.min(s.nah, luft) end
        if laengs > 2 then s.vorn = true end
        if s.vorn and s.verkehr and not s.gezaehlt and laengs < -2 and s.nah < 6.5 and v >= TEMPO and v > c.speedKmh + 5 then
          s.gezaehlt = true
          ueberholt(s, c, ich, l.x * dz - l.z * dx > 0 and 1 or -1)
        end
        if beruehrt and luft < 0.8 and math.abs(laengs) < reicht + 1 then boese = true end
      end
    end
  end
  if boese then crash() end
end

-- Anzeige --------------------------------------------------------------------

local B = 360                       -- Breite des Schilds

local function text(t, groesse, x, y, farbe) ui.dwriteDrawText(t, groesse, vec2(x, y), farbe or WEISS) end
local function breite(t, groesse) return ui.measureDWriteText(t, groesse).x end
local function rechts(t, groesse, x, y, farbe) text(t, groesse, x - breite(t, groesse), y, farbe) end
local function mitte(t, groesse, x, y, farbe) text(t, groesse, x - breite(t, groesse) / 2, y, farbe) end
local function flaeche(x, y, b, h, farbe) ui.drawRectFilled(vec2(x, y), vec2(x + b, y + h), farbe or GRUND, 2) end

local AKTIV = feld(feld(ui, 'ButtonFlags', {}), 'Active', 0)

local function waehler(y)
  for i, a in ipairs(ARTEN) do
    ui.setCursor(vec2(12 + (i - 1) * 85, y))
    if ui.button(a.name, vec2(81, 26), a.id == gewaehlt:get() and AKTIV or 0) then waehle(a.id) end
  end
end

local function rekordzeile(a, y)
  local r = rekord[a.id]:get()
  local _, name, noch = rang(a.id, r)
  if r <= 0 then
    text('Ab ' .. TEMPO .. ' km/h zählt jedes Überholen. Je enger und schneller, desto mehr.', 13, 14, y, LEISE)
    return
  end
  text(name, 15, 14, y, GELB)
  rechts('Rekord ' .. zahl(r), 15, B - 14, y)
  if noch then text('noch ' .. zahl(noch) .. ' bis ' .. (REGELN.namen[rang(a.id, r) + 1] or ''), 13, 14, y + 19, LEISE) end
end

local function schildLauf(l)
  local h = 96
  flaeche(0, 0, B, h)
  text(zahl(l.punkte), 44, 14, 4)
  rechts('x' .. komma(l.kombi), 30, B - 14, 14, l.kombi >= 3 and GELB or WEISS)
  -- Der Strich ist die Zeit, bis die Kombi sinkt.
  flaeche(14, 60, B - 28, 3, FLAECHE)
  flaeche(14, 60, (B - 28) * math.max(0, 1 - l.ruhe / HALTEN), 3, GELB)
  local kasten = CRASH == 'leben' and LEBEN or 0
  for i = 1, kasten do flaeche(14 + (i - 1) * 16, 73, 11, 11, i <= l.leben and WEISS or FLAECHE) end
  text(uhr(l.art.zeit and l.art.zeit - l.zeit or l.zeit), 17, kasten == 0 and 14 or math.max(72, 24 + kasten * 16), 68, l.art.zeit and l.art.zeit - l.zeit < 20 and ROT or WEISS)
  local ziel = soll(l)
  if l.langsam > 0.7 then
    rechts('Gas! Noch ' .. math.ceil(l.geduld - l.langsam) .. ' s', 17, B - 14, 68, ROT)
  elseif ziel then
    local d = l.punkte - ziel
    rechts((d >= 0 and '+' or '') .. zahl(d) .. ' zum Rekord', 15, B - 14, 69, d >= 0 and GRUEN or LEISE)
  end
  return h
end

local function schildBericht(b)
  local h = 148
  flaeche(0, 0, B, h)
  text(zahl(b.punkte), 40, 14, 4, b.was and GELB or WEISS)
  rechts(b.grund, 16, B - 14, 10, b.farbe)
  rechts(b.art.name, 14, B - 14, 31, LEISE)
  local _, name = rang(b.art.id, math.max(b.vorher, b.punkte))
  text(b.aufstieg and 'Neuer Rang: ' .. name or b.was and b.was .. '!' or 'Rekord ' .. zahl(b.vorher) .. ', es fehlten ' .. zahl(b.vorher - b.punkte), 15, 14, 54, b.was and GELB or LEISE)
  local werte = { { uhr(b.zeit), 'Zeit' }, { komma(b.weg / 1000) .. ' km', 'Strecke' }, { math.floor(b.schnitt) .. ' km/h', 'im Schnitt' }, { zahl(b.zahl), 'überholt' },
    { b.nah < 90 and komma(b.nah, 2) .. ' m' or '-', 'knappster' }, { 'x' .. komma(b.hoch), 'höchste Kombi' } }
  for i, w in ipairs(werte) do
    local x, y = 14 + (i - 1) % 3 * 114, 78 + math.floor((i - 1) / 3) * 34
    text(w[1], 16, x, y)
    text(w[2], 12, x, y + 17, LEISE)
  end
  return h
end

function script.drawUI()
  local wie = anzeige:get()
  local ich, a = ac.getCar(0), spielart()
  if wie == 'aus' or not ich or feld(sim, 'isReplayActive', false) then return end
  local steht = ich.speedKmh < 4 and not lauf
  if a.id == 'frei' and not steht and not bericht then return end
  local fenster = ac.getUI().windowSize

  if knall.alter < 2.2 then
    ui.transparentWindow('linkeSpurStrafe', vec2(fenster.x / 2 - 400, fenster.y * 0.3), vec2(800, 90), true, false, function ()
      ui.pushDWriteFont('Bahnschrift')
      local b = breite(knall.text, 54)
      flaeche(400 - b / 2 - 28, 0, b + 56, 86)
      mitte(knall.text, 54, 400, 10, ROT)
      ui.popDWriteFont()
    end)
  end

  local liste = {}
  if a.id ~= 'frei' and wie == 'voll' then
    for i, o in pairs(andere) do
      if ARTEN[o.art] and ARTEN[o.art].id ~= 'frei' then liste[#liste + 1] = { name = ac.getDriverName(i) or '?', o = o } end
    end
    table.sort(liste, function (x, y)
      if x.o.punkte ~= y.o.punkte then return x.o.punkte > y.o.punkte end
      return x.o.beste > y.o.beste
    end)
  end
  local zeilen = math.min(#liste, 6)

  ui.transparentWindow('linkeSpurPunkte', vec2(fenster.x / 2 - B / 2, 24), vec2(B, 200 + zeilen * 22), true, steht, function ()
    ui.pushDWriteFont('Bahnschrift')
    local h
    if lauf then
      h = schildLauf(lauf)
    elseif bericht then
      h = schildBericht(bericht)
      if steht then
        flaeche(0, h, B, 38)
        waehler(h + 4)
        h = h + 38
      end
    elseif steht then
      h = a.id == 'frei' and 40 or 88
      flaeche(0, 0, B, h)
      waehler(7)
      if a.id ~= 'frei' then rekordzeile(a, 42) end
    else
      h = 30
      flaeche(0, 0, B, h)
      text(a.name, 15, 14, 6)
      rechts(rekord[a.id]:get() > 0 and 'Rekord ' .. zahl(rekord[a.id]:get()) or 'Ab ' .. TEMPO .. ' km/h geht es los', 15, B - 14, 6, LEISE)
    end
    if zettel.alter < 2.5 then mitte(zettel.text, 20, B / 2, h + 6, zettel.farbe) end
    for i = 1, zeilen do
      local y, o = h + 34 + (i - 1) * 22, liste[i].o
      flaeche(0, y, B, 21)
      text(liste[i].name, 14, 14, y + 2)
      rechts(o.punkte > 0 and zahl(o.punkte) or zahl(o.beste), 14, B - 14, y + 2, o.punkte > 0 and WEISS or LEISE)
      for k = 1, CRASH == 'leben' and o.punkte > 0 and o.leben or 0 do flaeche(B - 130 - k * 12, y + 7, 8, 8, LEISE) end
    end
    ui.popDWriteFont()
  end)

  if #boni == 0 or a.id == 'frei' or not lauf and ich.speedKmh < TEMPO then return end
  local w = #boni * 158 - 8
  ui.transparentWindow('linkeSpurBoni', vec2(fenster.x / 2 - w / 2, fenster.y - 170), vec2(w, 46), true, false, function ()
    ui.pushDWriteFont('Bahnschrift')
    for i, b in ipairs(boni) do
      local x = (i - 1) * 158
      flaeche(x, 0, 150, 44)
      text(b.text, 14, x + 10, b.wer and 5 or 13)
      rechts('x' .. komma(b.mal, 2), 16, x + 140, b.wer and 4 or 12, GELB)
      if b.wer then text(#b.wer > 22 and b.wer:sub(1, 21) .. '…' or b.wer, 12, x + 10, 24, LEISE) end
    end
    ui.popDWriteFont()
  end)
end

-- Menü im Chat unter der Glühbirne -------------------------------------------

local function menue()
  local a = spielart()
  for _, x in ipairs(ARTEN) do
    if ui.radioButton(x.name .. ', ' .. x.text .. '##' .. x.id, x.id == a.id) then waehle(x.id) end
  end
  if lauf and ui.button('Lauf beenden') then beende('Beendet', LEISE) end
  ui.separator()
  for _, x in ipairs(ARTEN) do
    local r = x.id ~= 'frei' and rekord[x.id]:get() or 0
    if r > 0 then
      local _, name, noch = rang(x.id, r)
      ui.text(x.name .. ': ' .. zahl(r) .. ', ' .. name .. (noch and ' (noch ' .. zahl(noch) .. ' bis zum nächsten Rang)' or ''))
    end
  end
  ui.separator()
  for _, w in ipairs({ { 'voll', 'Anzeige mit Mitspielern' }, { 'klein', 'Nur meine Punkte' }, { 'aus', 'Keine Anzeige' } }) do
    if ui.radioButton(w[2], anzeige:get() == w[1]) then anzeige:set(w[1]) end
  end
end

pcall(function ()
  ui.registerOnlineExtra(ui.Icons.Stopwatch or ui.Icons.Info, 'Punkte und Spielart', function () return true end, menue, nil, ui.OnlineExtraFlags.Tool)
end)
