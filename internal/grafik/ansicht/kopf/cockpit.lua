-- Linke Spur: im Cockpit lebt der Kopf. Er schaut in die Kurve, gibt bei
-- G-Kräften nach und spürt die Straße. In der VR-Brille macht das der Mensch.
local cfg = ac.INIConfig.scriptSettings():mapSection('SETTINGS', { KURVE = 1, KRAEFTE = 1, STRASSE = 1 })

local sat, sin = math.saturateN, math.sin
local vor, quer, hoch = { x = 0, v = 0 }, { x = 0, v = 0 }, { x = 0, v = 0 }
local blick, zeit = 0, 0

-- Kopf an einer Feder: g sind die Kräfte in g, weit der Weg bei einem g
local function feder(f, g, weit, zug, dt)
  local n = math.max(1, math.ceil(dt * 120))
  local t = dt / n
  for _ = 1, n do
    f.v = f.v + ((g * weit - f.x) * zug * zug - f.v * zug * 1.4) * t
    f.x = f.x + f.v * t
  end
  return f.x
end

function script.update(dt, mode, turnMix)
  if mode == ac.CockpitCameraMode.VR then return end
  dt = math.clamp(dt, 0, 0.1)
  local schnell = car.speedMs
  if car.justJumped then
    blick = 0
    for _, f in ipairs({ vor, quer, hoch }) do f.x, f.v = 0, 0 end
  end

  -- Gelenkt oder quer: dahin geht der Blick
  local reifen = car.wheels[0].transform.look:dot(car.side)
  local ziel = (reifen * 0.95 + car.localVelocity.x / math.max(schnell, 5) * 0.6) * sat(schnell / 9)
  blick = blick + (math.clamp(ziel, -0.42, 0.42) * cfg.KURVE - blick) * (1 - math.exp(-dt / 0.22))

  local a, faehrt = car.acceleration, sat(schnell - 1)
  local z = feder(vor, -math.clamp(a.z, -2.5, 1.5) * faehrt, 0.028 * cfg.KRAEFTE, 6, dt)
  local x = feder(quer, -math.clamp(a.x, -2.5, 2.5) * faehrt, 0.018 * cfg.KRAEFTE, 6, dt)
  local y = feder(hoch, -math.clamp(a.y, -2, 2) * faehrt, 0.006 * cfg.STRASSE, 16, dt)
  zeit = zeit + dt
  local k = sat(schnell / 80) ^ 2 * cfg.STRASSE
  y = y + (sin(zeit * 47.3) * 0.6 + sin(zeit * 71.9 + 1.1) * 0.4) * 0.0009 * k

  neck.look:addScaled(car.side, blick * turnMix - x * 0.5)
  neck.look:addScaled(car.up, -z * 0.55 + y * 0.7)                 -- Bremsen: Kopf nickt nach vorn
  neck.up:addScaled(car.side, x * 1.6 + blick * 0.05 * turnMix)    -- und legt sich gegen die Kurve
  neck.position:addScaled(car.look, z)
  neck.position:addScaled(car.side, x)
  neck.position:addScaled(car.up, y - math.abs(x) * 0.12)
end
