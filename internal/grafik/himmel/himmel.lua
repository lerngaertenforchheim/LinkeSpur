--[[
  Linke Spur: ein Himmel mit echten Volumen-Wolken für das Standardwetter von CSP.

  Der Launcher kopiert das Standardwetter und hängt diese Datei ein. Alles
  andere (Licht, Nebel, Regen, Sterne) macht weiter das Standardwetter.
  Geht hier etwas schief, kommen dessen normale Wolken zurück.
]]

if not (ScriptSettings and RenderSkySubscribe and UpdateClouds and UpdateCloudLayers and ApplyLight and ApplyThunder
  and ApplyFakeExposure and CurrentConditions and ac.weatherClouds) then
  ac.log('Linke Spur: dieses Standardwetter kenne ich nicht, normale Wolken bleiben')
  return
end

-- Was der Launcher je nach Stufe einstellt
local W = {groesse = 1024, schritte = 112, licht = 5, dauer = 2.6, fein = true, schatten = false}
do
  local ok, w = pcall(require, 'linkespur/werte')
  if ok and type(w) == 'table' then for k, v in pairs(w) do W[k] = v end end
end

-- Merkzettel: Stürzt das Spiel zweimal ab, bevor der Himmel steht, bleibt er aus.
local MERK = ac.getFolder(ac.FolderID.ExtCfgState) .. '/linkespur_himmel.txt'
local function merke(t) pcall(io.save, MERK, t) end
local versuch
do
  local ok, t = pcall(io.load, MERK, '')
  versuch = ok and tonumber(tostring(t or ''):match('^probe (%d+)')) or 0
  if versuch >= 2 then
    ac.log('Linke Spur: Himmel zweimal nicht hochgekommen, normale Wolken bleiben')
    return
  end
end

local FX, RAUSCHEN = 'linkespur/wolken.fx', 'linkespur/rauschen3D.dds'
local N = W.groesse
local lerp, sat, inv = math.lerp, math.saturateN, math.lerpInvSat

---------------------------------------------------------------- Werte

-- Rechnet aus dem Wetter alles aus, was die Wolken brauchen. Nur diese Funktion
-- bestimmt, wie der Himmel aussieht.
local z = {sonne = vec3(), mond = vec3(), sonnenfarbe = rgb(), mondfarbe = rgb(), oben = rgb(), stadt = rgb(), dunst = vec4()}
local licht, lichtOben, himmelOben, boden = rgb(), rgb(), rgb(), rgb()

local function lies()
  local c = CurrentConditions
  z.klar, z.wolken, z.dichte, z.regen, z.donner = c.clear, c.clouds, c.cloudsDensity, c.rain, c.thunder
  z.nebel, z.nacht, z.feuchte = FinalFog, NightK, Sim.weatherConditions.humidity
  z.sonne:set(SunDir)
  z.mond:set(MoonDir)
  ac.getSkyAbsorptionTo(z.sonnenfarbe, z.sonne)
  ac.getSkyAbsorptionTo(z.mondfarbe, z.mond)
  ac.calculateSkyColorTo(z.oben, vec3.tmp and vec3.tmp():set(0, 1, 0) or vec3(0, 1, 0), false, false, false)
  z.sonnenfarbe:mul(c.tint):scale(SunIntensity * (1 - (EclipseFullK or 0)))
  z.mondfarbe:mul(MoonColor):scale(MoonLightMult * ac.getMoonFraction() * (LightPollutionSkyFeaturesMult or 1))
  if LightPollutionColor then z.stadt:set(LightPollutionColor) end
end

