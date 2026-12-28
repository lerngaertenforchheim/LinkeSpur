-- Prüft spiele.lua mit mehreren nachgebauten Mitspielern, die über einen
-- nachgebauten Server reden. Aufruf: luajit spiele_test.lua spiele.lua
local V = {}
V.__index = V
local function vec3(x, y, z) return setmetatable({ x = x or 0, y = y or 0, z = z or 0 }, V) end
V.__sub = function (a, b) return vec3(a.x - b.x, a.y - b.y, a.z - b.z) end
V.__add = function (a, b) return vec3(a.x + b.x, a.y + b.y, a.z + b.z) end
function V:lengthSquared() return self.x ^ 2 + self.y ^ 2 + self.z ^ 2 end
math.dot = function (a, b) return a.x * b.x + a.y * b.y + a.z * b.z end
math.randomseed(7)

local quelle = assert(io.open(arg[1])):read('*a')
local welt, clients, unterwegs, VERZUG = {}, {}, {}, 6   -- Nachrichten brauchen 6 Bilder

local function streng(t) return setmetatable(t, { __index = function (_, k) error('kein Feld ' .. tostring(k)) end }) end

-- Jeder PC sieht dieselben Autos, aber sich selbst immer als Nummer 0.
local function client(platz)
  local c = { platz = platz, chat = {}, knoepfe = {}, texte = {}, folge = { platz } }
  for id = 0, #welt do if id ~= platz then c.folge[#c.folge + 1] = id end end
  local function auto(i) local id = c.folge[i + 1] return id and welt[id] end
  local rekord = 0
  local env = setmetatable({
    REGELN = { spiele = true, drift = true, geister = false, punkte = false }, vec3 = vec3,
    vec2 = function (x, y) return { x = x, y = y } end, rgbm = function (...) return { ... } end, script = {},
    ac = {
      getSim = function () return { isPaused = false, carsCount = #welt + 1 } end, getCar = auto,
      getDriverName = function (i) return auto(i).name end, sendChatMessage = function (t) c.chat[#c.chat + 1] = t end,
      storage = function () return { get = function () return rekord end, set = function (_, v) rekord = v end } end,
      StructItem = setmetatable({}, { __index = function () return function () end end }),
      getUI = function () return { windowSize = { x = 1920, y = 1080 } } end,
      OnlineEvent = function (_, f)
        c.f = f
        return function (m)
          local k = {}
          for n, v in pairs(m) do k[n] = v end
          unterwegs[#unterwegs + 1] = { von = platz, m = k, da = VERZUG }
        end
      end
    }
  }, { __index = _G })
  env.ui = setmetatable({
    Icons = { Info = 1 }, OnlineExtraFlags = { Tool = 2 }, registerOnlineExtra = function (_, _, _, f) c.menue = f end,
    transparentWindow = function (_, _, _, _, _, f) f() end, availableSpaceX = function () return 100 end,
    measureDWriteText = function (t, s) return { x = #t * s / 2, y = s } end, dwriteDrawText = function (t) c.texte[#c.texte + 1] = t end,
    button = function (t) c.knoepfe[#c.knoepfe + 1] = t return t == c.druecken end
  }, { __index = function () return function () end end })
  setfenv(assert(loadstring(quelle, 'spiele.lua')), env)()
  c.env = env
  function c:druecke(t) self.knoepfe, self.druecken = {}, t self.menue() self.druecken = nil return table.concat(self.knoepfe, '|') end
  function c:sieht() self.texte = {} self.env.script.drawUI() return table.concat(self.texte, '|') end
  return c
end

local function auto(o)
  local a = { position = vec3(), look = vec3(0, 0, 1), velocity = vec3(), speedKmh = 0, isConnected = true, sessionID = 0, collisionDepth = 0,
    hazardLights = false, flashingLightsActive = false, isInPitlane = false, name = '?' }
  for k, v in pairs(o) do a[k] = v end
  return streng(a)
end

local laufe

local function runde(...)
  welt, clients, unterwegs = {}, {}, {}
  for i, o in ipairs({ ... }) do o.sessionID = i - 1 welt[i - 1] = auto(o) end
  for id = 0, #welt do if not welt[id].name:match('^Verkehr') then clients[id] = client(id) end end
  laufe(0.1)
end

function laufe(s)
  for _ = 1, s * 30 do
    for id = 0, #welt do
      local a = welt[id]
      a.position = a.position + vec3(a.look.x * a.speedKmh / 108, 0, a.look.z * a.speedKmh / 108)
    end
    for i = #unterwegs, 1, -1 do unterwegs[i].da = unterwegs[i].da - 1 end
    local n = 1
    while n <= #unterwegs do
      local u = unterwegs[n]
      if u.da <= 0 then
        table.remove(unterwegs, n)
        for _, c in pairs(clients) do
          if welt[c.platz].isConnected then
            for i, id in ipairs(c.folge) do if id == u.von then c.f({ index = i - 1 }, u.m) end end
          end
        end
      else n = n + 1 end
    end
    for _, c in pairs(clients) do if welt[c.platz].isConnected then c.env.script.update(1 / 30) end end
  end
end

local function hat(c, muster) local t = c:sieht() assert(t:match(muster), 'Platz ' .. c.platz .. ' sieht: ' .. t .. ', erwartet: ' .. muster) end

-- Duell über das Menü, der Fragende gewinnt mit Vorsprung ---------------------
runde({ name = 'Verkehr 1', position = vec3(0, 0, 5) }, { name = 'Ada', position = vec3(3, 0, 0) }, { name = 'Bo', position = vec3(0, 0, 40) }, { name = 'Cy', position = vec3(0, 0, 900) })
local ada, bo, cy = clients[1], clients[2], clients[3]
local alle = ada:druecke(nil)
assert(alle:match('Gegen Bo##duell') and not alle:match('Cy') and not alle:match('Verkehr'), alle)
for _, k in ipairs(ada.knoepfe) do if k:match('Gegen Bo') then ada:druecke(k) break end end
laufe(1)
hat(bo, 'Ada fordert dich heraus') hat(ada, 'Warte auf Bo')
assert(cy:sieht() == '', 'geht Cy nichts an')
bo:druecke('Annehmen')
laufe(4)
hat(ada, 'Bo führt 40 m') hat(bo, 'Du führst 40 m')
welt[1].speedKmh, welt[2].speedKmh = 200, 100
laufe(3)
hat(ada, 'Du führst') hat(bo, 'Ada führt')
assert(#ada.chat == 0)
laufe(12)
assert(#ada.chat == 1 and ada.chat[1] == 'Duell gewonnen gegen Bo' and #bo.chat == 0, table.concat(ada.chat, '|') .. table.concat(bo.chat, '|'))
assert(ada:druecke(nil):match('Fangen') == nil and not ada:sieht():match('führt'))

-- Lichthupe und Warnblinker, Zeit läuft ab, der Gefragte führt ----------------
runde({ name = 'Ada' }, { name = 'Bo', position = vec3(0, 0, 30) }, { name = 'Cy', position = vec3(0, 0, -10) })
ada, bo, cy = clients[0], clients[1], clients[2]
for _ = 1, 3 do welt[0].flashingLightsActive = true laufe(0.2) welt[0].flashingLightsActive = false laufe(0.2) end
laufe(0.5)
hat(bo, 'Ada fordert') assert(cy:sieht() == '', 'der dahinter ist nicht gemeint')
welt[1].hazardLights = true laufe(0.5)
laufe(124)
assert(#bo.chat == 1 and bo.chat[1] == 'Duell gewonnen gegen Ada' and #ada.chat == 0, 'nach Zeit gewinnt, wer vorn ist')

-- Ablehnen, keine Antwort, Aufgeben, Springen, Verlassen ----------------------
welt[1].hazardLights = false
local function fordere(a, b) for _, k in ipairs((function () a:druecke(nil) return a.knoepfe end)()) do if k:match('Gegen ' .. b) then a:druecke(k) return end end error('kein Knopf für ' .. b) end
fordere(ada, 'Bo') laufe(0.5) bo:druecke('Ablehnen') laufe(1)
hat(ada, 'Bo will gerade nicht') assert(ada:druecke(nil):match('Gegen Bo'))
fordere(ada, 'Bo') laufe(21) hat(ada, 'Keine Antwort') assert(bo:druecke(nil):match('Gegen Ada'))
fordere(ada, 'Bo') laufe(0.5) bo:druecke('Annehmen') laufe(5) ada:druecke('Aufgeben') laufe(1)
assert(#bo.chat == 2 and #ada.chat == 0, 'Aufgeben verliert')
fordere(ada, 'Bo') laufe(0.5) bo:druecke('Annehmen') laufe(5) welt[1].position = vec3(0, 0, 9000) laufe(1)
assert(#ada.chat == 1 and #bo.chat == 2, 'wegspringen verliert')
welt[1].position = vec3(0, 0, 30)
fordere(ada, 'Bo') laufe(0.5) bo:druecke('Annehmen') laufe(5) welt[1].isConnected = false laufe(1)
hat(ada, 'ist weg') assert(#ada.chat == 1)
welt[1].isConnected, clients[1] = true, client(1)    -- wer wiederkommt, fängt von vorn an
bo = clients[1] laufe(1.1)
fordere(ada, 'Bo') fordere(bo, 'Ada') laufe(1)       -- beide drücken im selben Moment
assert(bo:druecke(nil):match('Annehmen'), 'einer muss annehmen können') bo:druecke('Annehmen') laufe(4)
hat(ada, 'Bo führt') hat(bo, 'Du führst')

-- Fangen ----------------------------------------------------------------------
runde({ name = 'Ada' }, { name = 'Bo', position = vec3(100, 0, 0) }, { name = 'Cy', position = vec3(200, 0, 0) }, { name = 'Verkehr 7', position = vec3(1, 0, 0) })
ada, bo, cy = clients[0], clients[1], clients[2]
ada:druecke('Starten, du fängst zuerst') laufe(1)
hat(ada, 'Du fängst: 100 m links') hat(bo, 'Ada: 100 m rechts') hat(cy, 'Ada: 200 m')
welt[0].position = vec3(96, 0, 0)
laufe(3) hat(ada, 'Du fängst')                         -- die ersten Sekunden Vorsprung
laufe(3) hat(bo, 'Du fängst') hat(ada, 'Bo: 4 m') hat(cy, 'Bo: 100 m')
laufe(6) hat(bo, 'Du fängst')                          -- nicht sofort zurück
laufe(5) hat(ada, 'Du fängst')
welt[0].position = vec3(0, 0, 0)
welt[0].isConnected = false laufe(5)
hat(bo, 'Du fängst') hat(cy, 'Bo: ')
clients[0] = client(0) welt[0].isConnected = true laufe(5)
hat(clients[0], 'Bo: 100 m')                           -- wer neu kommt, ist mit dabei
laufe(300)
assert(clients[2]:sieht() == '' and clients[1]:druecke(nil):match('Starten'), 'nach der Zeit ist Schluss')
bo:druecke('Starten, du fängst zuerst') cy:druecke('Starten, du fängst zuerst') laufe(4)
local eins, zwei = bo:sieht(), cy:sieht()
assert(eins:match('Du fängst') and not zwei:match('Du fängst') or zwei:match('Du fängst') and not eins:match('Du fängst'), eins .. ' / ' .. zwei)
clients[0]:druecke('Für alle beenden') laufe(1)
hat(bo, 'Fangen beendet') hat(cy, 'Fangen beendet')

-- Drift -------------------------------------------------------------------------
runde({ name = 'Ada' })
ada = clients[0]
local function quer(grad, kmh) local w = math.rad(grad) welt[0].speedKmh, welt[0].velocity = kmh, vec3(math.sin(w) * kmh / 3.6, 0, math.cos(w) * kmh / 3.6) end
quer(3, 150) laufe(5) assert(ada:sieht() == '', 'geradeaus ist kein Drift')
quer(30, 80) laufe(4) hat(ada, 'Drift   %d+°   x2')
quer(0, 80) laufe(0.8) quer(-30, 80) laufe(2)          -- Umsetzen reißt die Kette nicht ab
quer(0, 80) laufe(2) hat(ada, 'Bester Drift hier')
assert(#ada.chat == 1 and ada.chat[1]:match('^Drift: [%d.]+ Punkte$'), table.concat(ada.chat, '|'))
quer(30, 80) laufe(3) welt[0].collisionDepth = 0.2 laufe(0.1) hat(ada, 'Verloren') welt[0].collisionDepth = 0
quer(40, 90) laufe(30) quer(120, 90) laufe(0.1) hat(ada, 'Verloren')
assert(#ada.chat == 1, 'verlorene Drifts zählen nicht')
print('ok')
