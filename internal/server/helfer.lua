-- Linke Spur: Helfer im Spiel.
-- Sagt, warum ein Auto nicht losfährt, und bringt ein kleines Menü mit
-- (Chat öffnen, Glühbirne, „Linke Spur“). Die Tabelle REGELN setzt der
-- Launcher vor diesen Text, dazu ORTE, die Sprungpunkte der Map.

local sim = ac.getSim()
local URL = 'http://' .. ac.getServerIP() .. ':' .. ac.getServerPortHTTP()

-- Felder und Funktionen, die es in alten Fassungen des Custom Shaders Patch
-- noch nicht gab, dürfen das Skript nicht anhalten.
local function feld(ding, name, sonst)
  local ok, wert = pcall(function () return ding[name] end)
  if ok and wert ~= nil then return wert end
  return sonst
end

local function rufe(ding, name, ...)
  local f = feld(ding, name)
  if not f then return false end
  local ok, wert = pcall(f, ...)
  return ok, wert
end

local function verkehr(i)
  return (ac.getDriverName(i) or ''):sub(1, 8) == 'Verkehr '
end

local function melde(titel, text) rufe(ac, 'setMessage', titel, text) end

-- Warum geht es nicht los? ---------------------------------------------------

local function darfPhysik() local ok, erlaubt = rufe(physics, 'allowed') return ok and erlaubt end

local function heilen(auto)
  if REGELN.rennen then return false end
  local ok = rufe(physics, 'resetCarState', 0)
  local voll = rufe(physics, 'setCarFuel', 0, feld(auto, 'maxFuel', 40))
  return ok or voll
end

local function gasGedrueckt(auto)
  local ok, gedrueckt = rufe(ac, 'isControllerGasPressed')
  if ok and gedrueckt then return true end
  return feld(auto, 'gas', 0) > 0.4
end

-- grund nennt die Ursache in einem Satz, oder nil, wenn nichts auffällt.
local function grund(auto)
  local gang, tempo = feld(auto, 'gear', 1), feld(auto, 'speedKmh', 0)
  local drehzahl, leerlauf = feld(auto, 'rpm', 1000), feld(auto, 'rpmMinimum', 800)
  local gas, id = feld(auto, 'gas', 0), ac.getCarID(0)
  if feld(auto, 'fuel', 1) <= 0.02 then
    if heilen(auto) then return 'tank', 'Der Tank war leer. Er ist jetzt wieder voll.' end
    return 'tank', 'Der Tank ist leer. Fahr oder spring in die Box.'
  end
  if feld(auto, 'engineLifeLeft', 1000) <= 1 then
    if heilen(auto) then return 'motor', 'Der Motor war kaputt. Er ist jetzt wieder heil.' end
    return 'motor', 'Der Motor ist kaputt. Zurück in die Box, dort wird er repariert.'
  end
  if REGELN.eigene and REGELN.eigene[id] and not feld(auto, 'extendedPhysics', true) then
    if REGELN.physik then
      return 'physik', 'Dieses Auto hat eine eigene Physik, die dein Custom Shaders Patch nicht lädt. Patch aktualisieren (mindestens Build ' .. REGELN.eigene[id] .. ').'
    end
    return 'physik', 'Dieses Auto braucht die erweiterte Physik. Der Host hat sie ausgeschaltet.'
  end
  if feld(auto, 'handbrake', 0) > 0.25 and tempo < 8 then return 'handbremse', 'Die Handbremse ist angezogen.' end
  if feld(auto, 'manualPitsSpeedLimiterEnabled', false) then return 'limiter', 'Der Boxen-Limiter ist an und hält das Tempo unten.' end
  if gang == 0 then
    if feld(auto, 'hShifter', false) and not feld(auto, 'autoClutch', true) then
      return 'leerlauf', 'Leerlauf. Dieses Auto hat eine H-Schaltung: Ohne getretene Kupplung geht kein Gang rein. Schalte die automatische Kupplung ein.'
    end
    return 'leerlauf', 'Du bist im Leerlauf. Leg einen Gang ein.'
  end
  if drehzahl < leerlauf * 0.5 then return 'aus', 'Der Motor ist aus. Halte das Gas gedrückt, bis er wieder läuft.' end
  if tempo < 12 and gang >= 3 then
    if feld(auto, 'autoShift', false) then
      return 'automatik', 'Die Automatik hängt im ' .. gang .. '. Gang. Strg+G schaltet sie aus, dann von Hand runterschalten.'
    end
    return 'gang', 'Du fährst im ' .. gang .. '. Gang an. Schalte runter.'
  end
  if gas < 0.05 then
    return 'pedal', 'Das Spiel nimmt dein Gas gerade nicht an. Nach einem Abkürzer ist das eine Strafe, sonst stimmt die Belegung des Pedals nicht. Geht nur dieses eine Auto nicht, hat sein Ersteller es für fremde Server gesperrt.'
  end
  if tempo < 4 and feld(auto, 'clutch', 1) < 0.2 then return 'kupplung', 'Die Kupplung ist getreten. Ohne Pedal: automatische Kupplung einschalten.' end
  if tempo < 1.5 then return 'fest', 'Gas kommt an, aber das Auto steckt fest. Im Menü „Linke Spur“ gibt es „Auf die Fahrbahn“.' end
