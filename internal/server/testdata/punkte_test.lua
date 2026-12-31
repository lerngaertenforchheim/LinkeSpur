-- Prüft punkte.lua mit einem nachgebauten Spiel. Aufruf: luajit punkte_test.lua punkte.lua
local V = {}
V.__index = V
function vec3(x, y, z) return setmetatable({ x = x, y = y, z = z }, V) end
function vec2(x, y) return { x = x, y = y } end
function rgbm(r, g, b, m) return { r, g, b, m } end
math.dot = function (a, b) return a.x * b.x + a.y * b.y + a.z * b.z end

local cars, chat, namen, gesendet, speicher, texte, groessen = {}, {}, {}, {}, {}, {}, {}
local druecken, waehlen, menue, empfang, uhrzeit = nil, nil, nil, nil, 1766900000
local sim = setmetatable({ isPaused = false, carsCount = 3, cameraMode = 1, focusedCar = 0, rainIntensity = 0 },
  { __index = function (_, k) if k ~= 'isReplayActive' then error('kein Feld ' .. k) end end })
os.time = function () return uhrzeit end

local function neu()   -- wie nach einem frischen Start des Spiels, der Speicher bleibt
  chat, gesendet, script = {}, {}, {}
  ac = {
    getSim = function () return sim end, getCar = function (i) return cars[i] end, getTrackFullID = function () return 'map' end,
    storage = function (k, d)
      if speicher[k] == nil then speicher[k] = d end
      return { get = function () return speicher[k] end, set = function (_, v) speicher[k] = v end }
    end,
    OnlineEvent = function (_, f) empfang = f return function (d) gesendet[#gesendet + 1] = d end end,
    StructItem = { key = function () end, int32 = function () end, byte = function () end },
    sendChatMessage = function (t) chat[#chat + 1] = t end, CameraMode = { Cockpit = 0 },
    getDriverName = function (i) return namen[i] or 'Verkehr ' .. i end, getUI = function () return { windowSize = vec2(1920, 1080) } end
  }
  ui = setmetatable({
    transparentWindow = function (_, _, _, _, _, f) f() end, ButtonFlags = { Active = 1 }, Icons = { Info = 1, Stopwatch = 2 }, OnlineExtraFlags = { Tool = 1 },
    measureDWriteText = function (t, s) return vec2(#t * s / 2, s) end,
    dwriteDrawText = function (t, g) texte[#texte + 1] = t groessen[t] = g end, text = function (t) texte[#texte + 1] = t end,
    button = function (t) texte[#texte + 1] = '[' .. t .. ']' return t == druecken end,
    radioButton = function (t, an) texte[#texte + 1] = (an and '(x)' or '( )') .. t return waehlen and t:match(waehlen) ~= nil end,
    registerOnlineExtra = function (_, _, _, f) menue = f end
  }, { __index = function (_, k) return function () end end })
  dofile(arg[1])
end

local function car(z, x, kmh, dir, groesse) return { position = vec3(x, 0, z), look = vec3(0, 0, dir or 1), speedKmh = kmh, isConnected = true, collisionDepth = 0, aabbSize = groesse or vec3(1.8, 1.4, 4.5) } end
local function drive(sek, each)
  for _ = 1, math.floor(sek * 60 + 0.5) do
    for i = 0, sim.carsCount - 1 do cars[i].position.z = cars[i].position.z + cars[i].look.z * cars[i].speedKmh / 3.6 / 60 end
    if each then each() end
    script.update(1 / 60)
  end
end
local function sieht() texte, groessen = {}, {} script.drawUI() return table.concat(texte, '|') end
local function hat(muster, was) local t = sieht() assert(t:find(muster), (was or 'Anzeige') .. ': ' .. t) end
local function stand() return gesendet[#gesendet] end
local function punkte() drive(0) gesendet = {} drive(2.1) return stand().punkte end
local FERN = function () return car(90000, 0, 0) end

-- Ein enger Überholer: 0,2 m Luft bei 180 zählt fast voll
neu()
cars = { [0] = car(0, 0, 180), car(40, 2.0, 90), FERN() }
hat('Ab 80 km/h geht es los') drive(3)
hat('Haarscharf  %+%d+') hat('x1,3')
local eins = punkte()
assert(eins > 500 and eins < 560, 'eng bei 180: ' .. eins)
-- Weiter weg gibt weniger, zwei Spuren daneben fast nichts, die andere Fahrbahn gar nichts
for _, f in ipairs({ { 5, 180, 200 }, { 7, 180, 181 }, { 12, 0, 0 } }) do
  neu() cars = { [0] = car(0, 0, 180), car(40, f[1], 90), FERN() } drive(3)
  local p = punkte()
  assert(p >= f[2] and p <= f[3], f[1] .. ' m daneben: ' .. p)
end
-- Gegenverkehr zählt doppelt
neu() cars = { [0] = car(0, 0, 100), car(200, 7, 90, -1), FERN() } drive(6)
hat('200') assert(punkte() == 200, 'Gegenverkehr')
-- Derselbe Bot zählt nur einmal, neu hingestellt wieder
neu() cars = { [0] = car(0, 0, 180), car(40, 3.5, 90), FERN() } drive(3)
local p1 = punkte()
cars[1].speedKmh = 260 drive(5) cars[1].speedKmh = 90 drive(6)
assert(punkte() == p1, 'zählt doppelt')
cars[1].position.z = cars[0].position.z + 200 drive(10)
assert(punkte() > p1, 'neu hingestellt zählt nicht')
-- Zwischen zwei Autos durch
neu() cars = { [0] = car(0, 0, 180), car(40, 2.5, 90), car(45, -2.5, 90) } drive(3)
hat('Durch die Lücke')
-- Selbst überholt werden und Mitspieler überholen zählt nicht
neu() cars = { [0] = car(0, 0, 100), car(-40, 3, 200), FERN() } drive(5) assert(punkte() == 0, 'wurde überholt')
neu() namen[1] = 'Bo' cars = { [0] = car(0, 0, 180), car(40, 3, 90), FERN() } drive(4) assert(punkte() == 0, 'Mitspieler überholt') namen = {}
-- Zu langsam
neu() cars = { [0] = car(0, 0, 60), car(20, 3, 30), FERN() } drive(6) assert(punkte() == 0, 'geschlichen')

-- Crash kostet ein Leben, danach bleibt Zeit, wieder auf Tempo zu kommen
local function rumms() cars[0].collisionDepth, cars[0].speedKmh = 0.1, 40 drive(0.1) cars[0].collisionDepth = 0 end
local function los(n) cars = { [0] = car(0, 0, 180), car(40, 2.0, 90), n or FERN() } drive(3) end
speicher = {} neu() los() rumms() hat('noch 2 Leben') hat('x1,0')
assert(groessen['Crash, noch 2 Leben'] >= 48, 'die Strafe steht groß im Bild') drive(2.5) assert(not sieht():find('Crash'), 'und geht wieder')
drive(15) hat('Gas! Noch %d s') assert(#chat == 0)
drive(8) hat('Zu langsam|Endlos|Bestleistung!') hat('Strecke|%d+ km/h|im Schnitt|1|überholt|0,20 m|knappster|x1,3')
assert(#chat == 1 and chat[1]:match('^Bestleistung: 5%d%d Punkte %(Endlos, 0:%d%d min, 0,%d km, %d+ km/h, 1 überholt, Kombi 1,3%)$'), chat[1])
print(chat[1])
drive(15) hat('Rekord 5%d%d') -- der Bericht geht von selbst weg
-- Schrammen ist kein Crash, ein Auto berühren schon
los() cars[0].collisionDepth = 0.01 drive(1) cars[0].collisionDepth = 0 assert(not sieht():find('Leben'), 'Leitplanke gestreift')
cars[1].position = vec3(1.7, 0, cars[0].position.z + 3) cars[1].speedKmh = 180 cars[0].collisionDepth = 0.01 drive(0.4) cars[0].collisionDepth = 0 hat('noch 2 Leben', 'Auto berührt')
-- Der dritte Crash beendet den Lauf
drive(3) rumms() hat('noch ein Leben') drive(3) cars[0].speedKmh = 150 drive(1) rumms() hat('Dritter Crash')
assert(#chat == 1, 'schlechter als vorher, trotzdem im Chat: ' .. tostring(chat[2]))
-- Neue Woche: der beste Lauf der Woche kommt auch auf die Tafel
uhrzeit = uhrzeit + 8 * 86400
neu() cars = { [0] = car(0, 0, 100), car(40, 3.5, 60), FERN() } drive(6) cars[0].speedKmh = 20 drive(9)
assert(#chat == 1 and chat[1]:match('^Beste Fahrt der Woche: %d+ Punkte %('), chat[1])
print(chat[1])
hat('Beste Fahrt der Woche!')
-- Springen ist kein Crash, kostet aber die Kombi
neu() los() cars[0].position = vec3(0, 0, 5000) cars[0].speedKmh = 0 drive(0.5) assert(not sieht():find('Leben')) hat('x1,0')

-- Sprint: drei Minuten, dann ist Schluss
neu() waehlen = '^Sprint' menue() waehlen = nil
cars = { [0] = car(0, 0, 180), car(40, 2.3, 90), FERN() } drive(3) hat('2:5%d')
drive(100) hat('1:1%d') assert(speicher.spielart == 'sprint')
drive(77.5) hat('0:0%d') drive(2) hat('Zeit um|Sprint') assert(chat[1]:match('%(Sprint, 3:00 min'), chat[1])
-- Beim zweiten Mal steht da, wie man gegen den eigenen Rekord liegt
neu() cars = { [0] = car(0, 0, 180), car(40, 3.2, 90), FERN() } drive(25) hat('%-%d+ zum Rekord')
-- Drei Spielarten, drei Rekorde
assert(speicher['bestleistung.map'] ~= speicher['bestleistung.sprint.map'] and speicher['bestleistung.lang.map'] == 0)

-- Nur fahren: nichts zu sehen, keine Punkte, im Stand die Auswahl
neu() waehlen = '^Nur fahren' menue() waehlen = nil
los() assert(sieht() == '', sieht()) assert(punkte() == 0)
cars[0].speedKmh = 0 drive(1) hat('%[Sprint%]|%[Lang%]|%[Endlos%]|%[Nur fahren%]')
druecken = 'Endlos' sieht() druecken = nil assert(speicher.spielart == 'endlos')
hat('Fahrschüler|Rekord 5%d%d|noch 19.4%d%d bis Sonntagsfahrer')
-- Anzeige aus
waehlen = '^Keine' menue() waehlen = nil assert(sieht() == '') waehlen = '^Anzeige mit' menue() waehlen = nil

-- Zusammen fahren und Cockpit zählen mehr
neu() los() local allein = punkte()
neu() namen[2] = 'Bo' sim.cameraMode = 0
cars = { [0] = car(0, 0, 180), car(40, 2.0, 90), car(-20, 3.5, 180) }
empfang({ index = 2 }, { punkte = 12345, beste = 20000, art = 3, leben = 2 }) drive(3)
hat('Zusammen|x1,20|Bo|Cockpit|x1,10') hat('Bo|12.345')
local p = punkte()
assert(math.abs(p - allein * 1.32) < 4, allein .. ' → ' .. p)
sim.cameraMode = 1 namen = {}
drive(12) assert(not sieht():find('Bo'), 'Bo ist weg, steht aber noch da')

-- Rang und Aufstieg
speicher = { ['bestleistung.map'] = 9900 } neu()
los() rumms() cars[0].speedKmh = 180 cars[1].position.z = cars[0].position.z + 300 drive(14)
speicher['bestleistung.map'] = 400 cars[0].speedKmh = 20 drive(21) hat('Bestleistung!')
speicher['bestleistung.map'] = 6234567 neu() cars[0].speedKmh = 0 drive(0.1) hat('Linke Spur|Rekord 6.234.567$')

-- Hundert Autos dürfen kaum Zeit kosten
neu() sim.carsCount = 100
cars = { [0] = car(0, 0, 200) }
for i = 1, 99 do cars[i] = car(i * 12, i % 3 * 3.6 - 3.6, 100) end
local t = os.clock()
drive(20)
t = (os.clock() - t) / 1200 * 1000
print(string.format('%.3f ms je Bild mit 100 Autos', t))
assert(t < 0.5, 'zu langsam')
assert(stand().punkte > 0)
print('ok')

-- Andere Strafen: nur die Kombi, gar nichts, ein einziges Leben
local function mit(datei) arg[1], speicher, sim.carsCount = datei, {}, 3 neu() los() rumms() end
mit(arg[2]) hat('Crash, Kombi weg') hat('x1,0') assert(not sieht():find('Leben'))
mit(arg[3]) hat('x1,3') assert(not sieht():find('Crash,'), sieht()) drive(3) rumms() drive(3) rumms() drive(3) rumms() assert(not sieht():find('Dritter Crash'))
mit(arg[4]) hat('Letzter Crash')
