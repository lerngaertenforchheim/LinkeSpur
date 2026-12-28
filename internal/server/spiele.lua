-- Linke Spur: Duell, Fangen und Drift.
-- Läuft als Online-Skript im Custom Shaders Patch und kommt direkt vom Server.
-- Die Tabelle REGELN setzt der Launcher vor diesen Text.

local sim = ac.getSim()

local WEISS, LEISE = rgbm(1, 1, 1, 1), rgbm(1, 1, 1, 0.65)
local GRUEN, GELB, ROT = rgbm(0.25, 0.9, 0.45, 1), rgbm(1, 0.7, 0.1, 1), rgbm(1, 0.3, 0.25, 1)
local GRUND = rgbm(0.07, 0.07, 0.08, 0.88)

-- Felder, die es in alten Fassungen des Custom Shaders Patch noch nicht gab,
-- dürfen das Skript nicht anhalten.
local function feld(ding, name, sonst)
  local ok, wert = pcall(function () return ding[name] end)
  if ok and wert ~= nil then return wert end
  return sonst
end

local function punkte(n)
  local r = tostring(math.floor(n)):reverse():gsub('(%d%d%d)', '%1.'):reverse()
  return (r:gsub('^%.', ''))
end

local function chat(text) pcall(function () ac.sendChatMessage(text) end) end

-- Fahrer sind überall über ihren Platz auf dem Server bekannt, denn jeder PC
-- zählt die Autos anders durch.
local function platz(i) return feld(ac.getCar(i), 'sessionID', i) end

-- Wer mitfährt, ändert sich selten. Einmal in der Sekunde nachsehen reicht,
-- sonst kostet das bei hundert Autos im Verkehr in jedem Bild Zeit.
local leute, alter = {}, 99     -- ohne einen selbst: { i, id, name }

