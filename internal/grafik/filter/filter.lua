-- Linke Spur, Bildlook. Die Werte kommen aus dem Launcher und gelten auch
-- mitten in der Fahrt: Er schreibt sie in eine Datei, hier wird sie alle zwei
-- Sekunden angesehen.
ac.setMIPs(9)

local file = ac.getFolder(ac.FolderID.ACDocuments) .. '/cfg/extension/state/linkespur_look.ini'
local v = { -- so bleibt das Bild, wie es ist
  LICHT = 1, KONTRAST = 0, FARBE = 1, GRUEN = 0, SCHWARZ = 0, SCHEIN = 0, SCHAERFE = 0, VIGNETTE = 0, KORN = 0, SAUM = 0, NACHT = 0, DUNST = 0,
  HOF = 0, TIEFE = 0, ROLLE = 0, MATT = 0,
  SCHATTEN_R = 1, SCHATTEN_G = 1, SCHATTEN_B = 1, LICHTER_R = 1, LICHTER_G = 1, LICHTER_B = 1
}
local values = { gPixel = vec2(), gKoernung = vec2(), gWurf = vec2(), gStufe = 0 }
local params = {
  p1 = vec2(), p2 = vec2(), blendMode = render.BlendMode.Opaque,
  textures = { txInput = 'dynamic::screen', txNoise = 'dynamic::noise' },
  values = values, shader = 'filter.fx'
}
local known, wait = nil, 0
local kamera, fertig = 0, 0

local function hand() -- LICHT heißt im Shader gLicht
  for k, x in pairs(v) do
    if not k:find('_', 1, true) then values['g' .. k:sub(1, 1) .. k:sub(2):lower()] = x end
  end
  values.gSchatten = rgb(v.SCHATTEN_R, v.SCHATTEN_G, v.SCHATTEN_B)
  values.gLichter = rgb(v.LICHTER_R, v.LICHTER_G, v.LICHTER_B)
end
hand()

local function read()
  local ok, data = pcall(io.load, file)
  if not ok or type(data) ~= 'string' or data == known then return end
  known = data
  for k, x in data:gmatch('([%u_]+)=(%-?[%d%.]+)') do
    if v[k] then v[k] = tonumber(x) or v[k] end
  end
  hand()
end

function script.update(dt)
  wait = wait - dt
  if wait <= 0 then
    wait = 2
    read()
  end
  -- Zählt die eigene Kamera weiter, ist das Bild schon fertig
  local n = tonumber(ac.load('linkespur.kamera') or 0) or 0
  if n > 0 and n ~= kamera then kamera, fertig = n, 4 end
  fertig = fertig - 1
  if fertig > 0 then -- nur durchreichen, ohne Zeichnen bliebe das Bild schwarz
    ui.setShadingOffset(1, 0, 0, 1)
    ui.drawImage('dynamic::screen', vec2(), ui.windowSize())
    ui.resetShadingOffset()
    return
  end
  local w, h = ui.windowWidth(), ui.windowHeight()
  params.p2 = ui.windowSize()
  values.gPixel = vec2(1 / w, 1 / h)
  values.gKoernung = vec2(w / 32, h / 32)
  values.gStufe = math.log(h / 1080) / math.log(2) -- gleicher Schein bei jeder Auflösung
  if not ac.getSim().isPaused then values.gWurf = vec2(math.random(), math.random()) end
  ui.renderShader(params)
end
