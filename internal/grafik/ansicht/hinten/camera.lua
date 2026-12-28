-- Linke Spur: Verfolgerkamera auf Dachhöhe. Sie hängt dicht hinter dem Auto, zieht
-- in Kurven nach, fällt beim Gasgeben zurück und wird bei Tempo weiter und unruhiger.
local cfg = ac.INIConfig.scriptSettings():mapSection('SETTINGS', { ABSTAND = 1, HOEHE = 1, WEITE = 1, LEBEN = 1 })

local sat, sin = math.saturateN, math.sin
local richtung, ziel, seite, oben = vec3(0, 0, 1), vec3(), vec3(), vec3()
local ort, blickpunkt = vec3(), vec3()
local tempo, blick, zeit, frisch = 0, 0, 0, true
local laengs, quer, hoch = { x = 0, v = 0 }, { x = 0, v = 0 }, { x = 0, v = 0 }

-- Masse an einer Feder: g sind die Kräfte in g, weit der Weg bei einem g
local function feder(f, g, weit, zug, dt)
  local n = math.max(1, math.ceil(dt * 120))
  local t = dt / n
  for _ = 1, n do
    f.v = f.v + ((g * weit - f.x) * zug * zug - f.v * zug * 1.3) * t
    f.x = f.x + f.v * t
  end
  return f.x
end

-- Umsehen: 1 ist nach hinten, ein halber nach links, minus ein halber nach rechts
local umsehen = ac.getDesiredLookDirection or function() -- bis CSP 0.2.11 setzt man es selbst zusammen
  local l, r, stick = ac.looksLeft(), ac.looksRight(), ac.getJoystickLook()
  return (l and r or ac.looksBehind()) and 1 or l and 0.5 or r and -0.5 or stick and stick.x or 0
end

function script.update(dt)
  dt = math.clamp(dt, 0, 0.1)
  local function nach(traege) return 1 - math.exp(-dt / traege) end
  local v, schnell = car.velocity, car.speedMs

  -- Zwischen Nase und Fahrtrichtung: Im Drift dreht sich das Auto im Bild, nicht die Welt
  ziel:set(car.look)
  if schnell > 2 and v:dot(car.look) > 0 then ziel:addScaled(v, 1.2 * sat((schnell - 2) / 8) / schnell) end
  ziel:normalize()
  if frisch or car.justJumped or richtung:dot(ziel) < -0.3 then
    richtung:set(ziel)
    tempo, frisch = schnell, false
    for _, f in ipairs({ laengs, quer, hoch }) do f.x, f.v = 0, 0 end
  else
    richtung:setLerp(richtung, ziel, nach(0.17)):normalize()
  end
  tempo = tempo + (schnell - tempo) * nach(0.6)
  blick = blick + (umsehen() - blick) * nach(0.12)
  zeit = zeit + dt

  local leben, a, faehrt = cfg.LEBEN, car.acceleration, sat(schnell - 1)
  local zurueck = feder(laengs, math.clamp(a.z, -2, 1.5) * faehrt, 0.34 * leben, 5, dt)
  local raus = feder(quer, math.clamp(a.x, -2, 2) * faehrt, 0.14 * leben, 6, dt)
  local wippen = feder(hoch, math.clamp(a.y, -2, 2) * faehrt, 0.03 * leben, 11, dt)

  -- Umsehen dreht die Kamera um das Auto
  seite:set(car.side):addScaled(richtung, -richtung:dot(car.side)):normalize()
  local w = blick * math.pi
  ort:set(richtung):scale(math.cos(w)):addScaled(seite, -sin(w)) -- hierhin schaut sie
  seite:set(car.side):addScaled(ort, -ort:dot(car.side))
  if seite:lengthSquared() > 0.01 then seite:normalize() end

  local gross = car.aabbSize
  local voll = sat(tempo / 75)
  local abstand = (math.clamp(gross.z, 3, 8) / 2 + 3.1 - 0.6 * voll * cfg.WEITE) * cfg.ABSTAND + zurueck
  local hoehe = (1.38 - 0.24 * voll) * cfg.HOEHE + math.clamp(gross.y - 1.25, -0.2, 2) * 0.6

  -- Fahrtwind und Straße rütteln, je schneller, desto mehr
  local k = leben * voll * voll
  local r1 = (sin(zeit * 23.1) * 0.6 + sin(zeit * 37.7 + 1.3) * 0.4) * k
  local r2 = (sin(zeit * 19.3 + 2.1) * 0.6 + sin(zeit * 41.9) * 0.4) * k

  local auto = car.transform.position
  blickpunkt:set(auto):addScaled(ort, 9):addScaled(seite, r1 * 0.02)
  blickpunkt.y = blickpunkt.y + hoehe + 0.16 + r2 * 0.02 -- fast waagerecht: das Auto steht in der unteren Hälfte
  ort:scale(-abstand):add(auto):addScaled(seite, r2 * 0.006 - raus)
  ort.y = ort.y + hoehe - wippen + r1 * 0.005

  oben:set(0, 1, 0):addScaled(car.up, 0.4):addScaled(car.side, raus * 0.16):normalize()
  ac.Camera.position = ort
  ac.Camera.direction = blickpunkt:sub(ort):normalize()
  ac.Camera.up = oben
  ac.Camera.fov = 51 + 14 * voll * cfg.WEITE
end
