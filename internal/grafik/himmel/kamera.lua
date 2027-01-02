--[[
  Linke Spur: eine Kamera, die das Bild belichtet wie eine echte. Sie ersetzt
  die Nachbearbeitung des Spiels, solange der Look „Brutal“ an ist: knappe
  Belichtung, Verwischen der Umgebung, Lichtschein, nasse Straße, Regen.

  Geht hier etwas schief, macht das Spiel sein Bild wieder selbst.
]]

if not (Sim and OnResolutionChange and GammaFixBrightnessOffset and ac.onPostProcessing and render.fullscreenPass and CurrentConditions) then
  ac.log('Linke Spur: dieses Standardwetter kenne ich nicht, keine eigene Kamera')
  return
end

-- Was der Launcher je nach Stufe einstellt
local W = {an = true, taps = 10, schritte = 14, strahlen = true, saum = true, tropfen = 2}
do
  local ok, w = pcall(require, 'linkespur/werte')
  if ok and type(w) == 'table' and type(w.kamera) == 'table' then for k, v in pairs(w.kamera) do W[k] = v end end
end
if not W.an then return end

-- Merkzettel wie beim Himmel: nach zwei Abstürzen bleibt die Kamera aus
local MERK = ac.getFolder(ac.FolderID.ExtCfgState) .. '/linkespur_kamera.txt'
local function merke(t) pcall(io.save, MERK, t) end
local versuch
do
  local ok, t = pcall(io.load, MERK, '')
  versuch = ok and tonumber(tostring(t or ''):match('^probe (%d+)')) or 0
  if versuch >= 2 then
    ac.log('Linke Spur: Kamera zweimal nicht hochgekommen, sie bleibt aus')
    return
  end
end

local FX, RAUSCHEN = 'linkespur/kamera.fx', 'linkespur/rauschen3D.dds'
local lerp, sat, lag = math.lerp, math.saturateN, math.applyLag
local WAGEN = 8

---------------------------------------------------------------- Werte aus dem Launcher

local DATEI = ac.getFolder(ac.FolderID.ACDocuments) .. '/cfg/extension/state/linkespur_look.ini'
local L = {KAM_AN = 0, KAM_EV = 0, KAM_WISCH = 1, KAM_NASS = 1, KAM_KRAFT = 1, KAM_KORN = 1}
local gelesen, warte, weg = nil, 0, 0

local function lies(dt)
  warte = warte - dt
  if warte > 0 then return end
  warte = 2
  local ok, t = pcall(io.load, DATEI)
  if not ok or type(t) ~= 'string' then
    weg = weg + 1
    if weg < 2 then return end -- der Launcher schreibt vielleicht gerade
    t = '' -- kein Look, keine Kamera
  else
    weg = 0
  end
  if t == gelesen then return end
  gelesen = t
  L.KAM_AN = 0
  for k, x in t:gmatch('([%u_]+)=(%-?[%d%.]+)') do
    if L[k] then L[k] = tonumber(x) or L[k] end
  end
end

---------------------------------------------------------------- Werte für die Shader

local linse, wurf = vec4(1, 1, 0.1, 1000), 0
local alt1, alt2, alt3 = vec4(), vec4(), vec4()
local welt1, welt2, bodenOben = vec4(), vec4(), vec3(0, 1, 0)
local belichtung = 1

local tempoWerte = {gLinse = linse, gAlt1 = alt1, gAlt2 = alt2, gAlt3 = alt3, gVerschluss = 0, gSeiten = 1, gLaenge = 0.1, gEigen = 0, gWeit = 0, gZahl = 0, gRueck = vec2()}
for i = 0, WAGEN - 1 do
  tempoWerte['gMitte' .. i], tempoWerte['gSeite' .. i], tempoWerte['gVorn' .. i], tempoWerte['gFahrt' .. i] = vec4(), vec4(), vec4(), vec4()
  tempoWerte['gDreh' .. i], tempoWerte['gRoll' .. i] = vec3(), vec3()