local function werte(z, k)
  -- Wie viel vom Himmel zu ist. Bei Regen reißt die Decke nicht ganz auf.
  local menge = math.max(z.wolken, math.min(1, z.regen * 60) * 0.82, z.donner * 1.2)
  -- Ein paar helle Lücken bleiben, nur im Gewitter ist fast alles zu
  local p = 1 - lerp(0.02, lerp(0.94, 0.995, sat(z.donner * 1.6)), menge ^ 0.8)
  k.gSchwelle = p < 1 / 3 and math.sqrt(0.48 * p) or p < 2 / 3 and (0.24 * p + 0.08) / 0.4 or 1 - math.sqrt(0.48 * (1 - p))
  local flach = sat((menge - 0.62) / 0.35)
  local regnet = math.min(1, z.regen * 60)
  k.gFlach = flach

  local unten = lerp(1150, 900, flach) - 250 * regnet
  local oben = unten + lerp(1700, 1300, flach) + z.donner * 3500
  -- Sichtweite wie im Nebel des Standardwetters, oben ist die Luft klarer
  local luft = math.max(11000, 57e3 * (1 - z.feuchte * 0.6) * lerp(1, 0.1, lerp((1 - z.klar) * 0.5, 1, z.nebel)))
  k.gHoehen:set(unten, oben, 2, luft)
  k.gKorn = lerp(4600, 7000, flach)
  k.gFuell = lerp(0.52, 0.08, flach)
  k.gKante = lerp(4, 1.5, flach)
  k.gFlanke = 3.4
  k.gRand = 0.16
  k.gBauch = lerp(0.07, 0.1, flach)
  k.gZahn = 0.42
  k.gDichte = 0.04 + 0.02 * z.donner
  k.gDecke = lerp(4.5, 7, math.max(regnet, z.donner))
  k.gHof = 0.9 * flach * (1 - z.nacht)
  k.gSchleier = lerp(0.2, 0.42, sat(z.wolken * 2)) * (1 - flach) * sat(z.klar * 1.5)

  -- Sonne: rötet sich selbst, tiefe Wolken verlieren sie vor den hohen Schleiern
  local k2 = z.klar * z.klar
  local tief, hoch = inv(z.sonne.y, -0.035, 0.012), inv(z.sonne.y, -0.085, -0.02)
  licht:set(z.sonnenfarbe):scale(0.65 * k2 * tief * tief)
  licht.g, licht.b = licht.g * lerp(0.55, 1, tief), licht.b * lerp(0.4, 1, tief)
  lichtOben:set(z.sonnenfarbe):scale(0.65 * k2 * hoch * hoch)
  lichtOben.g, lichtOben.b = lichtOben.g * lerp(0.6, 1, hoch), lichtOben.b * lerp(0.5, 1, hoch)
  local mond = licht.r < 1e-4 and inv(z.nacht, 0.7, 0.95) * inv(z.mond.y, 0, 0.12) * z.klar or 0
  k.gSonne:set(mond > 0 and z.mond or z.sonne)
  if mond > 0 then
    licht:set(z.mondfarbe):scale(mond * 0.5)
    lichtOben:set(licht)
  end
  k.gSonnenfarbe:set(licht)
  k.gSonneOben:set(lichtOben)

  -- Himmelslicht von oben, etwas entsättigt: es kommt auch von anderen Wolken
  local h = z.oben:luminance()
  himmelOben:set(h, h, h):setLerp(himmelOben, z.oben, 0.55):scale(1.6 * (1 - 0.3 * regnet) * (1 - 0.5 * z.donner))
  z.dunst:set(himmelOben.r * 0.36, himmelOben.g * 0.36, himmelOben.b * 0.36, flach)
  if mond > 0 then himmelOben:addScaled(licht, 0.05) end
  boden:set(licht):scale(math.max(0, k.gSonne.y) * (1 - 0.6 * menge) * 2):add(z.oben):scale(0.19)
  boden:addScaled(z.stadt, 1.3)
  k.gBoden:set(boden)
  k.gHimmelOben:set(himmelOben)
  z.mondlicht = mond
end

-- Nebel und Regen ziehen auch vor die Wolken, am Horizont zuerst
local function nebel(z, v)
  local h = math.min(1, 1.5 * z.nebel / (0.5 + z.nebel))
  local x = 0.12 * h ^ 4
  v:set(x, (1 - x) * h * 0.8, lerp(12, 7, h))
end

---------------------------------------------------------------- Zustand

local function leinwand(groesse, format)
  return ui.ExtraCanvas(groesse, 1, render.AntialiasingMode.None, format)
end

local ende            -- Fehler: aus bis zum nächsten Start
local an = false      -- der eigene Himmel ist zu sehen
local blende = 1      -- Übergang vom alten zum neuen Bild
local deckung = 0     -- Einblenden am Anfang
local lauf = 0        -- Frames, die der eigene Himmel schon steht
local fertig = 0      -- fertige Kuppelbilder
local zeile, guthaben = -1, 0
local wind, windOben = vec2(math.random() * 60e3, math.random() * 60e3), vec2(math.random() * 90e3, math.random() * 90e3)
local windRichtung, bodenhoehe = vec3(), nil
local uhr, geladen, versuche = 0, false, 0
local A, B, C
local sonneJetzt = vec3()

