-- Linke Spur: Regen auf dem Bild, wenn das Spiel selbst keinen malt. Echten
-- Regen kann nur der Kaufpatch (RainFX), und die Filmkamera des Launchers malt
-- ihn nur beim Look „Brutal“ mit dem eigenen Himmel. Läuft als Online-Skript und
-- kommt vom Server, also sehen ihn alle.

local sim = ac.getSim()
local an = ac.storage('linkespur/regen', true)

local function feld(ding, name, sonst)
  local ok, wert = pcall(function () return ding[name] end)
  if ok and wert ~= nil then return wert end
  return sonst
end

local kauf = false
do
  local ok, da = pcall(function () return ac.isModuleActive(ac.CSPModuleID.RainFX) end)
  kauf = ok and da == true
end

local TROPFEN = 520
local zufall = {}
for i = 1, TROPFEN do zufall[i] = { math.random(), math.random(), math.random() } end

local staerke, zeit, tempo, dach, warte = 0, 0, 0, false, 0

-- Wie stark es gerade regnet, 0 bis 1. Nennt das Spiel die Stärke nicht, gilt
-- die zur Wetterart von CSP (0 bis 8: Gewitter, Niesel, Regen).
local JE_WETTER = { [0] = 0.1, 0.2, 0.4, 0.05, 0.15, 0.25, 0.3, 0.6, 1 }
local function regnet()
  local w = feld(sim, 'weatherConditions')
  local r = w and feld(w, 'rainIntensity') or feld(sim, 'rainIntensity') or JE_WETTER[tonumber(feld(sim, 'weatherType', -1))]
  return math.max(0, math.min(1, tonumber(r) or 0))
end

-- Die Filmkamera meldet jedes Bild, in dem sie selbst Tropfen malt
local function kamera()
  local ok, bild = pcall(function () return ac.load('linkespur.regen') end)
  bild = ok and tonumber(bild) or nil
  return bild ~= nil and math.abs(feld(sim, 'frame', 0) - bild) < 30
end

-- Im Tunnel regnet es nicht. Ob etwas über dem Auto ist, sagt ein Strahl nach
-- oben. Darf das Skript den nicht, regnet es eben überall.
local strahl = true
local function ueberdacht(auto)
  if not strahl or not auto then return false end
  local ok, weit = pcall(function () return physics.raycastTrack(auto.position + vec3(0, 1.8, 0), vec3(0, 1, 0), 40) end)
  if not ok then strahl = false return false end
  return (tonumber(weit) or -1) > 0
end

function script.update(dt)
  zeit = (zeit + dt) % 3600
  local auto = ac.getCar(feld(sim, 'focusedCar', 0))
  tempo = auto and (tonumber(feld(auto, 'speedKmh', 0)) or 0) / 3.6 or 0
  local soll = 0
  if an:get() and not kauf and not feld(sim, 'isInMainMenu', false) and not feld(sim, 'isVRConnected', false) then
    soll = regnet()
  end
  if soll > 0 then
    warte = warte - dt
    if warte <= 0 then warte, dach = 0.2, ueberdacht(auto) end
    if dach or kamera() then soll = 0 end
  end
  staerke = staerke + (soll - staerke) * math.min(1, dt * 3)
end

local farbe, von, bis, ecke = rgbm(0.78, 0.82, 0.9, 0.2), vec2(0, 0), vec2(0, 0), vec2(0, 0)
local function strich(x1, y1, x2, y2, dick)
  von.x, von.y, bis.x, bis.y = x1, y1, x2, y2
  ui.drawLine(von, bis, farbe, dick)
end

function script.drawUI()
  if staerke < 0.01 then return end
  local fenster = ac.getUI().windowSize
  ui.transparentWindow('linkeSpurRegen', vec2(0, 0), fenster, true, false, function ()
    local b, h = fenster.x, fenster.y
    local satt = math.min(1, staerke * 2)
    local hell = 0.18 + 0.24 * satt
    local n = math.min(TROPFEN, math.floor(100 + 420 * staerke))
    -- Je schneller, desto mehr Regen kommt einem entgegen statt von oben
    local vorn = math.floor(n * math.min(1, tempo / 45) * 0.75)
    local mx, my, weit = b / 2, h * 0.42, math.sqrt(b * b + h * h) / 2

    ecke.x, ecke.y = b, h
    farbe.mult = 0.05 * satt
    ui.drawRectFilled(vec2(0, 0), ecke, farbe) -- Dunst
    for i = 1, n do
      local z = zufall[i]
      if i <= vorn then
        local d = (z[2] + zeit * (1.1 + z[3])) % 1
        local w = z[1] * math.pi * 2
        local r = (0.12 + 0.88 * d) * weit
        local x, y = math.cos(w), math.sin(w)
        local lang = (10 + tempo) * (0.3 + d)
        farbe.mult = hell * math.min(1, d * 3)
        strich(mx + x * r, my + y * r, mx + x * (r + lang), my + y * (r + lang), 1 + z[3] * d)
      else
        local y = ((z[2] + zeit * (1.1 + z[3] * 0.8)) % 1.1 - 0.05) * h
        local x, lang = z[1] * b, h * (0.025 + 0.04 * z[3])
        farbe.mult = hell
        strich(x, y, x - lang * 0.08, y + lang, 1 + z[3] * 0.9)
      end
    end
  end)
end

pcall(function ()
  ui.registerOnlineExtra(ui.Icons.Info, 'Regen', function () return true end, function ()
    if ui.checkbox('Regen zeigen', an:get()) then an:set(not an:get()) end
    ui.text('Nur, wenn das Spiel selbst keinen malt.')
  end, nil, ui.OnlineExtraFlags.Tool)
end)
