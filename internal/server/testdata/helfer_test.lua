-- Prüft helfer.lua mit einem nachgebauten Spiel. Aufruf: luajit helfer_test.lua helfer.lua traffic|race aus|normal
local MODUS, GEISTER = arg[2], arg[3] == 'aus'
local V = {}
V.__index = V
function vec3(x, y, z) return setmetatable({ x = x or 0, y = y or 0, z = z or 0 }, V) end
V.__sub = function (a, b) return vec3(a.x - b.x, a.y - b.y, a.z - b.z) end
V.__add = function (a, b) return vec3(a.x + b.x, a.y + b.y, a.z + b.z) end
V.__mul = function (a, f) return vec3(a.x * f, a.y * f, a.z * f) end
function V:lengthSquared() return self.x ^ 2 + self.y ^ 2 + self.z ^ 2 end
function V:normalize() local l = math.sqrt(self:lengthSquared()) return vec3(self.x / l, self.y / l, self.z / l) end
function V:closerToThan(o, d) return (self - o):lengthSquared() < d * d end
function vec2(x, y) return { x = x, y = y } end
function rgbm(...) return { ... } end
math.dot = function (a, b) return a.x * b.x + a.y * b.y + a.z * b.z end

-- Felder, die es nicht gibt, werfen im Spiel einen Fehler
local function streng(t) return setmetatable(t, { __index = function (_, k) error('kein Feld ' .. tostring(k)) end }) end
local function auto(o)
  local a = { gas = 0, clutch = 1, handbrake = 0, gear = 1, rpm = 3000, rpmMinimum = 900, speedKmh = 0, fuel = 20, maxFuel = 60, engineLifeLeft = 1000,
    autoShift = false, autoClutch = true, hShifter = true, extendedPhysics = true, manualPitsSpeedLimiterEnabled = false,
    position = vec3(0, 0, 0), look = vec3(0, 0, 1), isConnected = true, velocity = vec3(0, 0, 0), up = vec3(0, 1, 0), collisionDepth = 0, wheelsOutside = 0 }
  for k, v in pairs(o or {}) do a[k] = v end
  return streng(a)
end