local function neueWerte()
  return {
    gGroesse = N, gSonne = vec3(0, 1, 0), gSonnenfarbe = rgb(), gSonneOben = rgb(), gHimmelOben = rgb(), gBoden = rgb(),
    gHoehen = vec4(1150, 2850, 2, 38e3), gVersatz = vec4(), gWind = vec2(0.8, 0.6),
    gSchwelle = 0, gFlanke = 1, gFlach = 0, gZahn = 0, gKorn = 4600, gFuell = 0, gKante = 1, gDichte = 0.04, gDecke = 0, gHof = 0, gRand = 0, gBauch = 0,
    gZeit = 0, gSchleier = 0,
  }
end

local kuppel = {
  p1 = vec2(0, 0), p2 = vec2(N, 0), async = true, shader = FX,
  defines = {KUPPEL = 1, SCHRITTE = W.schritte, LICHT = W.licht},
  textures = {txRauschen = RAUSCHEN},
  values = neueWerte(),
}
local k = kuppel.values

local function auftragParams(fein)
  return {
    blendMode = render.BlendMode.BlendPremultiplied, depthMode = render.DepthMode.ReadOnly, depth = 1e4, async = true,
    shader = FX, defines = {AUFTRAG = 1, FEIN = fein},
    textures = {txKuppelA = false, txKuppelB = false, txRauschen = RAUSCHEN},
    values = {
      gFahrtA = vec3(), gFahrtB = vec3(), gBlitz = rgb(), gBlitzOrt = vec3(0, 1, 0), gSonne = vec3(0, 1, 0), gSonnenhof = rgb(),
      gNebel = vec3(), gDunst = vec4(), gHoehen = vec4(), gVersatz = vec4(), gMitte = 1700, gBlende = 1, gDeckung = 0,
    },
  }
end
local haupt, neben = auftragParams(W.fein and true or false), auftragParams(false)
neben.values = haupt.values
local v = haupt.values

local sonde, sondeBild = nil, {
  async = true, shader = FX, defines = {SONDE = 1}, textures = {txKuppelB = false, txRauschen = RAUSCHEN},
  values = {gFahrtB = v.gFahrtB, gSonne = v.gSonne, gHoehen = v.gHoehen, gMitte = 1700},
}
local sondeFrei, sondeUhr = true, 0
local gemessen, bedeckt = 0, 0 -- wie weit eine Wolke vor der Sonne steht

---------------------------------------------------------------- Normale Wolken