end

local wartet, takt, zuletzt, sperre = 0, 0, nil, 0

local function fahrbereit()
  if sim.isPaused or feld(sim, 'isInMainMenu', false) or feld(sim, 'isReplayActive', false) then return false end
  if REGELN.rennen and not feld(sim, 'isSessionStarted', true) then return false end
  return true
end

local function wacheGas(dt)
  takt, sperre = takt + dt, math.max(0, sperre - dt)
  if takt < 0.25 then return end
  local schritt = takt
  takt = 0
  local auto = ac.getCar(0)
  if not auto or not fahrbereit() or not gasGedrueckt(auto) then wartet = 0 return end
  local steht = feld(auto, 'speedKmh', 0) < 5
  local stumm = feld(auto, 'gas', 0) < 0.05
  if not steht and not stumm and not feld(auto, 'manualPitsSpeedLimiterEnabled', false) then wartet = 0 return end
  wartet = wartet + schritt
  if wartet < 1.8 then return end
  local art, text = grund(auto)
  if art and (sperre <= 0 or art ~= zuletzt) then
    zuletzt, sperre, wartet = art, 12, 0
    melde('Kein Gas?', text)
    pcall(function () ac.log('Linke Spur, kein Gas: ' .. art) end)
  end
end

-- Mitspieler ohne Kollision --------------------------------------------------

local geisterTakt = 0
local function geister(dt)
  geisterTakt = geisterTakt + dt
  if geisterTakt < 1 then return end
  geisterTakt = 0
  for i = 1, sim.carsCount - 1 do
    local c = ac.getCar(i)
    if c and c.isConnected and not verkehr(i) then rufe(physics, 'disableCarCollisions', i, true, true) end
  end
end

-- Springen -------------------------------------------------------------------

-- Je nach Fassung des Patch zeigt die Richtung nach vorn oder nach hinten.
-- Steht das Auto nach dem Sprung falsch herum, wird sie einmal umgedreht.
local vorzeichen, kontrolle = ac.storage('helferRichtung', -1), nil

local function stelle(k)
  local ok = rufe(physics, 'setCarPosition', 0, k.ort, k.richtung * vorzeichen:get())
  if ok and k.tempo then rufe(physics, 'setCarVelocity', 0, k.tempo) end
  return ok
end

local function springe(ort, richtung, tempo)
  local k = { ort = ort, richtung = richtung, tempo = tempo, zeit = 0.4 }
  local ok = stelle(k)
  if ok then kontrolle = k end
  return ok
end

local function pruefeSprung(dt)
  if not kontrolle then return end
  kontrolle.zeit = kontrolle.zeit - dt
  if kontrolle.zeit > 0 then return end
  local k = kontrolle
  kontrolle = nil
  if math.dot(ac.getCar(0).look, k.richtung) < -0.3 then
    vorzeichen:set(-vorzeichen:get())
    stelle(k)
  end
