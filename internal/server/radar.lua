-- Linke Spur: Radar. Zeigt, wer dicht neben dir ist oder schnell von hinten kommt.
-- Läuft als Online-Skript im Custom Shaders Patch und kommt direkt vom Server.

local NAH, QUER = 14, 9          -- m: so weit nach vorn und hinten, so weit zur Seite zeigt das Radar
local HINTEN, SCHNELLER = 80, 30 -- wer so nah dran und um so viele km/h schneller ist, wird angesagt
local MASS = 6                   -- Bildpunkte je Meter
local B, H = 2 * QUER * MASS, 2 * NAH * MASS

local sim = ac.getSim()
local WEISS, LEISE = rgbm(1, 1, 1, 1), rgbm(1, 1, 1, 0.55)
local GRUND, GELB, ROT = rgbm(0.07, 0.07, 0.08, 0.72), rgbm(1, 0.82, 0.12, 1), rgbm(1, 0.27, 0.2, 1)

local an = ac.storage('linkespur/radar', true)
local nah, seite, heran, sicht = {}, {}, nil, 0

local function feld(ding, name, sonst)
  local ok, wert = pcall(function () return ding[name] end)
  if ok and wert ~= nil then return wert end
  return sonst
end

local function masse(c)
  local m = feld(c, 'aabbSize')
  local breit, lang = feld(m, 'x', 0), feld(m, 'z', 0)
  return breit > 1.2 and breit < 3.2 and breit or 1.85, lang > 2.5 and lang < 20 and lang or 4.6
end

-- Richtung am Boden, Länge 1
local function flach(x, z)
  local n = math.sqrt(x * x + z * z)
  if n > 0.001 then return x / n, z / n end
end

function script.update(dt)
  nah, seite, heran = {}, {}, nil
  local ich = ac.getCar(0)
  if not ich or not an:get() or feld(sim, 'isReplayActive', false) or feld(sim, 'focusedCar', 0) ~= 0 then
    sicht = 0
    return
  end
  -- Vorn ist die Blickrichtung. Rechts kommt aus den Vorderrädern (0 links,
  -- 1 rechts), so bleibt links auch links.
  local vx, vz = flach(ich.look.x, ich.look.z)
  local l, r = ich.wheels[0].position, ich.wheels[1].position
  local rx, rz = flach(r.x - l.x, r.z - l.z)
  if not vx or not rx then return end
  local p = ich.position
  local meinB, meineL = masse(ich)
  for i = 1, sim.carsCount - 1 do
    local c = ac.getCar(i)
    if c and c.isConnected then
      local q = c.position
      local dx, dz = q.x - p.x, q.z - p.z
      local vor, quer = dx * vx + dz * vz, dx * rx + dz * rz
      if math.abs(q.y - p.y) < 3.5 then -- wer auf der Brücke darüber fährt, ist nicht neben dir
        if math.abs(vor) < NAH and math.abs(quer) < QUER then
          local breit, lang = masse(c)
          local luft = math.abs(quer) - (meinB + breit) / 2
          local neben = math.abs(vor) < (meineL + lang) / 2 + 1 and math.abs(quer) > 1 and luft < 3.5
          local farbe = not neben and LEISE or luft < 0.7 and ROT or GELB
          nah[#nah + 1] = { vor = vor, quer = quer, breit = breit, lang = lang, farbe = farbe }
          if neben then
            local wo = quer < 0 and 'links' or 'rechts'
            if seite[wo] ~= ROT then seite[wo] = farbe end
          end
        elseif vor < 0 and -vor < HINTEN and math.abs(quer) < 4.5 then
          local mit = c.look.x * vx + c.look.z * vz > 0.5 -- Gegenverkehr kommt nicht von hinten
          if mit and c.speedKmh - ich.speedKmh > SCHNELLER and (not heran or -vor < heran.weg) then
            heran = { weg = -vor, quer = quer }
          end
        end
      end
    end
  end
  -- Nur sichtbar, wenn es etwas zu zeigen gibt; kurz nachlaufen, damit nichts flackert.
  if #nah > 0 or heran then sicht = 1.5 else sicht = math.max(0, sicht - dt) end
end

local function flaeche(x, y, b, h, farbe) ui.drawRectFilled(vec2(x, y), vec2(x + b, y + h), farbe, 2) end

function script.drawUI()
  if sicht <= 0 then return end
  local fenster = ac.getUI().windowSize
  -- Unten rechts neben der Mitte: Drift- und Bonus-Anzeige bleiben frei.
  ui.transparentWindow('linkeSpurRadar', vec2(fenster.x / 2 + 230, fenster.y - 190 - H - 24), vec2(B, H + 24), true, false, function ()
    flaeche(0, 0, B, H, GRUND)
    local breit, lang = masse(ac.getCar(0))
    flaeche(B / 2 - breit * MASS / 2, H / 2 - lang * MASS / 2, breit * MASS, lang * MASS, WEISS)
    for _, a in ipairs(nah) do
      local oben = H / 2 - a.vor * MASS - a.lang * MASS / 2
      local unten = math.min(H, oben + a.lang * MASS)
      oben = math.max(0, oben)
      if unten > oben then flaeche(B / 2 + (a.quer - a.breit / 2) * MASS, oben, a.breit * MASS, unten - oben, a.farbe) end
    end
    if seite.links then flaeche(0, 0, 5, H, seite.links) end
    if seite.rechts then flaeche(B - 5, 0, 5, H, seite.rechts) end
    if heran then
      local wo = heran.quer < -1.5 and 'Hinten links' or heran.quer > 1.5 and 'Hinten rechts' or 'Von hinten'
      local t = string.format('%s, %d m', wo, math.floor(heran.weg + 0.5))
      ui.pushDWriteFont('Bahnschrift')
      flaeche(0, H + 2, B, 22, GRUND)
      ui.dwriteDrawText(t, 14, vec2(B / 2 - ui.measureDWriteText(t, 14).x / 2, H + 4), GELB)
      ui.popDWriteFont()
    end
  end)
end

pcall(function ()
  ui.registerOnlineExtra(ui.Icons.Info, 'Radar', function () return true end, function ()
    if ui.checkbox('Radar anzeigen', an:get()) then an:set(not an:get()) end
    ui.text('Gelb: neben dir. Rot: ganz eng.')
  end, nil, ui.OnlineExtraFlags.Tool)
end)
