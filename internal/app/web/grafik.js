'use strict'
// ---------- Vorschau ----------
// Rechnet denselben Look wie der Filter im Spiel. Den Kern bekommt sie vom
// Launcher, damit beide immer gleich sind. Gezeichnet wird nur, wenn sich etwas ändert.
const Optik = (() => {
  let gl = null, cv = null, prog, at = {}, tex, size = [0, 0], src = '', ready = false
  const one = /^(LICHT|FARBE|SCHATTEN_.|LICHTER_.)$/
  const mixed = (w, s) => Object.fromEntries(Object.entries(w).map(([k, v]) => { const n = one.test(k) ? 1 : 0; return [k, n + (v - n) * s / 100] }))
  const glsl = s => s.replace(/\bfloat([234])\b/g, 'vec$1').replace(/\blerp\(/g, 'mix(').replace(/\bsaturate\(/g, 'klemm(')
  function begin(shader) {
    cv = document.createElement('canvas')
    gl = cv.getContext('webgl2', { alpha: false, antialias: false, powerPreference: 'low-power', preserveDrawingBuffer: false })
    if (!gl) return false
    const part = (kind, text) => { const s = gl.createShader(kind); gl.shaderSource(s, '#version 300 es\n' + text); gl.compileShader(s); if (!gl.getShaderParameter(s, gl.COMPILE_STATUS)) throw new Error(gl.getShaderInfoLog(s)); return s }
    try {
      prog = gl.createProgram()
      gl.attachShader(prog, part(gl.VERTEX_SHADER, 'out vec2 ort;void main(){vec2 p=vec2((gl_VertexID<<1)&2,gl_VertexID&2);ort=vec2(p.x,1.-p.y);gl_Position=vec4(p*2.-1.,0.,1.);}'))
      gl.attachShader(prog, part(gl.FRAGMENT_SHADER, `precision highp float;precision highp int;
        uniform sampler2D bild,korn;in vec2 ort;out vec4 aus;
        uniform float gTeil,gLicht,gKontrast,gFarbe,gGruen,gSchwarz,gSchein,gSchaerfe,gVignette,gKorn,gSaum,gNacht,gDunst,gHof,gTiefe,gRolle,gMatt,gStufe;
        uniform vec3 gSchatten,gLichter;uniform vec2 gPixel,gKoernung,gWurf;
        float klemm(float x){return clamp(x,0.,1.);}vec3 klemm(vec3 x){return clamp(x,0.,1.);}
        #define TAP(u,l) textureLod(bild,u,l).rgb
        #define NOISE(u) textureLod(korn,u,0.)
        ${glsl(shader)}
        void main(){aus=vec4(ort.x<gTeil?TAP(ort,0.):look(ort),1.);}`))
      gl.linkProgram(prog)
      if (!gl.getProgramParameter(prog, gl.LINK_STATUS)) throw new Error(gl.getProgramInfoLog(prog))
    } catch (e) { console.error(e); gl = null; return false }
    gl.useProgram(prog)
    at = new Proxy({}, { get: (o, k) => o[k] ??= gl.getUniformLocation(prog, k) })
    const noise = new Uint8Array(32 * 32 * 4); crypto.getRandomValues(noise)
    gl.activeTexture(gl.TEXTURE1); gl.bindTexture(gl.TEXTURE_2D, gl.createTexture())
    gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, 32, 32, 0, gl.RGBA, gl.UNSIGNED_BYTE, noise)
    gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR)
    gl.uniform1i(at.bild, 0); gl.uniform1i(at.korn, 1)
    tex = gl.createTexture(); gl.activeTexture(gl.TEXTURE0); gl.bindTexture(gl.TEXTURE_2D, tex)
    return true
  }
  function draw(werte, teil, w, h, to) { // zeichnet und kopiert das Ergebnis nach to
    if (cv.width !== w || cv.height !== h) { cv.width = w; cv.height = h }
    gl.viewport(0, 0, w, h)
    for (const [k, v] of Object.entries(werte)) if (!k.includes('_')) gl.uniform1f(at['g' + k[0] + k.slice(1).toLowerCase()], v)
    gl.uniform3f(at.gSchatten, werte.SCHATTEN_R, werte.SCHATTEN_G, werte.SCHATTEN_B); gl.uniform3f(at.gLichter, werte.LICHTER_R, werte.LICHTER_G, werte.LICHTER_B)
    gl.uniform2f(at.gPixel, 1 / size[0], 1 / size[1]); gl.uniform2f(at.gKoernung, w / 32, h / 32); gl.uniform2f(at.gWurf, .37, .11)
    gl.uniform1f(at.gStufe, Math.log2(size[1] / 1080)); gl.uniform1f(at.gTeil, teil)
    gl.drawArrays(gl.TRIANGLES, 0, 3)
    if (to.width !== w || to.height !== h) { to.width = w; to.height = h }
    to.getContext('2d').drawImage(cv, 0, 0)
  }
  return {
    get broken() { return cv && !gl }, get ready() { return ready }, get aspect() { return size[0] / size[1] || 16 / 9 },
    load(url, shader, then) {
      if (src === url) return
      if (!cv && !begin(shader) || !gl) return
      src = url; ready = false
      const i = new Image()
      i.onload = () => {
        if (src !== url || !gl) return
        size = [i.naturalWidth, i.naturalHeight]
        gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, i)
        gl.texParameteri(gl.TEXTURE_2D, gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR)
        for (const s of [gl.TEXTURE_WRAP_S, gl.TEXTURE_WRAP_T]) gl.texParameteri(gl.TEXTURE_2D, s, gl.CLAMP_TO_EDGE)
        gl.generateMipmap(gl.TEXTURE_2D); ready = true; then()
      }
      i.onerror = () => { if (src === url) then(true) }
      i.src = url
    },
    show(to, look, strength, teil) {
      const w = Math.round(Math.min(to.clientWidth * Math.min(devicePixelRatio, 1.5), 1600)); if (!ready || !w) return
      draw(mixed(look.werte, strength), teil, w, Math.round(w / Optik.aspect), to)
    },
    thumb(to, look) { if (ready) draw(mixed(look.werte, look.id ? 100 : 0), look.id ? 0 : 1, 256, 144, to) },
    end() { if (gl) gl.getExtension('WEBGL_lose_context')?.loseContext(); gl = cv = null; src = ''; ready = false } // Speicher der Grafikkarte freigeben
  }
})()