end

-- Abstand bis zur nächsten Fläche der Map, -1 wenn keine, nil wenn der Patch
-- das nicht kann.
local UNTEN, OBEN = vec3(0, -1, 0), vec3(0, 1, 0)
local function abstand(ort, richtung, weit)
  local ok, d = rufe(physics, 'raycastTrack', ort, richtung, weit)
  if ok then return d end
end

-- Die Linie der Map liegt manchmal unter dem Asphalt. Darum wird von oben
-- nachgemessen, wo die Straße wirklich ist.
local function aufAsphalt(p)
  local d = abstand(p + vec3(0, 3, 0), UNTEN, 8)
  if d and d >= 0 and d < 3 then return vec3(p.x, p.y + 3 - d, p.z) end
  return p
end

local function aufDieFahrbahn()
  local auto = ac.getCar(0)
  local ok, weg = rufe(ac, 'worldCoordinateToTrackProgress', auto.position)
  if not ok or not weg or weg < 0 then return false end
  local laenge = math.max(100, feld(sim, 'trackLengthM', 5000))
  local da, vorn = ac.trackProgressToWorldCoordinate(weg), ac.trackProgressToWorldCoordinate((weg + 5 / laenge) % 1)
  local richtung = vorn - da
  if richtung:lengthSquared() < 0.01 or not da:closerToThan(auto.position, 400) then return false end
  richtung = richtung:normalize()
  if math.dot(richtung, auto.look) < 0 then richtung = richtung * -1 end
  return springe(aufAsphalt(da) + vec3(0, 0.4, 0), richtung)
end

local function zurBox() return (rufe(physics, 'teleportCarTo', 0, feld(feld(ac, 'SpawnSet', {}), 'Pits', 'PIT'))) end

local function zuFreund(i)
  local c = ac.getCar(i)
  if not c then return false end
  return springe(aufAsphalt(c.position - c.look * 9) + vec3(0, 0.4, 0), c.look)
end

-- Orte hat die Server-Szene vermessen, mit mehreren Stellplätzen je Ort.
local function frei(p)
  local ort = vec3(p[1], p[2], p[3])
  for i = 1, sim.carsCount - 1 do
    local c = ac.getCar(i)
    if c and c.isConnected and c.position:closerToThan(ort, 4) then return false end
  end
  return true
end

local function zuOrt(ort)
  local p = ort[1]
  for _, q in ipairs(ort) do
    if frei(q) then p = q break end
  end
  local h = math.rad(p[4])
  return springe(vec3(p[1], p[2] + 0.3, p[3]), vec3(-math.sin(h), 0, -math.cos(h)))
end

-- Zurück auf die Straße ------------------------------------------------------

-- Das Skript merkt sich, wo das Auto in den letzten Sekunden sauber gefahren
-- ist. Nach einem Crash geht es von dort mit etwas weniger Tempo weiter.
local zeit, spur, spurTakt = 0, {}, 0
local tempi, erster, einschlag = {}, -99, -99   -- wann es gekracht hat; überschlägt sich das Auto, zählt der erste Schlag
local hilfe, schutz, liegt = 0, 0, 0    -- Sekunden: Knopf zu sehen, ohne Kollision, schon hilflos
local hier = nil
local vonSelbst = ac.storage('helferVonSelbst', false)
local taste
pcall(function () taste = ac.ControlButton('linkespur/zurueck', feld(ui.KeyIndex, 'End', 35)) end)

local function kopie(v) return vec3(v.x, v.y, v.z) end

local function darfZurueck() return REGELN.menue ~= false and REGELN.springen ~= false and not REGELN.rennen end