local function zaehle(dt)
  alter = alter + dt
  if alter < 1 then return end
  alter, leute = 0, {}
  for i = 1, sim.carsCount - 1 do
    local c = ac.getCar(i)
    local n = c and c.isConnected and ac.getDriverName(i) or 'Verkehr '
    if n:sub(1, 8) ~= 'Verkehr ' then leute[#leute + 1] = { i = i, id = platz(i), name = n } end
  end
end

local function finde(id)
  if id == platz(0) then return ac.getCar(0), ac.getDriverName(0) end
  for _, p in ipairs(leute) do
    local c = ac.getCar(p.i)
    if p.id == id and c and c.isConnected then return c, p.name end
  end
end

local function name(id)
  local _, n = finde(id)
  return n or 'Der andere'
end

local function weite(a, b) return math.sqrt((a.position - b.position):lengthSquared()) end

local note = { text = '', farbe = WEISS, alter = 99 }
local function zeige(text, farbe) note.text, note.farbe, note.alter = text, farbe or WEISS, 0 end

-- Nachrichten ----------------------------------------------------------------

local FORDERN, ANNEHMEN, ABLEHNEN, ENDE, FANGEN, FANGENDE = 1, 2, 3, 4, 10, 11
local empfang = {}
local post, letzte = {}, 99

local funk = ac.OnlineEvent({
  key = ac.StructItem.key('linkeSpurSpiele1'),
  art = ac.StructItem.byte(),
  wen = ac.StructItem.int16(),
  zahl = ac.StructItem.float(),
  runde = ac.StructItem.int32()
}, function (sender, d)
  if sender and sender.index ~= 0 and empfang[d.art] then empfang[d.art](platz(sender.index), d) end
end)

local function sende(art, wen, zahl, runde) post[#post + 1] = { art = art, wen = wen, zahl = zahl or 0, runde = runde or 0 } end

local function verschicke(dt)
  letzte = letzte + dt
  if #post > 0 and letzte > 0.25 then
    letzte = 0
    if funk(post[1]) ~= false then table.remove(post, 1) end
  end
end

-- Duell ----------------------------------------------------------------------

local VORSPRUNG, DAUER = 300, 120   -- Meter und Sekunden
local duell = nil                   -- { mit, phase, zeit, fuehrt, richter, runde }

local function endeDuell(sieger)
  local gegner = name(duell.mit)
  if sieger == platz(0) then
    zeige('Gewonnen gegen ' .. gegner .. '!', GRUEN)
    chat('Duell gewonnen gegen ' .. gegner)
  elseif sieger == duell.mit then
    zeige(gegner .. ' gewinnt', ROT)
  else
    zeige('Unentschieden', GELB)
  end
  duell = nil
end

local function fordere(id)
  duell = { mit = id, phase = 'fragt', zeit = 0, richter = true, runde = math.random(1, 1e6) }
  sende(FORDERN, id, 0, duell.runde)
  zeige(name(id) .. ' ist gefragt', WEISS)
end

local function beginne() duell.phase, duell.zeit, duell.fuehrt = 'zaehlt', 0, nil end

local function nimmAn()
  sende(ANNEHMEN, duell.mit, 0, duell.runde)
  beginne()
end

local function gibAuf()
  sende(ABLEHNEN, duell.mit, 0, duell.runde)
  zeige(duell.phase == 'laeuft' and 'Aufgegeben' or 'Kein Duell', GELB)
  duell = nil
end

empfang[FORDERN] = function (von, d)
  if d.wen ~= platz(0) then return end
  if duell and not (duell.phase == 'fragt' and duell.mit == von) then return sende(ABLEHNEN, von, 0, d.runde) end
  if duell and platz(0) < von then return end   -- beide fragen gleichzeitig: Der kleinere Platz bleibt der Fragende
  duell = { mit = von, phase = 'gefragt', zeit = 0, richter = false, runde = d.runde }
end

empfang[ANNEHMEN] = function (von, d)
  if d.wen == platz(0) and duell and duell.phase == 'fragt' and duell.mit == von and duell.runde == d.runde then beginne() end
end

empfang[ABLEHNEN] = function (von, d)
  if d.wen ~= platz(0) or not duell or duell.mit ~= von or duell.runde ~= d.runde then return end
  if duell.phase == 'laeuft' then return endeDuell(platz(0)) end
  zeige(name(von) .. ' will gerade nicht', GELB)
  duell = nil
end

empfang[ENDE] = function (von, d)
  if d.wen == platz(0) and duell and duell.mit == von and duell.runde == d.runde then endeDuell(d.zahl) end
end

-- vorne sagt, wer führt. Weit auseinander ist das in Kurven nicht zu sehen,
-- dann bleibt es beim Alten.
local function vorne(ich, er, abstand)
  if duell.fuehrt and (abstand > 80 or math.dot(ich.look, er.look) < 0.2) then return end
  local voraus = math.dot(er.position - ich.position, ich.look)
  if voraus > 1 then duell.fuehrt = duell.mit elseif voraus < -1 then duell.fuehrt = platz(0) end
end

-- sprang merkt, wenn sich jemand per Menü weggesetzt hat.
local function sprang(d, wo, auto)
  local alt = d[wo]
  d[wo] = auto.position + vec3()
  return alt and (auto.position - alt):lengthSquared() > 150 * 150
end

local function laufeDuell(dt)
  local d = duell
  if not d then return end
  d.zeit = d.zeit + dt
  local ich, er = ac.getCar(0), (finde(d.mit))
  if not er then
    zeige('Der andere ist weg', GELB)
    duell = nil
    return
  end
  if d.phase == 'fragt' or d.phase == 'gefragt' then
    if d.zeit > 20 then
      if d.phase == 'fragt' then zeige('Keine Antwort', GELB) end
      duell = nil
    end
    return
  end
  if d.phase == 'zaehlt' then
    if d.zeit > 3 then
      d.phase, d.zeit = 'laeuft', 0
      zeige('Los!', GRUEN)
    end
    return
  end
  d.abstand = weite(ich, er)
  vorne(ich, er, d.abstand)
  local ichWeg, erWeg = sprang(d, 'hier', ich), sprang(d, 'dort', er)
  local sieger
  if ichWeg then sieger = d.mit elseif erWeg then sieger = platz(0)
  elseif d.abstand > VORSPRUNG or d.zeit > DAUER then sieger = d.fuehrt or -1 end
  if not sieger then d.warten = nil return end
  if d.richter then
    sende(ENDE, d.mit, sieger, d.runde)
    endeDuell(sieger)
  else -- der andere entscheidet; meldet er sich nicht, gilt das eigene Ergebnis
    d.warten = (d.warten or 0) + dt
    if d.warten > 5 then endeDuell(sieger) end
  end
end

-- Dreimal Lichthupe hinter jemandem fordert ihn heraus, Warnblinker nimmt an.
local hupe = { an = false, zeiten = {} }
local function lichter(dt)
  local ich = ac.getCar(0)
  if duell then
    if duell.phase == 'gefragt' and feld(ich, 'hazardLights', false) then nimmAn() end
    return
  end
  local an = feld(ich, 'flashingLightsActive', false)
  for i = #hupe.zeiten, 1, -1 do
    hupe.zeiten[i] = hupe.zeiten[i] + dt
    if hupe.zeiten[i] > 3 then table.remove(hupe.zeiten, i) end
  end
  if an and not hupe.an then hupe.zeiten[#hupe.zeiten + 1] = 0 end
  hupe.an = an
  if #hupe.zeiten < 3 then return end
  hupe.zeiten = {}
  local nah, wer = 50, nil
  for _, p in ipairs(leute) do
    local c = ac.getCar(p.i)
    local d = weite(ich, c)
    if d < nah and math.dot(c.position - ich.position, ich.look) > 0 then nah, wer = d, p.id end
  end
  if wer then fordere(wer) end
end

-- Fangen ---------------------------------------------------------------------

local NAH, SPIELZEIT = 5.5, 300     -- Meter von Mitte zu Mitte, Sekunden
local fangen = nil                  -- { runde, faenger, rest, still, dran, davor, zeiten }

local function neuerFaenger(id, davor)
  fangen.davor, fangen.faenger, fangen.dran, fangen.still = davor, id, 0, 0
  if id == platz(0) then zeige('Du fängst!', ROT) else zeige(name(id) .. ' fängt!', GELB) end
end

local function meldeFangen() sende(FANGEN, fangen.faenger, fangen.rest, fangen.runde) end

local function starteFangen()
  fangen = { runde = math.random(1, 1e6), rest = SPIELZEIT, zeiten = {}, takt = 0 }
  neuerFaenger(platz(0), nil)
  meldeFangen()
end

local function endeFangen(id)
  if id == platz(0) then zeige('Fangen vorbei, du gewinnst!', GRUEN)
  elseif id and id >= 0 then zeige('Fangen vorbei, ' .. name(id) .. ' gewinnt', GELB)
  else zeige('Fangen beendet', GELB) end
  fangen = nil
end

empfang[FANGEN] = function (von, d)
  if fangen and fangen.runde ~= d.runde then
    if fangen.still < 10 and fangen.runde < d.runde then return end -- zwei gleichzeitig gestartet: die kleinere Nummer gilt
    fangen = nil
  end
  if not fangen then fangen = { runde = d.runde, zeiten = {}, takt = 0 } end
  fangen.rest, fangen.still = d.zahl, 0
  if fangen.faenger ~= d.wen then neuerFaenger(d.wen, von) end
end

empfang[FANGENDE] = function (_, d)
  if fangen and fangen.runde == d.runde then endeFangen(d.wen) end
end

-- Am wenigsten gefangen gewinnt.
local function bester()
  local wer = platz(0)
  local zeit = fangen.zeiten[wer] or 0
  for _, p in ipairs(leute) do
    local t = fangen.zeiten[p.id] or 0
    if t < zeit or t == zeit and p.id < wer then wer, zeit = p.id, t end
  end
  return wer
end

local function laufeFangen(dt)
  local f = fangen
  if not f then return end
  f.rest, f.dran, f.still, f.takt = f.rest - dt, f.dran + dt, f.still + dt, f.takt + dt
  f.zeiten[f.faenger] = (f.zeiten[f.faenger] or 0) + dt
  local ich, ichbins = ac.getCar(0), f.faenger == platz(0)
  if not finde(f.faenger) and f.dran > 3 then -- weg: Der mit dem kleinsten Platz übernimmt
    local klein = platz(0)
    for _, p in ipairs(leute) do klein = math.min(klein, p.id) end
    if klein == platz(0) then
      neuerFaenger(klein, nil)
      meldeFangen()
    end
    f.dran = 0
    return
  end
  f.naechster, f.weit = nil, nil
  for _, p in ipairs(leute) do
    local d = weite(ich, ac.getCar(p.i))
    if ichbins and (not f.weit or d < f.weit) or p.id == f.faenger then f.naechster, f.weit = p, d end
    if ichbins and d < NAH and f.dran > 5 and not (p.id == f.davor and f.dran < 12) then
      neuerFaenger(p.id, platz(0))
      meldeFangen()
      return
    end
  end
  if ichbins and (f.rest <= 0 or #leute == 0) then
    local sieger = #leute == 0 and -1 or bester()
    sende(FANGENDE, sieger, 0, f.runde)
    endeFangen(sieger)
  elseif ichbins and f.takt > 3 then -- für alle, die gerade erst dazukommen
    f.takt = 0
    meldeFangen()
  elseif f.rest < -10 then
    endeFangen(nil)
  end
end

-- Drift ----------------------------------------------------------------------

local rekord = ac.storage('drift.' .. (ac.getTrackFullID and ac.getTrackFullID('-') or 'map'), 0)
local drift = { punkte = 0, zeit = 0, pause = 0, winkel = 0, alter = 99, ende = 0, farbe = WEISS }

local function endeDrift(verloren)
  if drift.punkte >= 300 then
    drift.ende, drift.alter, drift.farbe = drift.punkte, 0, WEISS
    if verloren then
      drift.farbe = ROT
    elseif drift.punkte > rekord:get() then
      rekord:set(math.floor(drift.punkte))
      drift.farbe = GRUEN
      if drift.punkte >= 1000 then chat('Drift: ' .. punkte(drift.punkte) .. ' Punkte') end
    end
  end
  drift.punkte, drift.zeit, drift.pause = 0, 0, 0
end

local function faktor() return math.min(5, 1 + drift.zeit / 4) end

local function laufeDrift(dt)
  local auto = ac.getCar(0)
  drift.alter = drift.alter + dt
  if drift.punkte > 0 and feld(auto, 'collisionDepth', 0) > 0 then return endeDrift(true) end
  local v, tempo = feld(auto, 'velocity'), auto.speedKmh
  local winkel = 0
  if v and tempo > 35 and not feld(auto, 'isInPitlane', false) then
    local lang = math.sqrt(v.x * v.x + v.z * v.z)
    local blick = math.sqrt(auto.look.x ^ 2 + auto.look.z ^ 2)
    if lang > 1 and blick > 0.1 then
      local c = (v.x * auto.look.x + v.z * auto.look.z) / lang / blick
      winkel = math.deg(math.acos(math.max(-1, math.min(1, c))))
    end
  end
  if winkel > 12 and winkel < 85 then
    drift.zeit, drift.pause = drift.zeit + dt, 0
    drift.winkel = drift.winkel + (winkel - drift.winkel) * math.min(1, dt * 6)
    drift.punkte = drift.punkte + winkel * tempo / 10 * faktor() * dt
  elseif drift.punkte > 0 then
    drift.pause = drift.pause + dt
    if winkel >= 85 then endeDrift(true) elseif drift.pause > 1.2 then endeDrift(false) end
  end
end

-- Menü -----------------------------------------------------------------------

local function knopf(text) return ui.button(text, vec2(ui.availableSpaceX(), 0)) end

local function menue()
  ui.text('Duell')
  if not duell then
    local ich, keiner = ac.getCar(0), true
    for _, p in ipairs(leute) do
      if weite(ich, ac.getCar(p.i)) < 150 then
        keiner = false
        if knopf('Gegen ' .. p.name .. '##duell' .. p.id) then fordere(p.id) end
      end
    end
    ui.textWrapped(keiner and 'Fahr auf 150 Meter an jemanden ran. Schneller geht es mit dreimal Lichthupe hinter ihm.'
      or 'Wer 300 Meter wegkommt oder nach 2 Minuten vorn liegt, gewinnt.')
  elseif duell.phase == 'gefragt' then
    ui.text(name(duell.mit) .. ' fordert dich heraus')
    if knopf('Annehmen') then nimmAn() elseif knopf('Ablehnen') then gibAuf() end
  elseif knopf(duell.phase == 'fragt' and 'Zurückziehen' or 'Aufgeben') then
    gibAuf()
  end
  ui.separator()
  ui.text('Fangen')
  if fangen then
    if knopf('Für alle beenden') then
      sende(FANGENDE, -1, 0, fangen.runde)
      endeFangen(nil)
    end
  else
    if #leute == 0 then ui.textWrapped('Dafür braucht es noch jemanden.')
    elseif knopf('Starten, du fängst zuerst') then starteFangen() end
    ui.textWrapped('Berühren reicht. Wer nach 5 Minuten am kürzesten dran war, gewinnt.')
  end
end

if REGELN.spiele then
  pcall(function ()
    ui.registerOnlineExtra(ui.Icons.Trophy or ui.Icons.Play or ui.Icons.Info, 'Duell und Fangen', function () return true end, menue, nil, ui.OnlineExtraFlags.Tool)
  end)
end

function script.update(dt)
  if sim.isPaused or not ac.getCar(0) then return end
  note.alter = note.alter + dt
  if REGELN.spiele then
    zaehle(dt)
    verschicke(dt)
    lichter(dt)
    laufeDuell(dt)
    laufeFangen(dt)
  end
  if REGELN.drift then laufeDrift(dt) end
end

-- Anzeige --------------------------------------------------------------------

local function mitte(text, groesse, x, y, farbe)
  ui.dwriteDrawText(text, groesse, vec2(x - ui.measureDWriteText(text, groesse).x / 2, y), farbe)
end

local function richtung(p)
  local ich, c = ac.getCar(0), ac.getCar(p.i)
  local zu = c.position - ich.position
  local vorn, quer = math.dot(zu, ich.look), zu.x * ich.look.z - zu.z * ich.look.x
  if math.abs(vorn) >= math.abs(quer) then return vorn > 0 and 'vor dir' or 'hinter dir' end
  return quer < 0 and 'rechts' or 'links'
end

local function zeilen()
  if duell then
    local d, wer = duell, name(duell.mit)
    if d.phase == 'fragt' then return 'Duell', 'Warte auf ' .. wer, WEISS end
    if d.phase == 'gefragt' then return wer .. ' fordert dich heraus', 'Warnblinker an: annehmen', GELB end
    if d.phase == 'zaehlt' then return 'Duell gegen ' .. wer, tostring(math.ceil(3 - d.zeit)), WEISS end
    local vor = d.fuehrt == platz(0)
    return string.format('Duell gegen %s   noch %d s', wer, math.max(0, DAUER - d.zeit)),
      string.format('%s %d m', vor and 'Du führst' or wer .. ' führt', d.abstand or 0), vor and GRUEN or ROT
  end
  if fangen then
    local kopf = string.format('Fangen   %d:%02d', math.max(0, fangen.rest) / 60, math.max(0, fangen.rest) % 60)
    local dran = fangen.faenger == platz(0)
    if not fangen.naechster then return kopf, dran and 'Du fängst' or name(fangen.faenger) .. ' fängt', dran and ROT or WEISS end
    local wo = string.format('%d m %s', fangen.weit, richtung(fangen.naechster))
    if dran then return kopf, 'Du fängst: ' .. wo, ROT end
    return kopf, fangen.naechster.name .. ': ' .. wo, fangen.weit < 60 and ROT or WEISS
  end
end

function script.drawUI()
  local fenster = ac.getUI().windowSize
  local kopf, text, farbe = zeilen()
  if kopf or note.alter < 3 then
    -- Neben der Tafel für die Punkte, sonst an ihrer Stelle.
    local x = fenster.x / 2 + (REGELN.punkte and 196 or -170)
    ui.transparentWindow('linkeSpurSpiele', vec2(x, 24), vec2(340, 128), true, false, function ()
      ui.pushDWriteFont('Bahnschrift')
      ui.drawRectFilled(vec2(0, 0), vec2(340, kopf and 128 or 60), GRUND, 2)
      if kopf then
        mitte(kopf, 15, 170, 12, LEISE)
        mitte(text, 26, 170, 38, farbe)
        if note.alter < 3 then mitte(note.text, 18, 170, 90, note.farbe) end
      else
        mitte(note.text, 22, 170, 14, note.farbe)
      end
      ui.popDWriteFont()
    end)
  end
  if REGELN.drift and (drift.punkte >= 300 or drift.alter < 2.5) then
    ui.transparentWindow('linkeSpurDrift', vec2(fenster.x / 2 - 200, fenster.y * 0.7), vec2(400, 84), true, false, function ()
      ui.pushDWriteFont('Bahnschrift')
      if drift.punkte >= 300 then
        mitte(punkte(drift.punkte), 40, 200, 0, WEISS)
        mitte(string.format('Drift   %d°   x%.1f', drift.winkel, faktor()), 18, 200, 50, LEISE)
      else
        mitte(punkte(drift.ende), 40, 200, 0, drift.farbe)
        mitte(drift.farbe == ROT and 'Verloren' or drift.farbe == GRUEN and 'Bester Drift hier' or 'Drift', 18, 200, 50, LEISE)
      end
      ui.popDWriteFont()
    end)
  end
end