end
local nassWerte = {gLinse = linse, gHalb = vec2(), gOben = vec3(0, 1, 0), gWelt1 = welt1, gWelt2 = welt2, gWeltX = vec3(1, 0, 0), gWeltZ = vec3(0, 0, 1),
  gNass = vec4(), gZeit = 0, gWurf = 0}
local filmWerte = {
  gKurve = vec4(1.4, 0.96, 1, 0.1), gFarbe = vec4(1, 0, 0, 0), gDunkel = rgb(1, 1, 1), gHell = rgb(1, 1, 1), gGrund = 0, gKoernung = 0, gBasis = 45, gLicht = 1,
}
local bildWerte = {
  gGroesse = vec2(), gKachel = vec2(), gWeich = vec2(), gWurf = 0, gSaum = 0, gSchaerfe = vec2(), gSchein = vec3(), gSonnenfarbe = rgb(), gVignette = 0,
  gLinse = linse, gRegen = vec3(), gWind = 0, gLauf = 0, gZeit = 0, gSeiten = 1,
}
for k, v in pairs(filmWerte) do bildWerte[k] = v end

-- Kurve: Mittelgrau bleibt, Lampen dürfen zwölfmal so hell sein wie Weiß
local function kurve(steil)
  local a, d, m, h = steil, 0.95, 0.12, 12
  local ma, mad, ha, had = m ^ a, m ^ (a * d), h ^ a, h ^ (a * d)
  filmWerte.gKurve:set(a, d, (-ma + ha * m) / ((had - mad) * m), (had * ma - ha * mad * m) / ((had - mad) * m))
end

local function look()
  local k = L.KAM_KRAFT
  kurve(lerp(1.12, 1.45, k))
  filmWerte.gFarbe:set(lerp(1, 1.1, k), lerp(0.25, 0.85, k), lerp(0, 0.4, k), lerp(0, 0.2, k))
  filmWerte.gDunkel:set(lerp(1, 0.88, k), lerp(1, 1, k), lerp(1, 1.13, k))
  filmWerte.gHell:set(lerp(1, 1.05, k), lerp(1, 1, k), lerp(1, 0.9, k))
  filmWerte.gGrund = 0.008 * k
  bildWerte.gGrund, bildWerte.gKoernung = filmWerte.gGrund, 0.03 * L.KAM_KORN
  bildWerte.gVignette = 0.32 * k
  bildWerte.gSaum = 0.0035 * k
  bildWerte.gSchaerfe:set(0.5, 0.2 * k)
end

---------------------------------------------------------------- Durchgänge

local satz -- alles, was von der Auflösung abhängt

local function leinwand(b, h, format) return ui.ExtraCanvas(vec2(math.ceil(b), math.ceil(h)), 1, render.AntialiasingMode.None, format) end

local function pass(ziel, defs, tex, werte)
  return {ziel = ziel, p = {async = true, shader = FX, defines = defs, textures = tex, values = werte}}
end