local weg = {}
local function normaleWeg()
  local c = ac.weatherClouds
  for _ = 1, 5000 do
    if #c == 0 then break end
    weg[#weg + 1] = c:pop()
  end
  ac.invalidateCloudMaps()
end

local function normaleZurueck()
  local c = ac.weatherClouds
  for i = #weg, 1, -1 do c:push(weg[i]) end
  table.clear(weg)
end

local abmelden, nachtAus = {}, nil
local function schluss(grund)
  if ende then return end
  ende = tostring(grund)
  ac.log('Linke Spur: Himmel aus: ' .. ende)
  merke('fehler ' .. ende:gsub('%s+', ' '):sub(1, 300))
  if an then an = false normaleZurueck() end
  for _, f in ipairs(abmelden) do pcall(f) end
  bedeckt = 0
  if nachtAus then pcall(nachtAus) end
end

-- Eigene Fehler dürfen das Wetter nie anhalten
local function sicher(f)
  return function(...)
    if ende then return end
    local ok, e = pcall(f, ...)
    if not ok then schluss(e) end
  end
end

local altWolken, altSchichten, altLicht, altDonner, altBelichtung = UpdateClouds, UpdateCloudLayers, ApplyLight, ApplyThunder, ApplyFakeExposure

function UpdateClouds(dt)
  if not an then return altWolken(dt) end
  ac.invalidateCloudMaps()
end

function UpdateCloudLayers(dt)
  if not an then return altSchichten(dt) end
  local c = CurrentConditions.clouds
  CurrentConditions.clouds = 0 -- so meldet sich die normale obere Schicht selbst ab
  altSchichten(dt)
  CurrentConditions.clouds = c
end

---------------------------------------------------------------- Schatten und Licht

-- Schatten auf der Landschaft. Ob CSP 1 oder 0 für Schatten nimmt, zeigt der
-- Vergleich mit der eigenen Messung. Passt beides nicht, wird nur das
-- Sonnenlicht gedimmt, wenn eine Wolke davor steht.
local schatten = W.schatten and 'probe' or 'aus'
local schattenBild = {
  blendMode = render.BlendMode.Opaque, depthMode = render.DepthMode.Off, async = true, shader = FX,
  defines = {SCHATTEN = 1}, textures = {txRauschen = RAUSCHEN},
  values = {gHoehen = vec4(), gVersatz = vec4(), gUmkehr = 0, gStaerke = 0.94},
}
for _, n in ipairs({'gSchwelle', 'gFlanke', 'gFlach', 'gZahn', 'gKorn', 'gFuell', 'gKante', 'gDichte', 'gZeit', 'gRand', 'gBauch'}) do schattenBild.values[n] = 0 end
local dafuer, dagegen, gedreht = 0, 0, false

local function schattenPruefen()
  if schatten ~= 'probe' or not an or deckung < 1 or SunDir.y < 0.1 or CurrentConditions.clear < 0.5 then return end
  local soll = 1 - gemessen
  if soll > 0.2 and soll < 0.8 then return end
  local ist = ac.getCloudsShadow()
  if math.abs(ist - soll) < 0.35 then dafuer = dafuer + 1 elseif math.abs(ist - soll) > 0.65 then dagegen = dagegen + 1 end
  if dagegen >= 8 and dagegen > dafuer * 2 then
    if gedreht then
      schatten = 'aus'
    else
      gedreht, dafuer, dagegen = true, 0, 0
      schattenBild.values.gUmkehr = 1
    end
  elseif dafuer >= 40 and dafuer > dagegen * 4 then
    schatten = 'ja'
  end
end

if schatten ~= 'aus' then
  local alt = ac.enableRenderCallback
  ac.enableRenderCallback = function(himmel, wolken, strecke, _, ...)
    return alt(himmel, wolken, strecke, schatten ~= 'aus' and render.PassID.Main or 0, ...)
  end
  script.renderCloudShadows = sicher(function()
    if not an or schatten == 'aus' then return end
    render.fullscreenPass(schattenBild)
  end)
end

local lichtJetzt = rgb()
function ApplyLight()
  altLicht()
  if ende or not an or bedeckt < 0.004 or schatten == 'ja' or SpaceLook > 0 then return end
  local s = 1 - bedeckt * 0.92
  lichtJetzt:set(CloudsLightColor):scale(s)
  ac.setLightColor(lichtJetzt)
  ac.setSpecularColor(lichtJetzt)
  ac.setSunSpecularMultiplier(CurrentConditions.clear ^ 2 * s * s)
  if GodraysColor and not SunRaysCustom then ac.setGodraysCustomColor(GodraysColor:scale(s * s)) end
end

-- Blitze leuchten in den Wolken
local blitzt, blitzOrt = false, vec3(0, 1, 0)
if AddVisualLightning then
  local alt = AddVisualLightning
  function AddVisualLightning(richtung)
    blitzOrt:set(richtung)
    return alt(richtung)
  end
end
function ApplyThunder(dt)
  blitzOrt:set(0, 0, 0)
  local r = altDonner(dt)
  if r then
    blitzt = not blitzt
    if blitzt then
      if blitzOrt:lengthSquared() < 0.1 then blitzOrt:set(math.random() - 0.5, 0.3, math.random() - 0.5):normalize() end
      ac.fixHeadingSelf(blitzOrt)
      v.gBlitzOrt:set(blitzOrt)
      v.gBlitz:set(0.75, 0.8, 1):scale((0.6 + math.random()) * math.max(0.0035, z.oben and z.oben:luminance() * 1.6 or 0))
    else
      v.gBlitz:set(0, 0, 0)
    end
  end
  return r
end

-- Mondnächte: das Standardwetter lässt den Himmel schwarz, echt ist er tiefblau
local nachtblau = ac.SkyExtraGradient()
nachtblau.isAdditive, nachtblau.isIncludedInCalculate = true, false
nachtblau.direction = vec3(0, -1, 0)
nachtblau.sizeFull, nachtblau.sizeStart, nachtblau.exponent = 0, 2.2, 0.5
local nachtDa = false
local function nachthimmel()
  local m = an and z.mondlicht or 0
  if m > 0 then nachtblau.color:set(0.25, 0.55, 1.15):scale(z.mondfarbe.g * m * 0.028 * deckung) end
  if (m > 0) == nachtDa then return end
  nachtDa = m > 0
  if nachtDa then ac.skyExtraGradients:push(nachtblau) else ac.skyExtraGradients:erase(nachtblau) end
end

function nachtAus()
  if nachtDa then nachtDa = false ac.skyExtraGradients:erase(nachtblau) end
end

---------------------------------------------------------------- Ablauf

local ort = vec3()

-- Hält fest, wo Kamera, Wind und Sonne beim Start eines Bildes sind
local function schnappschuss(l)
  lies()
  werte(z, k)
  ac.fixHeadingSelf(k.gSonne)
  if not bodenhoehe then bodenhoehe = math.isfinite(GroundYAveraged) and GroundYAveraged or ort.y - 1 end
  k.gHoehen.z = math.clamp(ort.y - bodenhoehe, -300, k.gHoehen.x - 350)
  k.gVersatz:set(ort.x - wind.x, ort.z - wind.y, ort.x * 0.2 - windOben.x, ort.z * 0.2 - windOben.y)
  k.gWind:set(windRichtung.x, windRichtung.z)
  if k.gWind:lengthSquared() < 0.01 then k.gWind:set(1, 0) else k.gWind:normalize() end
  k.gZeit = uhr % 4000
  l.ort:set(ort)
  l.wind:set(wind)
  l.sonne:set(SunDir)
  l.mitte = lerp(k.gHoehen.x, k.gHoehen.y, 0.3) - k.gHoehen.z
  l.hoehen:set(k.gHoehen)
  l.dunst:set(z.dunst)
  l.wolken, l.klar, l.regen, l.nebel = z.wolken, z.klar, z.regen, z.nebel
end

local function neu()
  return {bild = leinwand(vec2(N, N), render.TextureFormat.R16G16B16A16.Float), ort = vec3(), wind = vec2(), sonne = vec3(0, 1, 0), hoehen = vec4(), dunst = vec4(), mitte = 1700,
    wolken = 0, klar = 0, regen = 0, nebel = 0}
end

-- Springt Uhrzeit, Wetter oder Kamera, muss der Himmel schnell nachkommen
local function eilig(l)
  local c = CurrentConditions
  return fertig < 2 or math.dot(l.sonne, SunDir) < 0.99988 or math.abs(l.wolken - c.clouds) > 0.07 or math.abs(l.klar - c.clear) > 0.07
    or math.abs(l.regen - c.rain) > 0.05 or math.abs(l.nebel - FinalFog) > 0.07 or l.ort:distanceSquared(ort) > 9e6
end

local function fahrt(ziel, l)
  ziel:set(ort.x - l.ort.x - (wind.x - l.wind.x), 0, ort.z - l.ort.z - (wind.y - l.wind.y))
end

local function sondieren(dt)
  sondeUhr = sondeUhr + dt
  if not sondeFrei or sondeUhr < (geladen and 0.35 or 0.1) then return end
  sonde = sonde or leinwand(vec2(4, 4), render.TextureFormat.R8G8B8A8.UNorm)
  sondeBild.textures.txKuppelB = B.bild
  if not sonde:updateWithShader(sondeBild) then return end
  sondeUhr, sondeFrei = 0, false
  sonde:accessData(function(fehler, daten)
    sondeFrei = true
    if fehler or not daten then return end
    local f = daten:color(1, 1)
    if f.g > 0.02 and not geladen then geladen, zeile = true, -1 end
    gemessen = fertig > 0 and sat(f.r) or 0
    daten:dispose()
    schattenPruefen()
  end)
end

local function takt(dt)
  uhr = uhr + math.min(dt, 0.1)
  ort:set(Sim.cameraPosition)
  if not UseGammaFix then
    if an then an = false deckung = 0 normaleZurueck() end
    return
  end
  if uhr < 0.15 then return end
  if not C then
    merke('probe ' .. versuch + 1)
    B, C = neu(), neu()
    v.gDeckung = 0
  end

  -- Wind: oben schneller als am Boden, bei Zeitraffer mit
  windRichtung:set(CurrentConditions.windDir.x, 0, CurrentConditions.windDir.y)
  ac.fixHeadingSelf(windRichtung)
  local s = (CurrentConditions.windSpeed * 2.5 + 5) * CloudsDT
  wind:add(vec2.tmp():set(windRichtung.x, windRichtung.z):scale(s))
  windOben:add(vec2.tmp():set(windRichtung.x, windRichtung.z):scale(s * 1.7))

  -- Ein Stück der Kuppel rechnen. Bis das Rauschen geladen ist, zählt nichts.
  local eile = eilig(B)
  local ruhig = blende < 1 and not eile
  if zeile < 0 and not ruhig then
    schnappschuss(C)
    zeile, guthaben = 0, 0
  end
  if zeile >= 0 then
    local dauer = eile and 0.45 or W.dauer
    guthaben = math.min(guthaben + N * math.min(dt, 0.05) / dauer, N / 8)
    local n = math.min(math.floor(guthaben), N - zeile)
    if n > 0 then
      kuppel.p1:set(0, zeile)
      kuppel.p2:set(N, zeile + n)
      if C.bild:updateWithShader(kuppel) then
        guthaben = guthaben - n
        zeile = zeile + n
      end
      if zeile >= N then
        zeile = -1
        A, B, C = B, C, A or neu()
        fertig = geladen and fertig + 1 or 0
        versuche = versuche + 1
        if versuche > 12 then geladen = true end -- falls das Auslesen nicht geht
        blende = an and 0 or 1
        ac.invalidateCloudReflections()
      end
    end
  end

  sondieren(dt)
  bedeckt = math.applyLag(bedeckt, an and gemessen or 0, 0.985, dt)
  if fertig == 0 then return end

  -- Werte für den Auftrag in diesem Bild
  if blende < 1 then blende = math.min(1, blende + dt / (eile and 0.4 or W.dauer * 0.6)) end
  local a = A or B
  v.gBlende = math.smoothstep(blende)
  fahrt(v.gFahrtA, a)
  fahrt(v.gFahrtB, B)
  v.gMitte = B.mitte
  v.gHoehen:set(B.hoehen)
  v.gDunst:set(a.dunst):setLerp(v.gDunst, B.dunst, v.gBlende)
  v.gVersatz:set(ort.x - wind.x, ort.z - wind.y, 0, 0)
  haupt.textures.txKuppelA, haupt.textures.txKuppelB = a.bild, B.bild
  neben.textures.txKuppelA, neben.textures.txKuppelB = a.bild, B.bild
  local h = SunDir.y > -0.05 and SunDir or MoonDir
  sonneJetzt:set(h.x, math.max(h.y, 0), h.z)
  ac.calculateSkyColorTo(v.gSonnenhof, sonneJetzt, false, false, false)
  ac.fixHeadingSelf(sonneJetzt:set(h))
  v.gSonne:set(sonneJetzt)
  z.nebel = FinalFog
  nebel(z, v.gNebel)
  deckung = an and math.min(1, deckung + dt / 0.7) or 0
  v.gDeckung = deckung * (1 - SpaceLook)
  nachthimmel()

  local w = schattenBild.values
  for n in pairs(w) do if k[n] and type(w[n]) == 'number' then w[n] = k[n] end end
  w.gHoehen:set(k.gHoehen)
  w.gVersatz:set(v.gVersatz)

  if an then
    lauf = lauf + 1
    if lauf == 60 then merke('ok') end
  end
end

local dran = false
local function auftrag(pass)
  if fertig == 0 or not UseGammaFix or SpaceLook >= 1 then return end
  local da = render.fullscreenPass(pass == render.PassID.Main and haupt or neben)
  -- Erst wenn beide Fassungen gezeichnet haben, gehen die normalen Wolken
  if not an and da ~= false and pass == render.PassID.Main then
    dran = true
  end
end

local taktSicher = sicher(function(dt)
  if dran and not an then
    dran, an, deckung = false, true, 0
    normaleWeg()
  end
  takt(dt)
end)

function ApplyFakeExposure(dt)
  altBelichtung(dt)
  taktSicher(dt)
end

abmelden[1] = RenderSkySubscribe(render.PassID.All, sicher(auftrag), -1)
ac.log('Linke Spur: Himmel geladen')