local function merkeSpur(dt)
  local a = ac.getCar(0)
  if not a or not fahrbereit() then return end
  zeit, spurTakt, hilfe = zeit + dt, spurTakt + dt, math.max(0, hilfe - dt)
  local v, hoch = feld(a, 'speedKmh', 0), 0
  -- Gesprungen: Von hier führt kein Weg zurück an die alte Stelle.
  if hier and not hier:closerToThan(a.position, 20 + v * dt) then spur, tempi, erster, einschlag, hilfe = {}, {}, -99, -99, 0 end
  hier = kopie(a.position)
  for i = #tempi, 1, -1 do
    if zeit - tempi[i][1] > 0.3 then table.remove(tempi, i) else hoch = math.max(hoch, tempi[i][2]) end
  end
  tempi[#tempi + 1] = { zeit, v }
  local beruehrt, oben = feld(a, 'collisionDepth', 0) > 0, feld(feld(a, 'up', {}), 'y', 1)
  if beruehrt and hoch - v > 30 then
    if zeit - einschlag > 5 then erster = zeit end
    einschlag, hilfe = zeit, 12
  end
  -- Auf dem Dach oder in der Wand: Da kommt man allein nicht raus.
  if v < 5 and (oben < 0.4 or beruehrt) then liegt = liegt + dt else liegt = 0 end
  if liegt > 1.5 then hilfe = math.max(hilfe, 3) end
  if spurTakt >= 0.25 then
    spurTakt = 0
    if v > 30 and not beruehrt and oben > 0.8 and feld(a, 'wheelsOutside', 0) < 3 and zeit - einschlag > 3
      and (abstand(a.position + vec3(0, 0.5, 0), UNTEN, 4) or 0) >= 0 then
      spur[#spur + 1] = { zeit = zeit, ort = kopie(a.position), richtung = kopie(a.look), tempo = kopie(a.velocity) }
      if #spur > 80 then table.remove(spur, 1) end
    end
  end
  if schutz > 0 then
    schutz = schutz - dt
    if schutz <= 0 then
      -- Steht noch jemand im Weg, bleibt das Auto kurz länger durchlässig.
      for i = 1, sim.carsCount - 1 do
        local c = ac.getCar(i)
        if c and c.isConnected and c.position:closerToThan(a.position, 5) then schutz = 0.3 return end
      end
      rufe(physics, 'disableCarCollisions', 0, false, true)
    end
  end
end

local function zurueck()
  local a = ac.getCar(0)
  if not darfZurueck() then return false, 'Zurücksetzen ist auf diesem Server aus.' end
  if feld(a, 'speedKmh', 0) > 60 and zeit - einschlag > 4 then return false, 'Das geht nur, wenn du langsam bist oder nach einem Crash.' end
  local bis, ziel = (zeit - einschlag < 25 and erster or zeit) - 2, nil
  for i = #spur, 1, -1 do
    if spur[i].zeit <= bis then ziel = spur[i] break end
  end
  local ok
  heilen(a)
  if ziel then
    rufe(physics, 'disableCarCollisions', 0, true, true)
    schutz = 3
    ok = springe(ziel.ort + vec3(0, 0.15, 0), ziel.richtung, ziel.tempo * 0.7)
  else
    ok = aufDieFahrbahn()
  end
  if not ok then return false, 'Hier kenne ich keine Straße. Nimm die Box.' end
  -- Der Weg bis hierher bleibt gemerkt, falls es gleich noch einmal kracht.
  hier = ziel and ziel.ort or nil
  while ziel and spur[#spur] ~= ziel do table.remove(spur) end
  tempi, erster, einschlag, hilfe, liegt = {}, -99, -99, 0, 0
  return true
end

local function zurueckOderSagen()
  local gut, warum = zurueck()
  if not gut then
    hilfe = 0
    melde('Zurück auf die Straße', warum)
  end
end

-- Nach manchen Crashs drückt das Spiel ein Auto durch die Straße. Der Patch
-- setzt es erst nach fünf Metern Fall in die Box. Hier geht es sofort dorthin
-- zurück, wo es eben noch gefahren ist.
local gefangen = -99
local function durchDieMap(a, ziel)
  local tiefer = ziel.ort.y - a.position.y
  if tiefer <= 1 then return false end
  local runter = feld(feld(a, 'velocity', {}), 'y', 0)
  local drunter = abstand(a.position + vec3(0, 0.5, 0), UNTEN, 80)
  if not drunter then return false end
  -- Unter sich nichts mehr und am Fallen.
  if drunter < 0 and runter < -4 then return true end
  -- Weit unten und im freien Fall: in den Abgrund oder ins Innere eines Bergs.
  if tiefer > 12 and runter < -12 then return true end
  -- Zwischen sich und der Höhe von eben liegt eine Fläche: Das Auto ist darunter.
  -- Nur beim Fallen oder nach einem Crash, sonst ist das eine Brücke.
  if tiefer <= 1.5 or runter > -4 and zeit - einschlag >= 8 then return false end
  local d = abstand(vec3(a.position.x, ziel.ort.y + 3, a.position.z), UNTEN, tiefer + 2)
  return d ~= nil and d >= 0
end

local function faengt()
  local a, ziel = ac.getCar(0), spur[#spur]
  if REGELN.retten == false or REGELN.rennen or not a or not ziel or not fahrbereit() then return end
  if not durchDieMap(a, ziel) then return end
  -- Gleich wieder durch? Dann liegt es an der Stelle, ab in die Box.
  if zeit - gefangen < 6 then zurBox() spur = {} return end
  gefangen = zeit
  rufe(physics, 'disableCarCollisions', 0, true, true)
  schutz = 3
  if not springe(ziel.ort + vec3(0, 0.15, 0), ziel.richtung, ziel.tempo * 0.5) then return end
  hier, tempi, erster, einschlag, hilfe, liegt = ziel.ort, {}, -99, -99, 0, 0
  melde('Zurück auf die Straße', 'Du warst unter der Map.')
end

local function wacheZurueck(dt)
  merkeSpur(dt)
  faengt()
  if not darfZurueck() then return end
  local ok, gedrueckt = pcall(function () return taste:pressed() end)
  local auto = vonSelbst:get() and hilfe > 0 and (liegt > 1.5 or zeit - einschlag > 1.5 and zeit - einschlag < 6 and feld(ac.getCar(0), 'speedKmh', 0) < 25)
  if ok and gedrueckt or auto then zurueckOderSagen() end
end

-- Passivmodus ----------------------------------------------------------------

-- Wer ihn einschaltet, durch den fahren Mitspieler hindurch, und umgekehrt.
-- Der Verkehr bleibt fest.
local passiv, passive, aus = ac.storage('helferPassiv', false), {}, {}
local passivTakt = 99
local passivFunk = ac.OnlineEvent({ key = ac.StructItem.key('linkeSpurPassiv1'), an = ac.StructItem.boolean() }, function (von, d)
  if von and von.index ~= 0 then passive[von.index] = d.an and 12 or nil end
end)

local function wachePassiv(dt)
  if REGELN.geister or REGELN.rennen then return end
  passivTakt = passivTakt + dt
  for i, rest in pairs(passive) do passive[i] = rest > dt and rest - dt or nil end
  if passivTakt < 1 and passivTakt >= 0 then return end
  passivTakt = 0
  if passiv:get() then passivFunk({ an = true }) end
  for i = 1, sim.carsCount - 1 do
    local c = ac.getCar(i)
    local soll = c and c.isConnected and not verkehr(i) and (passiv:get() or passive[i] ~= nil) or false
    if soll ~= (aus[i] or false) then
      aus[i] = soll
      rufe(physics, 'disableCarCollisions', i, soll, true)
    end
  end
end

local function schaltePassiv()
  passiv:set(not passiv:get())
  passivFunk({ an = passiv:get() })
  passivTakt = 99
end

-- Vom Server holen -----------------------------------------------------------

-- Die Nummer hinten sorgt dafür, dass keine alte Fassung aus einem
-- Zwischenspeicher kommt.
local function hole(datei, fertig)
  return pcall(function ()
    web.get(URL .. '/static/linkespur/' .. datei .. '?' .. math.floor(os.clock() * 10), function (err, antwort)
      if err or not antwort or antwort.status ~= 200 then return fertig(nil) end
      local ok, daten = pcall(JSON.parse, antwort.body)
      fertig(ok and type(daten) == 'table' and daten or nil)
    end)
  end)
end

local geholt = {}   -- Datei → { zeit, daten }
local function stand(datei, sekunden)
  local g = geholt[datei] or { zeit = -99 }
  geholt[datei] = g
  if os.clock() - g.zeit >= sekunden then
    g.zeit = os.clock()
    hole(datei, function (d) g.daten = d or g.daten end)
  end
  return g.daten
end

-- Mitkommen ------------------------------------------------------------------

-- Beim Wechsel der Map geht der Server kurz weg und kommt mit einem neuen Lauf
-- wieder. Wer den Launcher offen hat, den holt der Launcher. Alle anderen
-- verbindet ein paar Sekunden später dieses Skript neu.
local lauf, ziel, fertig = nil, nil, false      -- ziel: { name, track, layout, gleich, rest, da }
local fragt, seit, ausfall = false, 5, 0

local function frageRunde(dt)
  seit = seit + dt
  if seit < (fragt and 20 or (ziel or ausfall > 0) and 2 or 5) then return end
  fragt, seit = true, 0
  hole('runde.json', function (d)
    fragt = false
    if not d or not d.run then ausfall = ausfall + 1 return end
    ausfall = 0
    lauf = lauf or d.run
    if d.run ~= lauf then
      ziel = ziel or {}
      ziel.da = ziel.da or 0
    elseif d.next then
      ziel = ziel or { name = d.next.name, track = d.next.track, layout = d.next.layout, gleich = d.next.same, rest = d.next['in'] }
    else
      ziel, fertig = nil, false                 -- abgesagt
    end
  end)
end

local function kommMit(dt)
  if fertig then return end
  frageRunde(dt)
  if not ziel then return end
  ziel.rest = math.max(0, (ziel.rest or 0) - dt)
  if not ziel.da then return end
  ziel.da = ziel.da + dt
  if ziel.da > 12 then
    fertig = true
    rufe(ac, 'reconnectTo', { carID = ac.getCarID(0), trackID = ziel.track, trackLayoutID = ziel.layout })
  end
end

local function schild()
  if fertig then return end
  if ziel then
    local name = ziel.gleich and 'Server startet neu' or 'Nächste Map: ' .. (ziel.name or 'neu')
    if ziel.da then return name, 'Es geht gleich weiter.' end
    if ziel.rest > 0 then return name, string.format('In %d Sekunden. Du kommst automatisch mit.', math.ceil(ziel.rest)) end
    return name, 'Bleib im Spiel, du kommst automatisch mit.'
  end
  if lauf and ausfall > 1 then return 'Server startet neu', 'Bleib im Spiel, du kommst automatisch zurück.' end
end

local function kasten(name, x, y, titel, text, knopf, tu)
  ui.transparentWindow(name, vec2(x, y), vec2(400, 112), true, true, function ()
    ui.pushDWriteFont('Bahnschrift')
    ui.drawRectFilled(vec2(0, 0), vec2(400, 112), rgbm(0.07, 0.07, 0.08, 0.9), 2)
    ui.dwriteDrawText(titel, 20, vec2(16, 12), rgbm(1, 0.82, 0.12, 1))
    ui.dwriteDrawText(text, 15, vec2(16, 42), rgbm(1, 1, 1, 0.75))
    ui.popDWriteFont()
    ui.setCursor(vec2(16, 72))
    if ui.button(knopf, vec2(180, 26)) then tu() end
  end)
end

function script.drawUI()
  local fenster = ac.getUI().windowSize
  local titel, text = schild()
  if titel then kasten('linkeSpurWechsel', fenster.x - 424, 24, titel, text, 'Nicht mitkommen', function () fertig = true end) end
  if hilfe > 0 and darfZurueck() and feld(ac.getCar(0), 'speedKmh', 0) < 60 then
    kasten('linkeSpurZurueck', fenster.x / 2 - 200, fenster.y - 300, 'Zurück auf die Straße', 'Taste Ende oder Klick. Weiter geht es kurz vor dem Crash.', 'Zurück auf die Straße', zurueckOderSagen)
  end
end

-- Menü -----------------------------------------------------------------------

local meldung = nil

local function knopf(text, breite) return ui.button(text, vec2(breite or ui.availableSpaceX(), 0)) end

local function daten()
  local a = ac.getCar(0)
  local teile = { 'Auto ' .. tostring(ac.getCarID(0)), 'Patch ' .. tostring(ac.getPatchVersionCode()) }
  for _, n in ipairs({ 'gas', 'brake', 'clutch', 'handbrake', 'gear', 'rpm', 'rpmMinimum', 'speedKmh', 'fuel', 'engineLifeLeft', 'autoShift', 'autoClutch', 'hShifter', 'extendedPhysics', 'manualPitsSpeedLimiterEnabled', 'isInPitlane' }) do
    teile[#teile + 1] = n .. ' ' .. tostring(feld(a, n, '?'))
  end
  teile[#teile + 1] = 'Physik erlaubt ' .. tostring(darfPhysik())
  local ok, p = rufe(ac, 'isControllerGasPressed')
  teile[#teile + 1] = 'Pedal gedrückt ' .. tostring(ok and p)
  return table.concat(teile, ', ')
end

local function sage(ok, gut, schlecht) meldung = ok and gut or schlecht end

local function menue()
  if REGELN.rennen then
    ui.textWrapped('Im Rennen gibt es hier nur das Nötigste.')
  elseif REGELN.springen ~= false then
    ui.text('Nach einem Crash')
    if knopf('Zurück auf die Straße (Taste Ende)') then
      local gut, warum = zurueck()
      sage(gut, 'Weiter geht’s.', warum)
    end
    if ui.checkbox('Von selbst zurück, wenn es gekracht hat', vonSelbst:get()) then vonSelbst:set(not vonSelbst:get()) end
    pcall(function ()
      ui.text('Taste ändern:')
      ui.sameLine()
      taste:control(vec2(140, 0))
    end)
    ui.separator()
    ui.text('Springen')
    if knopf('Auf die Fahrbahn') then sage(aufDieFahrbahn(), 'Weiter geht’s.', 'Hier kenne ich keine Fahrbahn. Nimm die Box.') end
    if knopf('In die Box') then sage(zurBox(), 'Du stehst in der Box.', 'Das lässt dein Custom Shaders Patch nicht zu.') end
    for i = 1, sim.carsCount - 1 do
      local c = ac.getCar(i)
      if c and c.isConnected and not verkehr(i) and knopf('Zu ' .. (ac.getDriverName(i) or 'Mitspieler') .. '##' .. i) then
        sage(zuFreund(i), 'Du stehst hinter deinem Freund.', 'Das lässt dein Custom Shaders Patch nicht zu.')
      end
    end
    if #ORTE > 0 then
      ui.combo('##orte', 'Orte auf der Map', function ()
        for _, o in ipairs(ORTE) do
          if ui.selectable(o.name) then sage(zuOrt(o), 'Du bist da: ' .. o.name .. '.', 'Das lässt dein Custom Shaders Patch nicht zu.') end
        end
      end)
    end
    ui.separator()
  end
  if not REGELN.rennen and not REGELN.geister then
    if ui.checkbox('Passivmodus: Mitspieler fahren durch mich durch', passiv:get()) then schaltePassiv() end
    for i in pairs(passive) do ui.text((ac.getDriverName(i) or 'Mitspieler') .. ' fährt passiv.') end
    ui.separator()
  end
  if not REGELN.rennen and knopf('Heil machen und volltanken') then
    sage(heilen(ac.getCar(0)), 'Alles wieder heil, Tank voll.', 'Das lässt dein Custom Shaders Patch nicht zu. In der Box geht es.')
  end
  if knopf('Neu verbinden') then rufe(ac, 'reconnectTo', {}) end
  local info = stand('info.json', 5)
  local autos = info and info.cars
  if autos and #autos > 1 then
    ui.separator()
    ui.text('Auto wechseln')
    for _, a in ipairs(autos) do
      if a.id ~= ac.getCarID(0) and knopf(a.name .. '##' .. a.id) then rufe(ac, 'reconnectTo', { carID = a.id }) end
    end
  end
  ui.separator()
  if knopf('Kein Gas? Daten kopieren') then
    sage(rufe(ac, 'setClipboardText', daten()), 'Kopiert. Mit Strg+V einfügen.', 'Kopieren geht hier nicht.')
  end
  if meldung then ui.textWrapped(meldung) end
end

-- Abstimmen geht auch ohne dieses Menü: „Map 3“ in den Chat.
local gewaehlt = nil

local function wahl()
  local info = stand('info.json', 5)
  local maps = info and info.maps or {}
  ui.textWrapped('Will mehr als die Hälfte dieselbe Map, wechseln alle zusammen.')
  for _, m in ipairs(maps) do
    if knopf(m.name .. (gewaehlt == m.n and '  (deine Wahl)' or '') .. '##map' .. m.n) and gewaehlt ~= m.n then
      gewaehlt = m.n
      rufe(ac, 'sendChatMessage', 'Map ' .. m.n .. ': ' .. m.name)
    end
  end
  if #maps == 0 then ui.textWrapped('Der Host hat noch keine zweite Map.') end
end

local function rundenzeit(ms) return string.format('%d:%02d.%03d', ms / 60000, ms / 1000 % 60, ms % 1000) end
local function zahl(n) return (tostring(n):reverse():gsub('(%d%d%d)', '%1.'):reverse():gsub('^%.', '')) end

local TAFELN = {
  { 'sprint', 'Sprint', zahl }, { 'lang', 'Lang', zahl }, { 'punkte', 'Endlos', zahl }, { 'drift', 'Drift', zahl }, { 'runden', 'Rundenzeit', rundenzeit },
  { 'duelle', 'Duelle', function (n) return n == 1 and '1 Sieg' or n .. ' Siege' end }
}

local nurWoche = false

local function bestenliste()
  local tafel, leer = stand('tafel.json', 3) or {}, true
  if ui.checkbox('Nur diese Woche', nurWoche) then nurWoche = not nurWoche end
  for _, t in ipairs(TAFELN) do
    local liste = tafel[(nurWoche and 'woche:' or '') .. t[1]]
    if liste and #liste > 0 then
      if not leer then ui.separator() end
      leer = false
      ui.text(t[2])
      for i, r in ipairs(liste) do ui.text(string.format('%d.  %s   %s', i, r.name, t[3](r.wert))) end
    end
  end
  if leer then ui.textWrapped(nurWoche and 'Diese Woche steht hier noch nichts.' or 'Auf dieser Map steht noch nichts.') end
end

local function eintrag(icon, titel, inhalt)
  pcall(function ()
    ui.registerOnlineExtra(ui.Icons[icon] or ui.Icons.Info, titel, function () return true end, inhalt, nil, ui.OnlineExtraFlags.Tool)
  end)
end

if REGELN.menue ~= false then
  eintrag('Car', 'Linke Spur', menue)
  eintrag('Leaderboard', 'Bestenliste', bestenliste)
end
if REGELN.wahl then eintrag('Map', 'Nächste Map wählen', wahl) end

-- Hinweis beim Beitreten, die ersten drei Male
local gruss = 6
local gesehen = ac.storage('helferHinweis', 0)

function script.update(dt)
  kommMit(dt)
  if REGELN.geister then geister(dt) end
  wachePassiv(dt)
  pruefeSprung(dt)
  wacheZurueck(dt)
  if REGELN.menue == false then return end
  wacheGas(dt)
  if gruss > 0 and fahrbereit() then
    gruss = gruss - dt
    if gruss <= 0 and gesehen:get() < 3 then
      gesehen:set(gesehen:get() + 1)
      melde('Linke Spur', 'Zu Freunden springen, Auto wechseln, Map wählen, Duell: Chat öffnen, dann die Glühbirne.')
    end
  end
end