// ---------- Grafik ----------
let B = null, gfxAt = 0, gfxKey = '', gfxN = 0, gfxT
const NOLOOK = { id: '', name: 'Original', text: 'So, wie das Spiel es zeichnet.' }
const looks = () => [{ ...NOLOOK, werte: B.looks[0].werte }, ...B.looks]
const CAPS = [0, 30, 40, 50, 60, 75, 90, 100, 120, 144, 165, 240]
const cut = () => ui.cut ?? 38
async function loadGfx() {
  const n = gfxN; gfxAt = Date.now()
  try { const v = await api('/api/grafik'); if (n === gfxN) { B = v; render() } } catch (e) { toast(e.message, true) }
}
function look(v, wait = 0) { // sofort zeigen, dann einstellen
  Object.assign(B.wahl, v); const n = ++gfxN
  clearTimeout(gfxT)
  gfxT = setTimeout(async () => {
    try { const r = await api('/api/grafik', B.wahl); if (n === gfxN) { B = r; render() } } catch (e) { toast(e.message, true); if (n === gfxN) { gfxN++; loadGfx() } }
  }, wait)
  render()
}
const stage = () => $('#g-pic')
function redraw() {
  if (!B || !Optik.ready || !stage()) return
  const l = looks().find(l => l.id === B.wahl.look)
  Optik.show(stage(), l, B.wahl.staerke, l.id ? cut() / 100 : 1)
}
const speed = d => d ? `<em title="Schnitt der letzten Fahrt, an vollen Stellen ${d.low}"><b>${d.avg}</b> FPS</em>` : ''
function grafik() {
  const R = '#page-grafik', key = [S.game.running, S.setup.csp, S.setup.root, S.mods.jobs.filter(j => j.results.some(r => r.kind === 'grafik')).map(j => j.id + j.state)].join()
  if (gfxKey !== key || Date.now() - gfxAt > (B?.dlss?.sucht ? 2000 : 20000)) { gfxKey = key; loadGfx() }
  if (!B || !B.ready) {
    paint(R, ['leer', !!B, B?.why], () => `<div class="page"><div class="head"><h2>Grafik</h2></div><p class="lead">${B ? esc(B.why) : 'Wird gelesen …'}</p>${B ? '<div class="panel solo"><div id="g-csp"></div></div>' : ''}</div>`)
    return B && gPatch()
  }
  const vr = /OCULUS|OPENVR/.test(B.anzeige.mode), no = vr ? 'vr' : !B.patch ? 'patch' : '', w = B.wahl
  paint(R, ['grafik', no], () => `<div class="page mods"><div class="head"><h2>Grafik</h2><div id="g-foto"></div></div><div class="two"><div class="scroll">
      <div id="g-look"><img id="g-raw" alt=""><canvas id="g-pic"></canvas><i class="cut"></i><input type="range" min="0" max="100" step="0.5" value="${cut()}" data-cut="1" aria-label="Vorher und nachher vergleichen"><span class="tag">Vorher</span><span class="tag">Nachher</span></div>
      <div id="g-shots"></div>
      ${no ? `<p class="soft pad">${no === 'vr' ? 'Mit VR-Brille gibt es keine Looks. Die Stufen rechts wirken auch dort.' : 'Looks und Himmel brauchen den Custom Shaders Patch.'}</p>` : ''}
      <div id="g-looks"></div>
      <div class="form"><div class="field"><span id="g-name"></span><div class="range"><input type="range" min="10" max="100" step="5" value="${w.staerke}" data-strong="1" aria-label="Stärke des Looks"><output></output></div></div><div id="g-kamera"></div></div>
      ${no ? '' : '<p class="soft under">Wirkt sofort, auch während du fährst.<span id="g-erst" hidden> Verwischen, Lampenschein und Nässe zeigt erst das Spiel, nicht das Bild hier oben.</span></p>'}
      <div id="g-himmel"></div>
      <div id="g-blick"></div>
      <div id="g-laune"></div>
      <div id="g-pack"></div>
    </div><div class="scroll"><div class="panel" id="g-side"><div id="g-fps"></div><h3>Stufe</h3><div class="grade" id="g-level"></div><div id="g-map"></div><div id="g-src"></div><div id="g-more"></div><div id="g-dlss"></div><div id="g-csp"></div><div id="g-undo"></div></div></div></div></div>`)

  // Bild und Looks
  const name = ui.shot !== undefined && (ui.shot === '' || B.shots.includes(ui.shot)) ? ui.shot : B.shots[0] || '', url = `/img/shot?w=1600&name=${encodeURIComponent(name)}`
  Optik.load(url, B.shader, bad => { if (bad && name) { ui.shot = ''; return render() } $('#g-look').style.setProperty('--a', Math.max(Optik.aspect, 16 / 9)); grafik.drawn = ''; render() })
  $('#g-look').classList.toggle('off', !w.look || !Optik.ready); $('#g-pic').hidden = !Optik.ready // bis dahin steht das Bild ohne Look da
  if ($('#g-raw').getAttribute('src') !== url) $('#g-raw').src = url
  paint('#g-shots', [B.shots, name], () => (B.shots.length ? `<div class="skins">${[...B.shots, ''].map(s => `<button data-shot="${esc(s)}" aria-pressed="${s === name}" aria-label="${s ? 'Screenshot ' + esc(s) : 'Beispielfoto'}"><img loading="lazy" alt="" src="/img/shot?w=160&name=${encodeURIComponent(s)}"></button>`).join('')}</div>` : '')
    + `<p class="soft">${name ? 'Dein Screenshot aus dem Spiel' : B.shots.length ? 'Beispielfoto' : 'Beispielfoto. Mach im Spiel mit F8 ein Bild, dann siehst du hier deins.'}</p>`)
  paint('#g-looks', B.looks.map(l => l.id), () => looks().map(l => `<button class="card" data-look="${l.id}" ${no ? 'disabled' : ''}><span class="pic"><canvas></canvas></span><b>${l.name}</b></button>`).join(''))
  press('#g-looks [data-look]', b => b.dataset.look === w.look)
  paint('#g-name', w.look, () => { const l = looks().find(l => l.id === w.look); return `${l.name}<small>${esc(l.text)}</small>` })
  gFoto(w, no); gKamera(w, no); gHimmel(w, no); gBlick(w, no); gLaune(); gPatch(); gDlss(w)
  shelf(w, no)
  const s = $('[data-strong]'); if (s !== document.activeElement) s.value = w.staerke; s.disabled = !w.look || !!no; fill(s); s.nextElementSibling.textContent = w.staerke + ' %'
  if (Optik.ready) {
    const now = JSON.stringify([url, w.look, w.staerke, stage().clientWidth])
    if (grafik.drawn !== now) { grafik.drawn = now; redraw() }
    if (grafik.thumbs !== url || !$('#g-looks canvas').dataset.ok) { grafik.thumbs = url; looks().forEach((l, i) => { const c = $$('#g-looks canvas')[i]; Optik.thumb(c, l); c.dataset.ok = 1 }) }
  }

  // Stufe und Bildrate
  const G = S.game, d = B.drives[w.stufe || 'eigen'], r = B.rat
  paint('#g-fps', [G.state === 'faehrt' && G.fps, d, r], () => G.state === 'faehrt' && G.fps ? `<div class="rate"><b>${G.fps}</b> FPS, gerade</div>`
    : d ? `<div class="rate"><b>${d.avg}</b> FPS auf der letzten Fahrt, an vollen Stellen <b>${d.low}</b></div><p class="soft">${esc(r.text)}</p>${r.stufe ? `<button class="btn ${r.good ? '' : 'hot'} wide" data-level="${r.stufe}" ${r.fsr >= 0 ? `data-fsr="${r.fsr}"` : ''}>${r.fsr >= 0 ? 'Hochrechnen auf ' + r.fsr + ' %' : `„${B.stufen.find(x => x.id === r.stufe).name}“ nehmen`}</button>` : ''}`
      : '<p class="soft">Der Launcher misst beim Fahren mit. Nach der ersten Fahrt steht hier, wie flüssig es lief und was hilft.</p>')
  paint('#g-map', [w.ohneSchoner, !!(w.stufe || w.look)], () => w.stufe || w.look ? `<div class="form">${sw('map', 'Große Maps flüssig halten', 'Nimmt nur Weitsicht, Bäume und Schatten etwas zurück. Nach der Fahrt wie vorher', !w.ohneSchoner, 'data-schoner')}</div>` : '')
  paint('#g-level', [w.stufe, B.passt, B.drives], () => [{ id: '', name: 'Deine eigene', text: 'Alles bleibt, wie du es eingestellt hast.' }, ...B.stufen].map(x => `<button data-level="${x.id}" aria-pressed="${x.id === w.stufe}"><b>${x.name}</b>${speed(B.drives[x.id || 'eigen'])}<small>${x.id === B.passt ? '<strong>Passt zu deinem PC.</strong> ' : ''}${esc(x.text)}</small></button>`).join(''))
  paint('#g-src', 1, () => '<p class="soft">Die Werte folgen der <button class="link" data-open="arc">FPS-Anleitung der ARC-Community</button>.</p>')
  const fsr = w.fsr >= 0 ? w.fsr : B.anzeige.fsr, cap = w.fps >= 0 ? w.fps : B.anzeige.fps, list = CAPS.includes(cap) ? CAPS : [...CAPS, cap].sort((a, b) => a - b), pc = B.pc
  paint('#g-more', [fsr, cap, B.anzeige.vsync, vr, B.patch, G.running], () => `${B.patch && !vr ? `<h3>Hochrechnen</h3>${seg('Hochrechnen', [[0, 'Aus'], [77, '77 %'], [67, '67 %'], [50, '50 %']], fsr, 'data-fsrset="1"')}<p class="soft">Zeichnet das Bild kleiner und schärft es wieder auf. Hilft, wenn die Grafikkarte bremst.</p>` : ''}
    <h3>Grenze</h3><select class="btn wide" id="g-cap" aria-label="Höchstens so viele FPS">${list.map(v => `<option value="${v}" ${v === cap ? 'selected' : ''}>${v ? v + ' FPS' : 'Keine'}</option>`).join('')}</select><p class="soft">Gleichmäßige 60 fahren sich besser als springende 90.${B.anzeige.vsync ? ' VSync ist an und bremst zusätzlich auf deinen Bildschirm.' : ''}</p>
    ${pc.gpu ? `<p class="soft">Dein PC: ${esc([pc.gpu + (pc.vram ? `, ${Math.round(pc.vram / 1024)} GB` : ''), pc.cpu, pc.ram && pc.ram + ' GB RAM'].filter(Boolean).join(', '))}</p>` : ''}${G.running ? '<p class="note">Stufe, Hochrechnen und Grenze gelten ab dem nächsten Start des Spiels.</p>' : ''}`)
  paint('#g-undo', B.undo, () => B.undo ? '<button class="btn ghost wide" data-act="gfxundo">Zurück wie vorher</button><p class="soft">Stellt alles im Spiel wieder so, wie es vor dem Launcher war.</p>' : '')
}
const FOTO = 'brutal', OWN = 'linkespur'
const cevFilter = () => B.saetze.find(x => x.id === 'cevitee').filter // leer, wenn CEVITEE nicht da ist
const satzAn = (x, w) => !x.fehlt.length && w.himmel === x.himmel && (x.id === 'cevitee' ? w.filter === x.filter : !cevFilter() || w.filter !== cevFilter())
const patchJob = () => S.mods.jobs.find(j => j.title.startsWith('Custom Shaders Patch '))
const loading = j => j && ['loading', 'queued', 'working'].includes(j.state)
function gFoto(w, no) { // ein Knopf für alles
  const j = patchJob(), on = w.look && w.look !== 'echt' && w.himmel === OWN && w.stufe ? w.look === FOTO ? 'Brutale Grafik' : 'Fotorealistisch' : B.saetze.find(x => satzAn(x, w))?.name, need = no === 'patch' || !B.regal.eigen, v = B.csp.gibt[0]
  paint('#g-foto', [no, on, need, loading(j) && [j.state, Math.round(j.done / 5e6)]], () => no === 'vr' ? ''
    : loading(j) ? `<span>Der Patch kommt gerade${j.total > 0 ? `, ${Math.min(100, Math.floor(j.done / j.total * 100))} %` : ''}</span>`
    : need ? `<span>Für Himmel und Looks fehlt der Custom Shaders Patch.</span><button class="btn hot" data-csp="${v.version}">Patch ${v.version} einbauen</button>`
    : on ? '<span class="an"><i class="lamp ok"></i>' + on + ' ist an</span>'
    : '<span>Filmkamera, Volumen-Wolken und die Stufe für deinen PC.</span><button class="btn hot" data-act="foto">Brutale Grafik einschalten</button>')
}
const kam = (v, wait) => look({ kamera: { ...B.wahl.kamera, ...v } }, wait)
function gKamera(w, no) { // Regler der Filmkamera, nur beim Look „Brutal“
  const k = w.kamera, drei = B.anzeige.mode === 'TRIPLE', an = !no && w.look === FOTO, ohne = (t, b = '') => `<div class="field fit"><span>Nur der einfache Filter<small>${t}</small></span>${b}</div>`
  paint('#g-kamera', [an, drei, w.himmel === OWN, B.regal.eigen, B.linse, S.game.running], () => !an ? ''
    : drei ? ohne('Verwischen, Lampenschein und nasse Straße gehen auf drei Bildschirmen nicht')
    : w.himmel !== OWN ? ohne('Verwischen, Lampenschein und nasse Straße kommen mit dem Himmel „Linke Spur“', B.regal.eigen && `<button class="btn small" data-sky="${OWN}">Himmel dazu</button>` || '')
    : `<div class="field"><span>Belichtung<small>Knapp ist filmisch, heller zeigt mehr</small></span><div class="range"><input type="range" min="-6" max="6" step="1" data-kam="hell" aria-label="Belichtung"><output></output></div></div>
        <div class="field"><span>Verwischen<small>Die Umgebung bei Tempo, dein Auto bleibt scharf</small></span><div class="range"><input type="range" min="0" max="150" step="10" data-kam="wisch" aria-label="Verwischen"><output></output></div></div>
        <div class="field"><span>Nasse Straße<small>Spiegelt Lichter und Autos</small></span><div class="seg" role="group" aria-label="Nasse Straße">${[['nie', 'Aus'], ['regen', 'Bei Regen'], ['immer', 'Immer']].map(([v, n]) => `<button data-nass="${v}">${n}</button>`).join('')}</div></div>
      ${B.linse && !S.game.running ? `<div class="field fit"><p class="note">${esc(B.linse)}</p><button class="btn small" data-act="himmel">Nochmal versuchen</button></div>` : ''}`)
  const erst = $('#g-erst'); if (erst) erst.hidden = !an || drei || w.himmel !== OWN
  const say = { hell: v => v ? (v > 0 ? '+' : '−') + (Math.abs(v) / 3).toFixed(1).replace('.', ',') : 'Normal', wisch: v => v ? v + ' %' : 'Aus' }
  $$('#g-kamera [data-kam]').forEach(s => { const n = s.dataset.kam; if (s !== document.activeElement) s.value = k[n]; fill(s); s.nextElementSibling.textContent = say[n](k[n]) })
  press('#g-kamera [data-nass]', b => b.dataset.nass === k.nass)
}
function gBlick(w, no) { // die zwei Ansichten im Spiel
  paint('#g-blick', no, () => no === 'patch' ? '' : '<h3>Blick</h3><div class="form">'
    + sw('hinten', 'Tiefe Kamera hinter dem Auto', 'Dicht dran, auf Dachhöhe, zieht in Kurven nach. Mit F1 schaltest du im Spiel dorthin', 0, 'data-blick')
    + (no === 'vr' ? '' : sw('kopf', 'Lebendiger Kopf im Cockpit', 'Schaut in die Kurve, nickt beim Bremsen und spürt die Straße', 0, 'data-blick'))
    + '</div><p class="soft under">Gilt ab dem nächsten Start des Spiels.</p>')
  $$('#g-blick [data-blick]').forEach(b => b.setAttribute('aria-checked', w.kamera[b.dataset.blick]))
}
function gHimmel(w, no) { // woher Sonne und Wolken kommen
  const { regal: r, saetze } = B, at = r.himmel.find(p => p.id.toLowerCase() === r.himmelAn.toLowerCase())
  paint('#g-himmel', [no, r, saetze, w.himmel, w.filter, B.wolken, S.game.running], () => {
    if (no === 'patch') return ''
    const row = (attr, on, name, text) => `<button ${attr} aria-pressed="${on}"><b>${esc(name)}</b><small>${text}</small></button>`, used = saetze.map(x => x.himmel)
    return `<h3>Himmel</h3><div class="grade two2">
      ${r.eigen ? row(`data-sky="${OWN}"`, w.himmel === OWN, 'Linke Spur', '<strong>Gratis.</strong> Echte Volumen-Wolken, so fein, wie deine Stufe es hergibt.') : '<div class="miss"><b>Linke Spur</b><small>Eigene Volumen-Wolken, gratis. Dafür muss der Custom Shaders Patch neuer sein.</small></div>'}
      ${saetze.map(x => x.fehlt.length ? `<div class="miss"><b>${x.name}</b><button class="btn small" data-open="tipp:${x.id}">Zur Seite</button><small>${x.text} ${x.id === 'pure' ? '' : 'Dir fehlt: ' + x.fehlt.join(', ') + '.'}</small></div>` : row(`data-satz="${x.id}"`, satzAn(x, w), x.name, x.text)).join('')}
      ${r.himmel.filter(p => !used.includes(p.id) && p.id !== at?.id).map(p => row(`data-sky="${esc(p.id)}"`, w.himmel === p.id, p.id === 'base' ? 'Einfach' : p.name, p.id === 'base' ? 'Die flachen Wolken aus dem Patch. Am schnellsten.' : p.pure ? 'Pure ohne LCS läuft flüssiger.' : 'Liegt in deinem Spielordner.')).join('')}
      ${row('data-sky=""', !w.himmel, 'Wie im Spiel', at && !w.himmel ? `Bleibt bei „${at.id === 'base' ? 'Einfach' : esc(at.name)}“.` : 'So, wie es vor dem Launcher war.')}</div>
      ${w.himmel === OWN && B.wolken && !S.game.running ? `<div class="sun"><p class="note">${esc(B.wolken)}</p><button class="btn small" data-act="himmel">Nochmal versuchen</button></div>` : `<p class="soft">Ein neuer Himmel ist ab dem nächsten Start des Spiels da.${w.himmel === OWN ? ' Fällt er aus, kommen von selbst die normalen Wolken.' : ''}</p>`}`
  })
}
function gLaune() {
  const s = live() ? S.live : cfg
  paint('#g-laune', [live(), moodKey(s)], () => `<h3>Stimmung</h3><p class="soft">Uhrzeit, Wetter und Look mit einem Klick. ${live() ? 'Dein Server stellt sich sofort um, für alle.' : 'Gilt, sobald du deinen Server startest.'} Fährst du bei Freunden, entscheidet deren Server.</p>` + moods(s))
}
function gPatch() { // der Custom Shaders Patch, direkt vom Ersteller
  const c = B.csp, j = patchJob(), on = loading(j)
  paint('#g-csp', [c, S.game.running, on ? [j.state, j.text, Math.round(j.done / 2e6)] : j?.state === 'error' && j.text], () => `<h3>Custom Shaders Patch</h3>
    <p class="soft">${c.da ? `Bei dir ist ${esc(c.da)}${c.alt ? '. Das ist zu alt, um auf Server zu kommen' : ''}.` : 'Fehlt bei dir. Ohne ihn geht online nichts.'} Gratis, kommt direkt von der <button class="link" data-open="csp">Seite des Erstellers</button>.</p>
    ${on ? `<div class="job"><div><b>${esc(j.title.slice(21))}</b><button class="btn small ghost" data-act="dismiss" data-id="${j.id}">Abbrechen</button></div><div class="bar ${j.total > 0 ? '' : 'idle'}"><i style="width:${j.total > 0 ? Math.min(100, j.done / j.total * 100) + '%' : ''}"></i></div><small>${j.state === 'loading' ? 'Wird geladen, ' + pace(j) : j.state === 'queued' ? 'Ist gleich dran' : 'Wird eingebaut'}</small></div>`
      : (j?.state === 'error' ? `<p class="note">${esc(j.text)}</p>` : '') + c.gibt.map(f => `<div class="ver"><b>${f.version}</b>${f.version === c.da ? '<span class="soft">Ist drin</span>' : `<button class="btn small" data-csp="${f.version}" ${S.game.running ? 'disabled' : ''}>Einbauen</button>`}<small>${esc(f.text)} ${size(f.size)}.</small></div>`).join('')
        + (c.zurueck ? `<button class="btn ghost wide" data-act="cspback" ${S.game.running ? 'disabled' : ''}>${c.vorher ? 'Zurück auf ' + esc(c.vorher) : 'Patch wieder entfernen'}</button>` : '')}
    ${S.game.running && !on ? '<p class="note">Geht erst, wenn das Spiel zu ist.</p>' : ''}`)
}
function gDlss(w) { // DLSS 5 rechnet der Shaders Patch selbst, mit NVIDIAs Datei
  const d = B.dlss, mode = B.anzeige.mode
  paint('#g-dlss', [d, mode, B.pc.gpu], () => {
    const why = !d.karte ? 'Wirkt nur mit einer RTX 50.' + (B.pc.gpu ? ` Deine Karte: ${esc(B.pc.gpu)}.` : '')
      : mode !== 'DEFAULT' ? 'Geht nur auf einem Bildschirm.' : !d.patch ? 'Braucht den Patch 0.3.1, siehe unten.' : ''
    return '<h3>DLSS 5</h3>' + (why ? `<p class="soft">${why}</p>` : '') + (d.datei
      ? why ? '<p class="soft">NVIDIAs Datei ist da.</p>' : `<div class="form">${sw('dlss', 'NVIDIAs KI-Grafik', 'Rechnet Licht und Material nach. Kostet viele FPS', w.dlss, 'data-dlssan')}</div><p class="soft">Gilt ab dem nächsten Start des Spiels. Feineinstellen kannst du im Spiel in der App „DLSS Neural Rendering“.</p>`
      : d.sucht ? '<p class="soft">Suche NVIDIAs Datei …</p>'
      : '<div class="dropzone">nvngx_dlssnr.dll hier ins Fenster ziehen</div><button class="btn wide" data-dlss="pick">Datei wählen</button>' + (d.karte && d.patch ? '<button class="btn ghost wide" data-dlss="suche">Nochmal suchen</button>' : '')
        + '<p class="soft">Nur NVIDIAs Original, das wird geprüft. Es liegt bei Spielen mit DLSS 5. Jeder Mitspieler legt seine eigene rein.</p>')
  })
  $('#g-dlss [data-dlssan]')?.setAttribute('aria-checked', !!w.dlss)
}
async function findDlss(pick) { const v = await run('/api/grafik/dlss', { pick }); if (v) { gfxN++; B = v; render() } }
function shelf(w, no) { // Filter aus dem Spielordner, dazu die Tipps der Community
  const { regal: r, tipps } = B, name = (l, id) => l.find(p => p.id.toLowerCase() === id.toLowerCase())?.name || id
  paint('#g-pack', [r, tipps, w.filter, w.himmel, !!w.look, no], () => {
    const f = r.filter.find(p => p.id === (w.filter || r.filterAn)), now = w.himmel || r.himmelAn, pure = /pure/i.test(now + name(r.himmel, now))
    const say = [f?.pure && !pure && `„${esc(f.name)}“ ist für den Himmel Pure gemacht. Ohne Pure stimmt die Helligkeit nicht.`, w.filter && w.look && 'Filter und Look färben beide. Wird es zu bunt, nimm oben „Original“ oder weniger Stärke.'].filter(Boolean)
    return `<h3>Filter der Community</h3>
      <div class="form"><div class="field"><span>Filter<small>Färbt das Bild im Spiel selbst. Bremst einer, nimm „default“</small></span><select class="btn wide" data-shelf="filter" aria-label="Filter" ${r.filter.length ? '' : 'disabled'}><option value="">${w.filter ? 'Wie vorher' : r.filterAn ? 'Bleibt: ' + esc(name(r.filter, r.filterAn)) : 'Wie im Spiel'}</option>${r.filter.map(p => `<option value="${esc(p.id)}" ${p.id === w.filter ? 'selected' : ''}>${esc(p.name)}</option>`).join('')}</select></div></div>${say.map(t => `<p class="note">${t}</p>`).join('')}
      <div class="tipps">${tipps.filter(t => !B.saetze.some(x => x.id === t.id)).map(t => `<div><b>${esc(t.name)}</b><small>${t.kind === 'himmel' ? 'Himmel' : 'Filter'}</small><p>${esc(t.text)}</p>${!t.da ? `<button class="btn small" data-open="tipp:${t.id}">${t.kind === 'filter' ? 'Holen' : 'Zur Seite'}</button>` : t.kind !== 'filter' ? '<span class="soft">Hast du</span>' : w.filter === t.paket ? '<span class="soft">Ist an</span>' : `<button class="btn small ghost" data-use="${esc(t.paket)}">Einschalten</button>`}</div>`).join('')}</div>
      <p class="soft">„Holen“ führt zum Ersteller. Nach dem Herunterladen einmal „Auswählen“ und importieren, dann ist der Filter an und der Look oben aus. Die meisten sind für Pure gemacht, und Pure kostet: ohne Pure schaltet sich nur „Modern“ von selbst ein.</p>`
  })
}
async function setPatch(version) { if (await run('/api/csp', { version }, 'Der Patch wird geladen und eingebaut') !== undefined && page !== 'grafik') go('grafik') }
new ResizeObserver(() => { if (B && page === 'grafik') redraw() }).observe(document.querySelector('#page-grafik'))
document.addEventListener('click', ev => {
  const b = ev.target.closest('button'), d = b?.dataset; if (d?.csp) return setPatch(d.csp); if (!B || !d) return
  if (d.look !== undefined) look({ look: d.look })
  else if (d.use) look({ filter: d.use, look: '' })
  else if (d.sky !== undefined) look({ himmel: d.sky, ...cevFilter() && B.wahl.filter === cevFilter() && { filter: '' } })
  else if (d.satz) { const x = B.saetze.find(x => x.id === d.satz); look({ himmel: x.himmel, filter: x.filter, ...x.id === 'cevitee' && { look: '' } }) }
  else if (d.level !== undefined) { const x = B.stufen.find(x => x.id === d.level); look({ stufe: d.level, fsr: d.fsr ? +d.fsr : x ? x.fsr : -1 }) }
  else if (d.fsrset) look({ fsr: +d.v })
  else if (d.dlssan) look({ dlss: !B.wahl.dlss })
  else if (d.schoner) look({ ohneSchoner: !B.wahl.ohneSchoner })
  else if (d.dlss) findDlss(d.dlss === 'pick')
  else if (d.nass) kam({ nass: d.nass })
  else if (d.blick) kam({ [d.blick]: !B.wahl.kamera[d.blick] })
  else if (d.shot !== undefined) { ui.shot = d.shot; render() }
})
document.addEventListener('input', ev => {
  const d = ev.target.dataset; if (!B) return
  if (d.cut) { ui.cut = +ev.target.value; $('#g-look').style.setProperty('--cut', ui.cut + '%'); redraw() }
  if (d.strong) look({ staerke: +ev.target.value }, 250)
  if (d.kam) kam({ [d.kam]: +ev.target.value }, 250)
})
document.addEventListener('change', ev => {
  if (ev.target.id === 'g-cap') look({ fps: +ev.target.value })
  if (ev.target.dataset.shelf) look({ [ev.target.dataset.shelf]: ev.target.value })
})