local function baue(g)
  local F = render.TextureFormat
  local s = {groesse = g:clone(), klein = {}, licht = {}, gross = {}}
  local b, h = math.ceil(g.x / 2), math.ceil(g.y / 2)
  local alt = {b = g.x, h = g.y, bild = 'dynamic::pp::hdr'}

  s.tempo = pass(leinwand(b, h, F.R16G16B16A16.Float), {TEMPO = 1}, {['txTiefe.1'] = 'dynamic::pp::depth'}, tempoWerte)
  if W.taps > 0 then
    local kb, kh = math.ceil(b / 16), math.ceil(h / 16)
    s.kachel = pass(leinwand(kb, kh, F.R16G16.Float), {KACHEL = 1}, {txTempo = s.tempo.ziel})
    s.nachbar = pass(leinwand(kb, kh, F.R16G16.Float), {NACHBAR = 1, RING = 2}, {txKachel = s.kachel.ziel})
    bildWerte.gKachel:set(16 / b, 16 / h)
  end

  local stufen = math.clamp(math.floor(math.log(g.y, 2)) - 4, 3, 6)
  for i = 1, math.min(stufen, 5) do
    local n = {b = math.max(2, math.ceil(alt.b / 2)), h = math.max(2, math.ceil(alt.h / 2))}
    n.bild = leinwand(n.b, n.h, i == 1 and F.R16G16B16A16.Float or F.R11G11B10.Float)
    s.klein[i] = pass(n.bild, {KLEIN = math.min(i, 2)}, {txBild = alt.bild}, {gPixel = vec2(1 / alt.b, 1 / alt.h), gZahm = 1, gBasis = 45})
    alt = n
    s.klein[i].b, s.klein[i].h = n.b, n.h
  end

  -- Lichtschein: nur die Lampen, immer halb so groß, dann alle Weiten übereinander
  alt = {b = s.klein[1].b, h = s.klein[1].h, bild = s.klein[1].ziel}
  for i = 1, stufen - 1 do
    local n = {b = math.max(2, math.ceil(alt.b / 2)), h = math.max(2, math.ceil(alt.h / 2))}
    n.bild = leinwand(n.b, n.h, F.R11G11B10.Float)
    s.licht[i] = pass(n.bild, {KLEIN = i == 1 and 3 or 2}, {txBild = alt.bild}, {gPixel = vec2(1 / alt.b, 1 / alt.h), gZahm = 1, gBasis = 45, gKnie = 1})
    s.licht[i].b, s.licht[i].h = n.b, n.h
    alt = n
  end
  local weit = s.licht[stufen - 1]
  for i = stufen - 2, 1, -1 do
    local n = s.licht[i]
    s.gross[#s.gross + 1] = pass(leinwand(n.b, n.h, F.R11G11B10.Float), {GROSS = 1}, {txNah = n.ziel, txWeit = weit.ziel},
      {gPixel = vec2(1 / weit.b, 1 / weit.h), gMisch = i == stufen - 2 and 0.4 or i == 1 and 0.62 or 0.7})
    weit = s.gross[#s.gross]
    weit.b, weit.h = n.b, n.h
    if i == math.min(3, stufen - 2) then s.hof = weit end
  end
  s.schein = weit
  bildWerte.gWeich:set(0.5 / s.hof.b, 0.5 / s.hof.h)

  s.messen = pass(leinwand(8, 4, F.R16.Float), {MESSEN = 1}, {txBild = s.klein[math.min(4, stufen)].ziel, txTempo = s.tempo.ziel})
  if W.tropfen > 0 then s.luft = pass(leinwand(8, 4, F.R11G11B10.Float), {LUFT = 1}, {txBild = s.klein[math.min(4, stufen)].ziel}, {gZahm = 1}) end
  if W.strahlen then
    local q = s.klein[2]
    local eins, zwei = leinwand(q.b, q.h, F.R11G11B10.Float), leinwand(q.b, q.h, F.R11G11B10.Float)
    s.strahl1 = pass(eins, {STRAHLEN = 1}, {txBild = q.ziel, txTempo = s.tempo.ziel}, {gSonne = vec3(), gSeiten = 1, gGrenze = 1})
    s.strahl2 = pass(zwei, {STRAHLEN = 2}, {txBild = eins, txTempo = s.tempo.ziel}, {gSonne = vec3(), gSeiten = 1, gGrenze = 1})
  end
  if W.schritte > 0 then
    s.nass = pass(leinwand(b, h, F.R16G16B16A16.Float), {NASS = 1, SCHRITTE = W.schritte},
      {txTempo = s.tempo.ziel, txBild1 = s.klein[1].ziel, txBild2 = s.klein[2].ziel, txBild3 = s.klein[3].ziel, txBild4 = s.klein[math.min(5, stufen)].ziel, txRauschen = RAUSCHEN}, nassWerte)
    nassWerte.gHalb:set(b, h)
  end

  tempoWerte.gSeiten, bildWerte.gSeiten = g.x / g.y, g.x / g.y
  bildWerte.gGroesse:set(g)

  -- Vier Fassungen des letzten Durchgangs: mit und ohne Nässe und Regen
  s.bild = {}
  function s.fassung(nass, regen, strahl)
    local i = (nass and 1 or 0) + (regen and 2 or 0) + (strahl and 4 or 0)
    if not s.bild[i] then
      local tex = {txBild = 'dynamic::pp::hdr', txTempo = s.tempo.ziel, txBild1 = s.klein[1].ziel, txBild3 = s.klein[3].ziel, txSchein = s.schein.ziel, txHof = s.hof.ziel}
      if s.nachbar then tex.txKachel = s.nachbar.ziel end
      if nass then tex.txNass = s.nass.ziel end
      if regen then tex['txTiefe.1'], tex.txLuft = 'dynamic::pp::depth', s.luft.ziel end
      if strahl then tex.txStrahl = s.strahl2.ziel end
      s.bild[i] = {
        blendMode = render.BlendMode.Opaque, depthMode = render.DepthMode.Off, async = true, shader = FX, textures = tex, values = bildWerte,
        defines = {BILD = 1, TAPS = W.taps, NASSE = nass and 1 or 0, TROPFEN = regen and W.tropfen or 0, STRAHL = strahl and 1 or 0, SAUM = W.saum and 1 or 0},
      }
    end
    return s.bild[i]
  end
  return s
end

table.insert(OnResolutionChange, function() satz = nil end)

local function mal(d) return d.ziel:updateWithShader(d.p) ~= false end

---------------------------------------------------------------- Bewegung

local rechts, oben, vorn, ort = vec3(1, 0, 0), vec3(0, 1, 0), vec3(0, 0, 1), vec3()
local altRechts, altOben, altVorn, altOrt = vec3(), vec3(), vec3(), vec3()
local letztesBild, kennt = -1, false
local fahrt, tmp = vec3(), vec3()
local stand, nah = {}, {}
local dtRuhig = 1 / 60

local function achsen(p)
  -- Spalten der Ansicht: rechts, oben, nach hinten oder vorn
  local a, b, c, d = p.viewMatrix.row1, p.viewMatrix.row2, p.viewMatrix.row3, p.viewMatrix.row4
  oben:set(a.y, b.y, c.y)
  if oben:dot(Sim.cameraUp) > 0.97 then
    rechts:set(a.x, b.x, c.x)
    vorn:set(a.z, b.z, c.z)
    ort:set(0, 0, 0):addScaled(rechts, -d.x):addScaled(oben, -d.y):addScaled(vorn, -d.z)
    if vorn:dot(Sim.cameraLook) < 0 then vorn:scale(-1) end
    if ort:distanceSquared(Sim.cameraPosition) > 400 then ort:set(Sim.cameraPosition) end
  else
    vorn:set(Sim.cameraLook)
    oben:set(Sim.cameraUp)
    rechts:set(Sim.cameraSide)
    ort:set(Sim.cameraPosition)
    tmp:set(ort):addScaled(vorn, 10):add(rechts)
    local q = render.projectPoint(tmp)
    if q and q.x < 0.5 then rechts:scale(-1) end
  end
end

local function inAnsicht(ziel, v) -- Richtung in Achsen der Kamera
  ziel.x, ziel.y, ziel.z = rechts:dot(v), oben:dot(v), vorn:dot(v)
end

local function zeile(ziel, achse, weg)
  ziel:set(achse:dot(rechts), achse:dot(oben), achse:dot(vorn), achse:dot(weg))
end

local function wagen(n, frisch, foto)
  -- die nächsten Autos, das eigene immer
  local eigener, zahl = Sim.focusedCar, 0
  for i = 0, Sim.carsCount - 1 do
    local c = ac.getCar(i)
    if c and c.isActive ~= false and c.isConnected ~= false then
      local weit = i == eigener and -1 or c.distanceToCamera
      if weit < 140 then
        local at = math.min(zahl + 1, WAGEN + 1)
        while at > 1 and nah[at - 1].weit > weit do
          nah[at] = nah[at] or {}
          nah[at].weit, nah[at].auto, nah[at].nr = nah[at - 1].weit, nah[at - 1].auto, nah[at - 1].nr
          at = at - 1
        end
        if at <= WAGEN then
          nah[at] = nah[at] or {}
          nah[at].weit, nah[at].auto, nah[at].nr = weit, c, i
          zahl = math.min(zahl + 1, WAGEN)
        end
      end
    end
  end
  local weitester = 0
  for k = 1, zahl do
    local c, nr = nah[k].auto, nah[k].nr
    local s = stand[nr]
    if not s then
      s = {ort = vec3(), seite = vec3(), vorn = vec3(), altOrt = vec3(), altSeite = vec3(), altVorn = vec3(), bild = -9}
      stand[nr] = s
    end
    if s.bild ~= n then
      s.altOrt:set(s.ort) s.altSeite:set(s.seite) s.altVorn:set(s.vorn)
      s.vorher, s.bild = s.bild, n
      local t = c.bodyTransform
      s.seite:set(t.side)
      s.vorn:set(t.look)
      t:transformPointTo(s.ort, c.aabbCenter)
    end
    local i = k - 1
    local m, a, b = tempoWerte['gMitte' .. i], tempoWerte['gSeite' .. i], tempoWerte['gVorn' .. i]
    local f, da, db = tempoWerte['gFahrt' .. i], tempoWerte['gDreh' .. i], tempoWerte['gRoll' .. i]
    local g = c.aabbSize
    inAnsicht(m, tmp:set(s.ort):addScaled(c.up, 0.19):sub(ort))
    inAnsicht(a, s.seite)
    inAnsicht(b, s.vorn)
    local rand = nr == eigener and 0.32 or 0.16 -- Spoiler und Spiegel ragen aus dem Kasten
    m.w, a.w, b.w = g.x / 2 + rand, g.y / 2 + 0.15, g.z / 2 + rand
    f.w = nr == eigener and 2 or 1
    if foto then
      inAnsicht(f, tmp:set(c.velocity):scale(1 / 60))
      da:set(0, 0, 0) db:set(0, 0, 0)
    elseif frisch or s.vorher ~= n - 1 or s.altOrt:distanceSquared(s.ort) > 60 then
      f.x, f.y, f.z = 0, 0, 0
      da:set(0, 0, 0) db:set(0, 0, 0)
    else
      inAnsicht(f, tmp:set(s.ort):sub(s.altOrt))
      inAnsicht(da, tmp:set(s.seite):sub(s.altSeite))
      inAnsicht(db, tmp:set(s.vorn):sub(s.altVorn))
    end
    weitester = math.max(weitester, nah[k].weit + 12)
  end
  tempoWerte.gZahl, tempoWerte.gWeit = zahl, weitester
  local drin = Sim.isFocusedOnInterior
  tempoWerte.gEigen = drin and 0 or 0.35
  -- Ältere Patches malen den Rückspiegel vorher ins Bild
  if Sim.isVirtualMirrorActive and not ac.overrideVirtualMirrorShader then tempoWerte.gRueck:set(0.3, 0.24) else tempoWerte.gRueck:set(0, 0) end
end

local function bewegung(p, g)
  local n = Sim.frame
  achsen(p)
  local ty = math.tan(p.cameraVerticalFOVRad / 2)
  linse:set(ty * g.x / g.y, ty, p.cameraNearPlane, p.cameraFarPlane)

  local dt = p.dt
  local steht = Sim.isPaused or dt <= 0
  local frisch = not kennt or n - letztesBild > 2 or n < letztesBild or altOrt:distanceSquared(ort) > 100 or altVorn:dot(vorn) < 0.8
  if frisch then altRechts:set(rechts) altOben:set(oben) altVorn:set(vorn) altOrt:set(ort) end
  local auto = Sim.focusedCar >= 0 and ac.getCar(Sim.focusedCar) or nil
  local foto = steht and auto and auto.speedKmh > 8
  local dauer = L.KAM_WISCH / 48 -- so lange ist der Verschluss offen
  if foto then
    -- Pause: das Bild wird zum Mitzieher, die Kamera fährt in Gedanken mit
    fahrt:set(auto.velocity):scale(1 / 60)
    altRechts:set(rechts) altOben:set(oben) altVorn:set(vorn)
    tempoWerte.gVerschluss = dauer * 60
  else
    fahrt:set(ort):sub(altOrt)
    if not steht then dtRuhig = lag(dtRuhig, math.clamp(dt, 1 / 400, 0.1), 0.8, dt) end
    tempoWerte.gVerschluss = steht and 0 or math.min(4, dauer / dtRuhig)
  end
  zeile(alt1, altRechts, fahrt)
  zeile(alt2, altOben, fahrt)
  zeile(alt3, altVorn, fahrt)
  wagen(n, frisch, foto)

  welt1:set(rechts.x, oben.x, vorn.x, ort.x)
  welt2:set(rechts.z, oben.z, vorn.z, ort.z)
  nassWerte.gWeltX:set(rechts.x, oben.x, vorn.x)
  nassWerte.gWeltZ:set(rechts.z, oben.z, vorn.z)
  -- Steigung und Neigung der Straße unter dem Auto
  tmp:set(0, 1, 0)
  if auto and auto.groundNormal and auto.groundNormal.y > 0.8 then tmp:set(auto.groundNormal) end
  if frisch then bodenOben:set(tmp) else bodenOben:setLerp(bodenOben, tmp, 1 - 0.9 ^ (math.max(dt, 0) * 60)):normalize() end
  inAnsicht(nassWerte.gOben, bodenOben)

  altRechts:set(rechts) altOben:set(oben) altVorn:set(vorn) altOrt:set(ort)
  letztesBild, kennt = n, true
  return auto, frisch
end

---------------------------------------------------------------- Belichtung

local gemessen, messFrei, messUhr = nil, true, 0
local altMult = nil

local function belichten(s, dt, sprung)
  messUhr = messUhr + 1
  if messFrei and (messUhr >= 3 or not gemessen) then
    if not mal(s.messen) then return false end
    messUhr, messFrei = 0, false
    s.messen.ziel:accessData(function(fehler, d)
      messFrei = true
      if fehler or not d then return end
      local a, b = 0, 0
      for y = 0, 3 do
        for x = 0, 3 do a, b = a + d:floatValue(x, y), b + d:floatValue(x + 4, y) end
      end
      d:dispose()
      local m = b > 1e-4 and math.exp(a / b) or nil
      if m and math.isfinite(m) then gemessen = math.max(m, 1e-5) end
    end)
  end
  if not gemessen then return false end

  -- Nachts bleibt das Bild dunkel, eine echte Kamera macht aus Nacht keinen Tag
  local mult = math.max(BrightnessMultApplied or 1, 1e-3)
  local szene = gemessen / (0.45 * mult)
  local grund = 0.095 * math.min(1, szene) ^ 0.3
  local ziel = math.clamp(grund / gemessen, 0.02, 400) * 2 ^ L.KAM_EV
  if altMult and altMult ~= mult then belichtung = belichtung * altMult / mult end
  altMult = mult
  if sprung or not math.isfinite(belichtung) then
    belichtung = ziel
  else
    local t = ziel > belichtung and 0.9 or 0.35
    belichtung = belichtung * (ziel / belichtung) ^ (1 - math.exp(-math.max(dt, 0) / t))
  end
  if ac.setAutoExposure then ac.setAutoExposure(belichtung ^ (1 / 2.2)) end
  return true
end

---------------------------------------------------------------- Nässe, Regen, Sonne

local nass, regen, zeit, lauf = 0, 0, 0, 0
local regenfx = ac.isModuleActive and ac.CSPModuleID and ac.CSPModuleID.RainFX
do
  local ok, da = pcall(function() return regenfx and ac.isModuleActive(regenfx) end)
  regenfx = ok and da or false -- der Kaufpatch macht Regen und Pfützen selbst, und besser
end

local function wetter(dt, auto, sprung)
  local c = CurrentConditions
  local r = (regenfx or L.KAM_NASS < 1) and 0 or sat((math.max(c.rain or 0, 0) * 9) ^ 0.7)
  local ist = Sim.weatherConditions and Sim.weatherConditions.rainWetness or 0
  local soll = L.KAM_NASS >= 2 and 0.8 or 0
  if L.KAM_NASS >= 1 and not regenfx then soll = math.max(soll, r > 0.02 and 0.35 + 0.65 * r or 0, math.min(1, ist * 2)) end
  if sprung or zeit == 0 then nass, regen = soll, r end
  nass = soll > nass and math.min(soll, nass + dt / 25) or math.max(soll, nass - dt / 150)
  regen = lag(regen, r, 0.98, dt)
  if L.KAM_NASS < 1 then nass, regen = 0, 0 end
  zeit = (zeit + dt) % 3600
  local v = auto and auto.speedKmh / 3.6 or 0
  lauf = (lauf + dt * (0.02 - math.min(v, 60) * 0.0022)) % 1000

  nassWerte.gNass:set(sat(nass * 1.25), lerp(0.74, 0.5, nass), 0.4 + regen, 0)
  nassWerte.gZeit = zeit
  bildWerte.gZeit, bildWerte.gLauf = zeit, lauf
  bildWerte.gRegen:set(regen * 0.75, regen, regen * regen * 0.0035)
  bildWerte.gWind = lerp(0.05, 0.35, sat(v / 60))
end

local sonne = vec3()
local function strahlen(s)
  if not s.strahl1 or not SunDir or SunDir.y < -0.02 then return false end
  ac.fixHeadingSelf(sonne:set(SunDir))
  local z = vorn:dot(sonne)
  if z < 0.2 then return false end
  local x, y = 0.5 + 0.5 * rechts:dot(sonne) / (z * linse.x), 0.5 - 0.5 * oben:dot(sonne) / (z * linse.y)
  local weg = math.max(math.abs(x - 0.5), math.abs(y - 0.5)) - 0.5
  local k = sat(1 - weg / 0.35) * CurrentConditions.clear * (1 - (NightK or 0))
  if k < 0.02 then return false end
  local a, b = s.strahl1.p.values, s.strahl2.p.values
  a.gSonne:set(x, y, 0.92)
  b.gSonne:set(x, y, 0.92 / 12)
  a.gSeiten, a.gGrenze = tempoWerte.gSeiten, 3 / belichtung
  if not (mal(s.strahl1) and mal(s.strahl2)) then return false end
  local tief = 1 - sat(SunDir.y / 0.5)
  bildWerte.gSonnenfarbe:set(1, lerp(0.95, 0.78, tief), lerp(0.88, 0.55, tief)):scale(k * lerp(0.2, 0.5, tief) * lerp(0.6, 1, L.KAM_KRAFT))
  return true
end

---------------------------------------------------------------- Ablauf

local ende, steht, bilder = nil, false, 0
local spiegel = {
  shader = FX, defines = {SPIEGEL = 1}, cacheKey = 0,
  values = filmWerte,
}

local function freigabe(da)
  if da == steht then return end
  steht = da
  if not da then
    ac.store('linkespur.kamera', 0)
    if ac.overrideVirtualMirrorShader then pcall(ac.overrideVirtualMirrorShader, nil) end
    kennt = false
  end
end

local function aus(grund)
  if ende then return end
  ende = tostring(grund)
  ac.log('Linke Spur: Kamera aus: ' .. ende)
  merke('fehler ' .. ende:gsub('%s+', ' '):sub(1, 300))
  pcall(freigabe, false)
end

-- Kontrolle: dasselbe Bild noch einmal winzig. Bleibt es schwarz oder weiß,
-- obwohl die Szene Licht hat, macht das Spiel sein Bild lieber selbst.
local blind = 0
local function kontrolle(s, f)
  if s.schaut or bilder % 90 ~= 45 then return end
  s.probe = s.probe or leinwand(8, 4, render.TextureFormat.R8G8B8A8.UNorm)
  if s.probe:updateWithShader({async = true, shader = FX, defines = f.defines, textures = f.textures, values = f.values}) == false then return end
  s.schaut = true
  s.probe:accessData(function(fehler, d)
    s.schaut = false
    if fehler or not d then return end
    local summe = 0
    for y = 0, 3 do
      for x = 0, 7 do
        local c = d:color(x, y)
        summe = summe + c.r + c.g + c.b
      end
    end
    d:dispose()
    local m = summe / 96
    blind = steht and gemessen and gemessen > 2e-4 and (m < 0.003 or m > 0.985) and blind + 1 or 0
    if blind >= 4 then aus(m < 0.5 and 'das Bild blieb schwarz' or 'das Bild blieb weiß') end
  end)
end

local kenntHDR = pcall(function() return Sim.isHDR end) -- gibt es erst seit 0.3
local function geht()
  return L.KAM_AN > 0 and UseGammaFix and not Sim.isVRConnected and not Sim.isTripleMode and not Sim.isTripleFSRActive and not Sim.isPreviewsGenerationMode
    and not (kenntHDR and Sim.isHDR)
end

-- Schärfentiefe im Fotomodus übernimmt das Standardwetter
local function unscharf(p) return p.dofActive and p.dofQuality >= 4 end

local function zeichne(p, g)
  if not satz or satz.groesse.x ~= g.x or satz.groesse.y ~= g.y then
    if g.x < 320 or g.y < 200 then return false end
    satz = baue(g)
    gelesen, warte = nil, 0
  end
  local s, dt = satz, math.max(p.dt, 0)
  if bilder == 0 then merke('probe ' .. versuch + 1) end
  look()
  wurf = Sim.isPaused and wurf or (Sim.frame * 5.588238) % 64
  bildWerte.gWurf, nassWerte.gWurf = wurf, wurf
  local basis = 0.45 / GammaFixBrightnessOffset
  filmWerte.gBasis, bildWerte.gBasis = basis, basis
  s.klein[1].p.values.gBasis = basis

  local auto, sprung = bewegung(p, g)
  sprung = sprung or (RecentlyJumped or 0) > 0
  local gut = mal(s.tempo)
  if s.kachel then gut = mal(s.kachel) and mal(s.nachbar) and gut end
  for _, d in ipairs(s.klein) do
    d.p.values.gZahm = belichtung * 0.25
    gut = mal(d) and gut
  end
  s.licht[1].p.values.gKnie = belichtung * 0.9
  for _, d in ipairs(s.licht) do gut = mal(d) and gut end
  for _, d in ipairs(s.gross) do gut = mal(d) and gut end
  wetter(dt, auto, sprung)
  local istNass = s.nass and nass > 0.01
  if istNass then istNass = mal(s.nass) end
  gut = belichten(s, dt, sprung) and gut
  if not gut then return false end

  filmWerte.gLicht, bildWerte.gLicht = belichtung, belichtung
  local k = L.KAM_KRAFT
  bildWerte.gSchein:set(lerp(0.12, 0.3, k), lerp(0, 0.34, k), lerp(0.03, 0.08, k))
  local tropft = regen > 0.02 and s.luft ~= nil
  if tropft then
    s.luft.p.values.gZahm = belichtung * 0.4
    tropft = mal(s.luft)
  end
  local f = s.fassung(istNass, tropft, strahlen(s))
  f.values = bildWerte
  if render.fullscreenPass(f) == false then return false end

  if ac.overrideVirtualMirrorShader and Sim.isVirtualMirrorActive then ac.overrideVirtualMirrorShader(spiegel) end
  bilder = bilder + 1
  kontrolle(s, f)
  ac.store('linkespur.kamera', bilder)
  if tropft then ac.store('linkespur.regen', Sim.frame) end -- dann lässt der Regen vom Server die Finger davon
  if bilder == 60 then merke('ok') end
  return true
end

local function versuche(p, g)
  lies(math.max(p.dt, 0.005))
  local da = geht() and not unscharf(p) and zeichne(p, g) or false
  freigabe(da)
  return da
end

-- Das Standardwetter meldet seine Nachbearbeitung gleich an. Die Kamera stellt sich davor.
local anmelden = ac.onPostProcessing
ac.onPostProcessing = function(normal)
  ac.onPostProcessing = anmelden
  return anmelden(function(p, belichtet, haupt, neu, g)
    if haupt and not ende then
      local ok, da = pcall(versuche, p, g)
      if ok and da then return true end
      if not ok then aus(da) end
    end
    return normal(p, belichtet, haupt, neu, g)
  end)
end
ac.log('Linke Spur: Kamera geladen')