local cars, namen, pedal, meldungen, rufe = {}, {}, false, {}, {}
local carID = 'normales_auto'
local sim = streng({ isPaused = false, isInMainMenu = false, isReplayActive = false, isSessionStarted = true, carsCount = 4, trackLengthM = 1000 })
local eintraege, knoepfe, druecken, zeit = {}, {}, nil, 0
local speicher, gesendet, empfang, taste, ankreuzen = {}, {}, nil, false, nil
local function menue(titel) eintraege[titel or 'Linke Spur']() end
os.clock = function () return zeit end
local function merke(name) return function (...) rufe[#rufe + 1] = { name, ... } end end
local function gerufen(name, i1) for i = #rufe, 1, -1 do if rufe[i][1] == name and (not i1 or rufe[i][2] == i1) then return rufe[i] end end end

ac = {
  getSim = function () return sim end, getCar = function (i) return cars[i] end, getCarID = function () return carID end,
  getServerIP = function () return '127.0.0.1' end, getServerPortHTTP = function () return 8081 end, getPatchVersionCode = function () return 3000 end,
  getDriverName = function (i) return namen[i] end, isControllerGasPressed = function () return pedal end,
  setMessage = function (a, b) meldungen[#meldungen + 1] = a .. ': ' .. b end, log = function () end,
  worldCoordinateToTrackProgress = function (p) return (p.z % 1000) / 1000 end,
  trackProgressToWorldCoordinate = function (w) return vec3(3, 0, w * 1000) end,
  storage = function (k, d)
    if speicher[k] == nil then speicher[k] = d end
    return { get = function () return speicher[k] end, set = function (_, v) speicher[k] = v end }
  end,
  OnlineEvent = function (_, f) empfang = f return function (d) gesendet[#gesendet + 1] = d end end,
  StructItem = { key = function () end, boolean = function () end },
  ControlButton = function (_, k) assert(k == 35, 'Ende') return { pressed = function () local t = taste taste = false return t end, control = function () end } end,
  getUI = function () return { windowSize = vec2(1920, 1080) } end, sendChatMessage = merke('sendChatMessage'),
  reconnectTo = merke('reconnectTo'), setClipboardText = merke('setClipboardText'), SpawnSet = { Pits = 'PIT' }
}
-- Die Map ist eine ebene Straße auf Höhe 0, weit darunter liegt noch Gelände.
local STRASSE, GELAENDE, TIEF = true, false, -10
local function strahl(p, richtung, weit)
  for _, h in ipairs({ STRASSE and 0 or false, GELAENDE and TIEF or false }) do
    if h then
      local d = richtung.y < 0 and p.y - h or h - p.y
      if d >= 0 and d <= weit then return d end
    end
  end
  return -1
end
-- Dreht sich das Auto nach dem Sprung falsch herum, muss das Skript es merken
local UMGEKEHRT = false
physics = {
  allowed = function () return true end, resetCarState = merke('resetCarState'), setCarFuel = merke('setCarFuel'),
  setCarPosition = function (i, p, d) merke('setCarPosition')(i, p, d) cars[0].position = p cars[0].look = UMGEKEHRT and d or d * -1 end,
  setCarVelocity = function (i, v) merke('setCarVelocity')(i, v) cars[0].velocity, cars[0].speedKmh = v, math.sqrt(v:lengthSquared()) * 3.6 end,
  teleportCarTo = merke('teleportCarTo'), disableCarCollisions = merke('disableCarCollisions'), raycastTrack = strahl
}
ui = {
  Icons = { Info = 'i' }, OnlineExtraFlags = { Tool = 2 }, KeyIndex = { End = 35 }, sameLine = function () end,
  checkbox = function (t, an) knoepfe[#knoepfe + 1] = (an and '[x] ' or '[ ] ') .. t return ankreuzen and t:match(ankreuzen) ~= nil end,
  registerOnlineExtra = function (_, titel, _, f) eintraege[titel] = f end,
  text = function (t) knoepfe[#knoepfe + 1] = t end, textWrapped = function (t) knoepfe.text = t end, separator = function () end, availableSpaceX = function () return 200 end,
  button = function (t) knoepfe[#knoepfe + 1] = t return t == druecken end,
  transparentWindow = function (_, _, _, _, _, f) f() end, dwriteDrawText = function (t) knoepfe[#knoepfe + 1] = t end,
  pushDWriteFont = function () end, popDWriteFont = function () end, drawRectFilled = function () end, setCursor = function () end,
  combo = function (_, _, f) f() end, selectable = function (t) knoepfe[#knoepfe + 1] = t return t == druecken end
}
JSON = { parse = function (t) return t end }
-- Was der Server ausliefert; nil heißt, er ist gerade nicht da
local dateien = {
  ['info.json'] = { cars = { { id = 'normales_auto', name = 'Eins' }, { id = 'zweites', name = 'Zwei' } }, maps = { { n = 1, name = 'Shuto' }, { n = 2, name = 'Ring' } } },
  ['runde.json'] = { run = 'a' },
  ['tafel.json'] = { drift = { { name = 'Ada', wert = 1234567 } }, runden = { { name = 'Bo', wert = 423056 } }, duelle = { { name = 'Ada', wert = 1 } }, ['woche:sprint'] = { { name = 'Ada', wert = 9000 } } }
}
local offen = 0
web = { get = function (url, f)
  local d = dateien[url:match('^http://127%.0%.0%.1:8081/static/linkespur/([%w.]+)%?%d+$') or error(url)]
  offen = offen + 1
  assert(offen <= 2, 'das Spiel erlaubt nur zwei Anfragen zugleich')
  offen = offen - 1
  if d then f(nil, { status = 200, body = d }) else f('weg') end
end }
script = {}
dofile(arg[1])

local function laufe(s) for _ = 1, s * 60 do script.update(1 / 60) zeit = zeit + 1 / 60 end end
local function pruefe(name, o, muster, id)
  carID = id or 'normales_auto'
  cars[0], pedal, meldungen, rufe = auto(), false, {}, {}
  script.update(20)                                      -- Sperre und Wartezeit sind danach abgelaufen
  cars[0], pedal = auto(o), true
  laufe(4)
  local t = table.concat(meldungen, '|')
  if muster then assert(#meldungen == 1 and t:match(muster), name .. ': ' .. t) else assert(#meldungen == 0, name .. ' meldet: ' .. t) end
end
namen = { [0] = 'Ich', 'Freundin', 'Verkehr 12', 'Weg' }
cars = { [0] = auto(), auto({ position = vec3(50, 0, 50), speedKmh = 100 }), auto({ position = vec3(0, 0, 99) }), auto({ isConnected = false }) }

laufe(8)
assert(#meldungen == 1 and meldungen[1]:match('Glühbirne'), 'Begrüßung: ' .. table.concat(meldungen, '|'))
assert(GEISTER == (gerufen('disableCarCollisions', 1) ~= nil), 'nur Mitspieler werden Geister, und nur, wenn der Host es will')
for _, r in ipairs(rufe) do assert(r[1] ~= 'disableCarCollisions' or r[2] == 1, 'Verkehr muss fest bleiben') end

pruefe('fährt los', { gas = 1, speedKmh = 40 }, nil)
pruefe('Leerlauf', { gas = 1, gear = 0 }, 'Leerlauf')
pruefe('H-Schaltung', { gas = 1, gear = 0, autoClutch = false }, 'automatische Kupplung')
pruefe('Handbremse', { gas = 1, handbrake = 1 }, 'Handbremse')
pruefe('Limiter', { gas = 1, speedKmh = 80, manualPitsSpeedLimiterEnabled = true }, 'Limiter')
pruefe('Motor aus', { gas = 1, rpm = 0 }, 'Motor ist aus')
pruefe('Automatik', { gas = 1, gear = 5, autoShift = true }, 'Automatik hängt im 5')
pruefe('Gang', { gas = 1, gear = 4 }, 'Schalte runter')
pruefe('Pedal', { gas = 0, speedKmh = 90 }, 'nimmt dein Gas gerade nicht an')
pruefe('Kupplung', { gas = 1, clutch = 0 }, 'Kupplung ist getreten')
pruefe('fest', { gas = 1 }, 'steckt fest')
pruefe('eigene Physik', { gas = 1, extendedPhysics = false }, 'mindestens Build 3000', 'eigenes_auto')
pruefe('normale Physik', { gas = 1, extendedPhysics = false, speedKmh = 60 }, nil)
if MODUS == 'race' then
  pruefe('Tank im Rennen', { gas = 1, fuel = 0 }, 'Tank ist leer')
  assert(not gerufen('setCarFuel'), 'im Rennen wird nicht nachgetankt')
  sim.isSessionStarted = false
  pruefe('vor der Ampel', { gas = 1, gear = 0 }, nil)
  sim.isSessionStarted = true
else
  pruefe('Tank', { gas = 1, fuel = 0 }, 'wieder voll')
  assert(gerufen('setCarFuel')[3] == 60)
  pruefe('Motor kaputt', { gas = 1, engineLifeLeft = 0 }, 'wieder heil')
end
sim.isPaused = true pruefe('Pause', { gas = 1, gear = 0 }, nil) sim.isPaused = false

-- Menü
carID = 'normales_auto'
local function druecke(text, titel) knoepfe, druecken = {}, text menue(titel) druecken = nil return table.concat(knoepfe, '|') end
local alle = druecke(nil)
assert(alle:match('Zwei##zweites') and not alle:match('Eins##'), alle)
druecke('Zwei##zweites') assert(gerufen('reconnectTo')[2].carID == 'zweites')
druecke('Kein Gas? Daten kopieren') assert(gerufen('setClipboardText')[2]:match('hShifter true'), 'Daten')
if MODUS == 'race' then
  assert(not alle:match('Zu ') and not alle:match('volltanken') and not alle:match('Parkplatz'), alle)
else
  assert(alle:match('Zu Freundin##1') and not alle:match('Verkehr 12') and not alle:match('Weg'), alle)
  for _, falsch in ipairs({ false, true }) do
    UMGEKEHRT = falsch
    cars[0], cars[1] = auto(), auto({ position = vec3(50, 0, 50), look = vec3(1, 0, 0) })
    druecke('Zu Freundin##1') laufe(1)
    assert(cars[0].position.x == 41 and cars[0].look.x == 1, 'hinter dem Freund, gleiche Richtung')
  end
  cars[0] = auto() druecke('Parkplatz') laufe(1)
  assert(cars[0].position.x == 100 and cars[0].position.z == 200 and cars[0].look.x < -0.99, 'erster Stellplatz, 90 Grad zeigt nach -x')
  cars[1] = auto({ position = vec3(101, 5, 200) }) druecke('Parkplatz') laufe(1)
  assert(cars[0].position.x == 110, 'besetzt, also der nächste')
  cars[0] = auto({ position = vec3(20, 0, 500), look = vec3(0, 0, -1) })
  druecke('Auf die Fahrbahn') laufe(1)
  assert(cars[0].position.x == 3 and cars[0].look.z < -0.99, 'Fahrtrichtung bleibt')
  cars[0] = auto({ position = vec3(5000, 0, 500) })
  druecke('Auf die Fahrbahn')
  assert(knoepfe.text:match('Nimm die Box'), knoepfe.text)
end

-- Abstimmen und Bestenliste
rufe = {}
druecke('Ring##map2', 'Nächste Map wählen')
assert(gerufen('sendChatMessage')[2] == 'Map 2: Ring')
rufe = {} druecke('Ring  (deine Wahl)##map2', 'Nächste Map wählen') assert(not gerufen('sendChatMessage'), 'eine Stimme reicht')
local tafel = druecke(nil, 'Bestenliste')
assert(tafel == '[ ] Nur diese Woche|Drift|1.  Ada   1.234.567|Rundenzeit|1.  Bo   7:03.056|Duelle|1.  Ada   1 Sieg', tafel)

ankreuzen = 'Nur diese Woche' druecke(nil, 'Bestenliste') ankreuzen = nil
tafel = druecke(nil, 'Bestenliste')
assert(tafel == '[x] Nur diese Woche|Sprint|1.  Ada   9.000', tafel)
ankreuzen = 'Nur diese Woche' druecke(nil, 'Bestenliste') ankreuzen = nil

-- Zurück auf die Straße: kurz vor den Crash, mit etwas weniger Tempo
local function bild() knoepfe = {} script.drawUI() return table.concat(knoepfe, '|') end
local function fahre(s)
  for _ = 1, math.floor(s * 60) do
    cars[0].position = cars[0].position + cars[0].velocity * (1 / 60)
    script.update(1 / 60) zeit = zeit + 1 / 60
  end
end
local function crash()
  cars[0].collisionDepth, cars[0].speedKmh, cars[0].velocity = 0.2, 20, vec3(0, 0, 0)
  fahre(0.2) cars[0].speedKmh, cars[0].collisionDepth = 0, 0
end
cars = { [0] = auto({ speedKmh = 180, velocity = vec3(0, 0, 50) }), auto({ position = vec3(50, 0, 50), speedKmh = 100 }), auto({ position = vec3(0, 0, 9999) }), auto({ isConnected = false }) }
fahre(8)
UMGEKEHRT, meldungen, rufe = true, {}, {}
taste = true fahre(0.1)
if MODUS == 'race' then
  assert(not gerufen('setCarPosition') and #meldungen == 0, 'im Rennen gibt es kein Zurück')
  crash() assert(bild() == '')
else
  assert(not gerufen('setCarPosition') and meldungen[1]:match('nur, wenn du langsam bist'), 'mitten in der Fahrt geht es nicht: ' .. tostring(meldungen[1]))
  assert(bild() == '')
  local wo = cars[0].position.z
  crash() cars[0].up = vec3(0, -1, 0)
  assert(bild():match('Zurück auf die Straße|Taste Ende'), bild())
  -- Überschlag: Der zweite Schlag zwei Sekunden später ändert nichts am Ziel.
  cars[0].speedKmh = 60 fahre(2) crash() fahre(1)
  taste, rufe = true, {} fahre(0.1)
  local z = gerufen('setCarPosition')[3].z
  assert(z < wo - 95 and z > wo - 125, 'zwei Sekunden vor dem Crash: ' .. wo - z)
  assert(math.abs(gerufen('setCarVelocity')[3].z - 35) < 0.1 and gerufen('resetCarState'))
  assert(gerufen('disableCarCollisions', 0)[3] == true, 'anfangs ohne Kollision') assert(bild() == '', 'Kasten ist weg')
  cars[0].up = vec3(0, 1, 0)
  fahre(4) assert(gerufen('disableCarCollisions', 0)[3] == false, 'danach wieder fest')
  -- Gleich noch ein Crash: Es geht weiter zurück, nicht an die alte Unfallstelle.
  crash() fahre(0.5) rufe = {} druecken = 'Zurück auf die Straße' bild() druecken = nil
  assert(gerufen('setCarPosition') and gerufen('setCarPosition')[3].z < cars[0].position.z + 1)
  -- Von selbst, wenn man das will
  fahre(8) ankreuzen = 'Von selbst' druecke(nil) ankreuzen = nil rufe = {}
  crash() fahre(1) assert(not gerufen('setCarPosition')) fahre(1) assert(gerufen('setCarPosition'), 'nicht von selbst')
  ankreuzen = 'Von selbst' druecke(nil) ankreuzen = nil
  -- Nach einem Sprung führt kein Weg an die alte Stelle zurück.
  fahre(6) cars[0].position, cars[0].speedKmh, cars[0].velocity = vec3(4000, 0, 0), 0, vec3(0, 0, 0) fahre(1) rufe, meldungen = {}, {}
  taste = true fahre(0.1) assert(not gerufen('setCarPosition') and meldungen[1]:match('Nimm die Box'), meldungen[1])
end

-- Durch die Map gefallen: sofort zurück, ohne Tastendruck. Im Rennen nicht.
local function losfahren()
  cars[0] = auto({ speedKmh = 180, velocity = vec3(0, 0, 50) })
  fahre(8) rufe, meldungen, UMGEKEHRT = {}, {}, false
end
local function faellt(y, vy)
  cars[0].position, cars[0].speedKmh, cars[0].velocity = vec3(0, y, cars[0].position.z), 30, vec3(0, vy, 0)
  script.update(1 / 60) zeit = zeit + 1 / 60
  return gerufen('setCarPosition')
end
if MODUS ~= 'race' then
  losfahren()
  assert(not faellt(3, -8), 'ein Sprung über der Straße ist kein Fall')
  losfahren()
  GELAENDE = false
  local z = faellt(-3, -8)
  assert(z and z[3].y > 0 and meldungen[1]:match('unter der Map'), 'durch die Straße ins Leere')
  assert(gerufen('disableCarCollisions', 0)[3] == true and gerufen('setCarVelocity')[3].z > 20)
  rufe = {}
  assert(not faellt(-3, -8) and gerufen('teleportCarTo'), 'gleich wieder durch: in die Box')
  zeit = zeit + 10 fahre(10)
  GELAENDE = true
  losfahren() crash()
  assert(faellt(-1.6, 0), 'unter der Straße auf dem Gelände')
  fahre(10) losfahren()
  assert(not faellt(-1.6, 0), 'ohne Crash kann das eine Senke unter einer Brücke sein')
  -- Durch den Hang: Weit darunter liegt noch Gelände, die Straße ist jetzt über dem Auto.
  fahre(10) losfahren()
  assert(faellt(-6, -8), 'unter der Straße gefallen, auch wenn weiter unten noch Boden ist')
  -- Vom Berg in die Tiefe, ohne Fläche dazwischen.
  zeit = zeit + 10 losfahren()
  STRASSE, TIEF = false, -60
  assert(not faellt(-8, -14), 'ein weiter Sprung ist noch kein Sturz')
  assert(faellt(-15, -14), 'Sturz in die Tiefe')
  STRASSE, TIEF = true, -10
  GELAENDE = false
else
  losfahren() assert(not faellt(-3, -8), 'im Rennen holt nur der Patch zurück')
end

-- Passivmodus: Mitspieler gehen durch, der Verkehr bleibt fest
if not GEISTER then
  cars = { [0] = auto(), auto({ position = vec3(50, 0, 50) }), auto({ position = vec3(0, 0, 99) }), auto({ isConnected = false }) }
  namen[2] = 'Verkehr 12' gesendet, rufe = {}, {}
  laufe(3) assert(#gesendet == 0 and not gerufen('disableCarCollisions'), 'ohne Passivmodus bleibt alles fest')
  assert(druecke(nil):match('%[ %] Passivmodus'))
  ankreuzen = '^Passivmodus' druecke(nil) ankreuzen = nil laufe(3)
  assert(gerufen('disableCarCollisions', 1)[3] == true and not gerufen('disableCarCollisions', 2), 'nur Mitspieler')
  assert(#gesendet >= 3 and gesendet[1].an == true)
  rufe = {} laufe(3) assert(not gerufen('disableCarCollisions'), 'nur bei Änderung')
  ankreuzen = '^Passivmodus' druecke(nil) ankreuzen = nil laufe(1)
  assert(gerufen('disableCarCollisions', 1)[3] == false and gesendet[#gesendet].an == false)
  -- Ein anderer fährt passiv, hört wieder auf oder ist einfach weg.
  empfang({ index = 1 }, { an = true }) laufe(2) assert(gerufen('disableCarCollisions', 1)[3] == true)
  assert(druecke(nil):match('Freundin fährt passiv'))
  empfang({ index = 1 }, { an = false }) laufe(2) assert(gerufen('disableCarCollisions', 1)[3] == false)
  empfang({ index = 1 }, { an = true }) laufe(2) assert(gerufen('disableCarCollisions', 1)[3] == true)
  laufe(12) assert(gerufen('disableCarCollisions', 1)[3] == false, 'wer nichts mehr sagt, ist wieder fest')
  empfang({ index = 0 }, { an = true }) empfang(nil, { an = true }) laufe(2) assert(gerufen('disableCarCollisions', 1)[3] == false)
end

-- Mitkommen: Ansage, Server weg, neuer Lauf, Pause für den Launcher, dann neu verbinden
local function schild(text) knoepfe, druecken = {}, text script.drawUI() druecken = nil return table.concat(knoepfe, '|') end
cars[0], pedal, rufe = auto(), false, {}
laufe(6) assert(schild() == '', schild())
dateien['runde.json'] = { run = 'a', next = { track = 'ring', layout = 'gp', name = 'Ring', ['in'] = 20 } }
laufe(6) assert(schild():match('Nächste Map: Ring|In 1%d Sekunden'), schild())
dateien['runde.json'] = { run = 'a' }
laufe(6) assert(schild() == '', 'abgesagt')
dateien['runde.json'] = { run = 'a', next = { track = 'ring', layout = 'gp', name = 'Ring', ['in'] = 20 } }
laufe(26) dateien['runde.json'] = nil
laufe(30) assert(schild():match('Bleib im Spiel') and not gerufen('reconnectTo'), schild())
dateien['runde.json'] = { run = 'b' }
laufe(8) assert(not gerufen('reconnectTo'), 'erst darf der Launcher')
laufe(10)
local r = gerufen('reconnectTo')
assert(r and r[2].carID == 'normales_auto' and r[2].trackID == 'ring' and r[2].trackLayoutID == 'gp')
rufe = {} laufe(60) assert(not gerufen('reconnectTo'), 'nur einmal')

-- Nach einem Absturz kommt ein neuer Lauf ohne Ansage; „Nicht mitkommen“ gilt
dateien['runde.json'] = { run = 'a' }
script, eintraege = {}, {}
dofile(arg[1])
laufe(6) dateien['runde.json'] = nil laufe(12)
assert(schild():match('Server startet neu'), schild())
schild('Nicht mitkommen') assert(schild() == '')
dateien['runde.json'] = { run = 'c' }
rufe = {} laufe(40) assert(not gerufen('reconnectTo'))
print('ok')
