// Die Autobahn oben auf der Seite „Himmel“. Sie zeigt, was eingestellt ist: Uhrzeit,
// Wetter, Verkehrsdichte und Gegenverkehr. Landschaft und Autos sind fertig gerechnete
// Bilder, hier werden sie nur übereinandergelegt. Läuft nur, wenn das Fenster im
// Vordergrund ist, damit das Spiel nebenher keine Bilder verliert.
const Scene = (() => {
  const cv = document.getElementById('scene'), g = cv.getContext('2d', { alpha: false })
  const calm = matchMedia('(prefers-reduced-motion: reduce)')
  const BREIT = 1760, HOCH = 270, FX = 880, FY = 122 // Maße der Bilder und ihr Fluchtpunkt
  let want = { minutes: 1350, weather: 'Clear', density: 3, twoWay: false, mode: 'traffic', running: false }
  let now = { minutes: 1350, wet: 0, fog: 0, snow: 0, cloud: 0, speed: .3 }, zeit = 0, last = 0, flash = 0
  let mass = 0, links = 0, oben = 0, B = 0, H = 0, T = null, alt = ''
  const rnd = (n => () => (n = (n * 16807) % 2147483647) / 2147483647)(77)
  const drops = Array.from({ length: 130 }, () => [rnd(), rnd(), .6 + rnd() * .8])
  const clamp = (x, a = 0, b = 1) => Math.max(a, Math.min(b, x)), smooth = (a, b, x) => (x = clamp((x - a) / (b - a))) * x * (3 - 2 * x)
  const near = (a, b, dt, k = 2.2) => a + (b - a) * Math.min(1, dt * k)

  // ---------- Bilder ----------
  const ZEIT = [[0, 'nacht'], [322, 'nacht'], [362, 'blau'], [404, 'gold'], [470, 'tag'], [1056, 'tag'], [1120, 'gold'], [1182, 'blau'], [1240, 'nacht'], [1440, 'nacht']]
  const TAG = { nacht: 0, blau: .2, gold: .9, tag: 1 }
  const bilder = {}
  function bild(n, laden = true) { // lädt erst, wenn es gebraucht wird
    let b = bilder[n]
    if (!b && laden) {
      b = bilder[n] = new Image(); b.fetchPriority = 'high'; b.src = `/himmel/spur/${n}.webp`
      b.onload = () => {
        if (n.endsWith('-autos')) { for (const x in bilder) if (x !== n && x.endsWith('-autos') && bilder[x].da) delete bilder[x]; b.teile = T.autos[n.slice(0, -6)]; b.planen = planen(b, n === 'gold-autos' || n === 'nacht-autos') } // groß, eins reicht
        b.da = true; alt = ''; calm.matches ? draw(0) : wake(400)
      }
    }
    return b?.da ? b : null
  }
  // Zwei weitere Planen für die Lastwagen. Bei Tag wird nur das Blau getauscht. Abends und
  // unter Laternen ist nichts mehr blau, da zählt die Höhe: alles über dem Fahrgestell, außer den Lampen.
  function planen(b, warm) {
    const l = b.teile.l['7.5'], w = Math.max(...l.map(p => p[3])), c = document.createElement('canvas'), y = []; let h = 0
    for (const p of l) { y.push(h); h += p[4] }
    c.width = w * 2; c.height = h; const x = c.getContext('2d', { willReadFrequently: true })
    const farben = warm ? [[.86, .24, .17], [.4, .56, .74]] : [[.86, .2, .17], [.97, .96, .93]]
    l.forEach((p, i) => {
      for (const n of [0, 1]) {
        x.drawImage(b, p[1], p[2], p[3], p[4], n * w, y[i], p[3], p[4])
        const d = x.getImageData(n * w, y[i], p[3], p[4]), a = d.data, f = farben[n], ho = p[6] - 3 * p[7], mx = p[5] - 10.5 * p[7]
        for (let j = 0, s = 0, z = 0; j < a.length; j += 4) {
          let k, m = a[j + 2] - (a[j + 2] - a[j]) * .25
          if (warm) { k = clamp((ho + 1.8 * Math.min(p[7], Math.max(0, (s - mx) / 9.25)) - z + 2) / 2) * clamp((130 - a[j] + a[j + 1] * 1.6) / 30); m = -1 } else k = Math.min(1, (a[j + 2] - a[j] - 5) / 26)
          if (k > 0) for (let q = 0; q < 3; q++) a[j + q] += ((m < 0 ? a[j + q] : m) * f[q] - a[j + q]) * k
          if (++s === p[3]) { s = 0; z++ }
        }
        x.putImageData(d, n * w, y[i])
      }
    })
    return { c, w, y }
  }
  fetch('/himmel/spur/spur.json').then(r => r.json()).then(t => { T = t; calm.matches ? draw(0) : wake(400) }).catch(() => {})
  const grund = document.createElement('canvas'), gg = grund.getContext('2d', { alpha: false })
  const probe = document.createElement('canvas'), gp = probe.getContext('2d') // hier bekommt ein Auto seinen Nebel, bevor es ins Bild kommt
  let hell = 1, gold = 0, satz = null, dunst = '', stand = false // stand: in „grund“ liegt schon ein Bild

  // Welche Bilder ein Zustand braucht, wie stark, und welcher Bogen mit Autos dazu passt.
  function licht(z) {
    let i = 0; while (ZEIT[i + 1][0] < z.minutes) i++
    const [m1, a] = ZEIT[i], [m2, b] = ZEIT[i + 1], t = a === b ? 0 : smooth(m1, m2, z.minutes), wet = smooth(.05, .5, z.wet)
    const hell = TAG[a] + (TAG[b] - TAG[a]) * t, gold = (a === 'gold' ? 1 - t : 0) + (b === 'gold' ? t : 0)
    const l = [[a, 1], [b, t], ['grau', hell * smooth(.5, .85, z.cloud)], ['nass', hell * wet], ['nachtnass', (1 - hell) * wet], ['schnee', hell * z.snow]].filter(x => x[1] > .01)
    l.splice(0, l.findLastIndex(x => x[1] > .99)) // was ganz verdeckt ist, wird weder geladen noch gemalt
    return { hell, gold, l, autos: (hell < .45 ? 'nacht' : z.cloud > .7 || z.snow > .5 ? 'grau' : gold > .5 ? 'gold' : 'tag') + '-autos' }
  }
  function hintergrund(l, ziel) { // geladen wird nur, was am Ende zu sehen ist, nicht was die Uhr beim Umstellen streift
    const k = l.map(x => x[0] + Math.round(x[1] * 60)).join()
    for (const x of ziel) bild(x[0])
    if (k === alt) return
    alt = k; gg.setTransform(mass, 0, 0, mass, -links * mass, -oben * mass)
    let leer = true; for (const [n, a] of l) { const b = bild(n, false); if (b) { gg.globalAlpha = leer ? 1 : a; gg.drawImage(b, 0, 0, BREIT, HOCH); leer = false } }
    gg.globalAlpha = 1
    if (leer) { if (stand) return; gg.fillStyle = '#16181b'; gg.fillRect(links, 0, BREIT, HOCH) }
    stand = !leer
    const s = gg.createLinearGradient(links, 0, links + 420, 0) // damit die Uhrzeit lesbar bleibt
    s.addColorStop(0, 'rgba(0,0,0,.5)'); s.addColorStop(1, 'rgba(0,0,0,0)'); gg.fillStyle = s; gg.fillRect(links, 0, 420, HOCH)
  }

  // ---------- Verkehr ----------
  // Ein Ort auf der Straße: Meter voraus, Meter quer, Höhe. Liefert Bildpunkt und Maßstab.
  function ort(s, u, h = 0) {
    if (s < 6) { const k = 900 / s; return [FX + k * (u + 3), FY + k * (3 - h), k] }
    const w = T.weg, n = w.length - 1, j = clamp(Math.floor(n * Math.log(s / w[0][0]) / Math.log(w[n][0] / w[0][0])), 0, n - 1)
    const a = w[j], b = w[j + 1], t = clamp((1 / s - 1 / a[0]) / (1 / b[0] - 1 / a[0]), -1, 1), m = i => a[i] + (b[i] - a[i]) * t
    return [m(1) + u * m(4), m(2) + u * m(5) - h * m(3), m(3)]
  }
  // Spur: Meter quer, Tempo, welche Bilder, wie viele Autos je Dichte. Gegenverkehr kommt
  // entgegen. Die äußeren zuerst: Wer weiter innen fährt, verdeckt immer die weiter außen.
  const LANG = 860, SPUREN = [
    { u: 7.5, v: 25, art: 'llbllb', zahl: [0, 4, 7, 10, 13] }, { u: 3.75, v: 37, art: 'bacbca', zahl: [0, 5, 9, 14, 22] }, { u: 0, v: 46, art: 'acaca', zahl: [0, 4, 8, 13, 20] },
    { u: -14.7, v: -27, als: -10.95, art: 'dde', zahl: [0, 3, 5, 8, 12] }, { u: -10.95, v: -36, art: 'edded', zahl: [0, 5, 9, 14, 20] }, { u: -7.2, v: -45, art: 'dede', zahl: [0, 4, 8, 13, 19] }
  ].map((l, n) => ({ ...l, als: String(l.als ?? l.u), wagen: Array.from({ length: 22 }, (_, i) => ({ o: (.13 * n + .37 + i * .618034) % 1 * LANG, q: (rnd() - .5) * .5, art: l.art[i % l.art.length], plane: (i * 5 + 1) % 3 })) }))
  const LAMPE = { a: [.72, .8], b: [.72, .8], c: [.86, .74], l: [.95, .93], d: [.66, .66], e: [.74, .62] } // quer, hoch
  const HALB = { a: 2.35, b: 2.35, c: 2.25, d: 2.35, e: 2.25, l: 6.8 } // halbe Länge

  function schein(r, farbe, mitte) {
    const c = document.createElement('canvas'), x = c.getContext('2d'); c.width = c.height = r * 2
    const q = x.createRadialGradient(r, r, 0, r, r, r); q.addColorStop(0, mitte); q.addColorStop(.1, `rgba(${farbe},.75)`); q.addColorStop(.35, `rgba(${farbe},.16)`); q.addColorStop(1, `rgba(${farbe},0)`)
    x.fillStyle = q; x.fillRect(0, 0, r * 2, r * 2); return c
  }
  const ROT = schein(32, '255,38,16', 'rgba(255,120,80,1)'), WEISS = schein(32, '255,236,206', 'rgba(255,255,250,1)')

  // s ist der Abstand zum nahen Ende: hinten bei der eigenen Richtung, vorn bei der anderen.
  function wagen(l, c, s, luft, weit) {
    const teile = satz.teile[c.art]?.[l.als]; if (!teile) return
    const u = l.u + c.q, [x, y, k] = ort(s, u), weg = s + HALB[c.art]
    const sicht = (luft ? Math.exp(-s / luft) : 1) * smooth(weit, weit * .85, s), eigen = l.v > 0, dunkel = 1 - hell, plane = c.art === 'l' && c.plane ? satz.planen : null
    if (k < .9 || sicht < .02) return
    const z0 = now.fog > .02 ? gp : g, kasten = [1e9, 1e9, -1e9, -1e9]
    const male = (von, sx, sy, sw, sh, x, y, w, h) => { z0.drawImage(von, sx, sy, sw, sh, x, y, w, h); [x, y, x + w, y + h].forEach((v, i) => { kasten[i] = i < 2 ? Math.min(kasten[i], v) : Math.max(kasten[i], v) }) }
    const zeig = (i, a) => {
      const p = teile[i], r = k / p[7], von = plane ? plane.c : satz, px = plane ? (c.plane - 1) * plane.w : p[1], py = plane ? plane.y[i] : p[2]; z0.globalAlpha = z0 === g ? a * sicht : a
      if (c.art !== 'l' || s > 80) return male(von, px, py, p[3], p[4], x - p[5] * r, y - p[6] * r, p[3] * r, p[4] * r)
      // Ein Lastwagen ist lang: Heck am Stück, die Seite in Streifen, jeder mit der Größe, die er dort hat.
      const nah = p[0] - HALB.l, f = p[7] * nah, mx = p[5] - p[7] * (l.u + 3), my = p[6] - p[7] * 3, quer = l.u + 1.75, n = 12, glatt = v => Math.round((v - links) * mass) / mass + links // ganze Pixel, sonst sieht man die Nähte
      let sx = Math.min(p[3], mx + f * quer / nah), [dx, dy, dk] = ort(s, u - 1.25), z = nah, rr = dk * z / f
      dx = glatt(dx)
      male(von, px + sx, py, p[3] - sx, p[4], dx, dy - (my + 3 * f / z) * rr, (p[3] - sx) * rr, p[4] * rr)
      for (let j = 1; j <= n + 1; j++) {
        const am = 13.6 * Math.min(1, j / n), z2 = nah + am, tx = j > n ? 0 : Math.max(0, mx + f * quer / z2), [ex, ey, ek] = ort(s + am, u - 1.25), r2 = ek * z2 / f, m = (rr + r2) / 2, br = sx - tx
        const ziel = j > n ? dx - br * r2 : glatt(ex), gm = (dy - (my + 3 * f / z) * rr + ey - (my + 3 * f / z2) * r2) / 2
        if (br > .01 && dx > ziel) male(von, px + tx, py, br, p[4], ziel, gm, dx - ziel, p[4] * m)
        sx = tx; dx = ziel; dy = ey; z = z2; rr = r2
      }
    }
    const [quer, hoch] = LAMPE[c.art], an = Math.max(smooth(.1, .7, dunkel), gold * .35, now.wet * .7, now.fog * .8), wet = smooth(.1, .5, now.wet)
    if (dunkel > .3 && s < 260) { // Licht auf der Straße, vor dem Auto
      const vorn = eigen ? s + 2 * HALB[c.art] : s, d = eigen ? 1 : -1, a = ort(Math.max(5, vorn + d * 3), u), b = ort(Math.max(5, vorn + d * 24), u)
      g.globalCompositeOperation = 'lighter'; g.globalAlpha = (eigen ? .2 : .3) * smooth(.3, .8, dunkel) * sicht
      const br = 5.4 * (a[2] + b[2]) / 2, ho = Math.max(4, Math.abs(a[1] - b[1]) * 1.5); g.drawImage(WEISS, (a[0] + b[0]) / 2 - br, (a[1] + b[1]) / 2 - ho / 2, br * 2, ho); g.globalCompositeOperation = 'source-over'
    }
    let i = 0; while (i < teile.length - 1 && teile[i + 1][0] <= weg) i++
    const t = i < teile.length - 1 ? clamp((Math.log(weg / teile[i][0]) / Math.log(teile[i + 1][0] / teile[i][0]) - .3) / .4) : 0 // zwischen zwei Blickwinkeln kurz überblenden
    if (t > 0) zeig(i + 1, Math.min(1, t * 2))
    if (t < 1) zeig(i, Math.min(1, 2 - t * 2))
    if (z0 !== g) { // erst einnebeln, dann einsetzen: So scheint nichts durch, was dahinter liegt
      const [x0, y0, x1, y1] = [clamp(Math.floor((kasten[0] - links) * mass) - 1, 0, B), clamp(Math.floor((kasten[1] - oben) * mass) - 1, 0, H), clamp(Math.ceil((kasten[2] - links) * mass) + 1, 0, B), clamp(Math.ceil((kasten[3] - oben) * mass) + 1, 0, H)]
      if (x1 > x0 && y1 > y0) {
        gp.setTransform(1, 0, 0, 1, 0, 0); gp.globalAlpha = 1; gp.globalCompositeOperation = 'source-atop'; gp.fillStyle = `rgba(${dunst},${1 - sicht})`; gp.fillRect(x0, y0, x1 - x0, y1 - y0); gp.globalCompositeOperation = 'source-over'
        g.globalAlpha = 1; g.drawImage(probe, x0, y0, x1 - x0, y1 - y0, links + x0 / mass, oben + y0 / mass, (x1 - x0) / mass, (y1 - y0) / mass); gp.clearRect(x0, y0, x1 - x0, y1 - y0)
      }
      gp.setTransform(mass, 0, 0, mass, -links * mass, -oben * mass)
    }
    if (an > .04) {
      const groesse = (eigen ? .62 : 1.05) * (1 + now.fog * .8 + wet * .4), bildchen = eigen ? ROT : WEISS
      g.globalCompositeOperation = 'lighter'
      for (const q of [-quer, quer]) {
        const [lx, ly, lk] = ort(s, u + q, hoch), r = Math.max(groesse * lk, eigen ? 1.7 : 2.6)
        g.globalAlpha = an * sicht * (eigen ? .8 : 1); g.drawImage(bildchen, lx - r, ly - r, r * 2, r * 2)
        if (wet > .05) { const w = Math.max(.24 * lk, .8), ho = Math.max(1.5 * lk, 3); g.globalAlpha = an * sicht * wet * .42; g.drawImage(bildchen, lx - w, ly + hoch * lk * .9, w * 2, ho) }
      }
      g.globalCompositeOperation = 'source-over'
    }
    g.globalAlpha = 1
  }

  function draw(dt) {
    if (!mass) return
    const w = want.weather, rain = { LightRain: .35, Rain: .7, HeavyRain: 1, Thunderstorm: 1 }[w] || 0
    let d = want.minutes - now.minutes; if (d > 720) d -= 1440; if (d < -720) d += 1440
    now.minutes = (now.minutes + d * Math.min(1, dt * 5) + 1440) % 1440
    const ziel = { minutes: want.minutes, wet: rain, snow: w === 'Snow' ? 1 : 0, cloud: { FewClouds: .25, ScatteredClouds: .5, BrokenClouds: .65, OvercastClouds: 1, Fog: 1, Mist: .7, Snow: 1 }[w] || (rain ? 1 : 0) }
    now.wet = near(now.wet, rain, dt); now.snow = near(now.snow, ziel.snow, dt); now.cloud = near(now.cloud, ziel.cloud, dt)
    now.fog = near(now.fog, w === 'Fog' ? 1 : w === 'Mist' ? .5 : 0, dt)
    now.speed = near(now.speed, want.running ? 1 : .3, dt, 1); zeit += dt * now.speed

    const jetzt = licht(now), dann = licht(ziel); hell = jetzt.hell; gold = jetzt.gold; hintergrund(jetzt.l, dann.l)
    g.setTransform(1, 0, 0, 1, 0, 0); g.globalAlpha = 1; g.drawImage(grund, 0, 0)
    g.setTransform(mass, 0, 0, mass, -links * mass, -oben * mass)
    let luft = now.wet > .05 ? 420 / now.wet : now.snow > .05 ? 380 / now.snow : 0
    if (now.fog > .02) { // Nebel: je weiter weg, desto dichter
      luft = 46 / Math.pow(now.fog, 1.7); const c = dunst = `${[205, 210, 214].map((v, i) => Math.round([40, 43, 50][i] + (v - [40, 43, 50][i]) * hell)).join()}`, q = g.createLinearGradient(0, 0, 0, HOCH)
      q.addColorStop(0, `rgba(${c},${.8 * smooth(0, .6, now.fog)})`); q.addColorStop(FY / HOCH, `rgba(${c},${.97 * smooth(0, .5, now.fog)})`)
      for (const y of [128, 134, 142, 154, 172, 200, 236, 270]) q.addColorStop(y / HOCH, `rgba(${c},${1 - Math.exp(-2700 / (y - FY) / luft)})`)
      g.fillStyle = q; g.fillRect(links, 0, BREIT, HOCH)
    }
    if (T) { const b = bild(dann.autos); satz = bild(jetzt.autos, false) || satz || b } // bis das neue Licht da ist, bleibt das alte
    if (satz) {
      const viel = want.mode === 'traffic', fahrt = zeit * .5
      if (probe.width !== B || probe.height !== H) { probe.width = B; probe.height = H }
      gp.setTransform(mass, 0, 0, mass, -links * mass, -oben * mass)
      for (const l of SPUREN) { // ohne Verkehr fahren vier Freunde in einer Gruppe voraus
        const hin = l.v > 0, zahl = viel ? hin || want.twoWay ? l.zahl[want.density] : 0 : hin && l.u < 7 ? 2 : 0, weit = hin ? T.weit.hin : T.weit.her
        l.wagen.slice(0, zahl).map((c, i) => [viel ? 4.4 + (((c.o + l.v * zeit) % LANG) + LANG) % LANG : 11 + i * 27 + (l.u ? 13 : 0) + Math.sin(fahrt + i * 2.1 + l.u) * 4, c]).filter(x => x[0] < weit).sort((a, b) => b[0] - a[0]).forEach(([s, c]) => wagen(l, c, s, luft, weit))
      }
    }
    const W = B / mass, O = oben, h = H / mass, X = links
    if (now.wet > .03) { g.strokeStyle = `rgba(214,226,238,${.26 * now.wet})`; g.lineWidth = .9; g.beginPath(); for (const p of drops) { p[1] = (p[1] + dt * 2.4 * p[2]) % 1; const x = X + p[0] * W, y = O + p[1] * h; g.moveTo(x, y); g.lineTo(x - 4, y + 22 * p[2]) } g.stroke() }
    if (now.snow > .03) { g.fillStyle = `rgba(255,255,255,${.8 * now.snow})`; for (const p of drops) { p[1] = (p[1] + dt * .16 * p[2]) % 1; g.beginPath(); g.arc(X + ((p[0] + Math.sin(p[1] * 9 + p[2] * 7) * .012) * W), O + p[1] * h, .7 + p[2] * .9, 0, 7); g.fill() } }
    if (w === 'Thunderstorm' && dt) { if (Math.random() < dt * .14) flash = 1; if (flash > .02) { g.fillStyle = `rgba(225,232,255,${flash * .3})`; g.fillRect(X, O, W, h); flash *= .84 } }
  }

  function size() {
    const r = cv.getBoundingClientRect(), k = Math.min(devicePixelRatio || 1, 1.5)
    if (!r.width) return void (mass = 0)
    B = grund.width = cv.width = Math.round(r.width * k); H = grund.height = cv.height = Math.round(r.height * k)
    mass = Math.max(H / HOCH, B / BREIT) // füllt immer die ganze Breite, sehr breite Fenster schneiden Himmel ab
    links = clamp(FX - B / mass * .52, 0, BREIT - B / mass); oben = (HOCH - H / mass) * .5
    alt = ''; stand = false; calm.matches ? still() : draw(0)
  }
  // Im Sparmodus bewegt sich das Bild nur kurz nach einer Änderung und steht dann.
  let eco = true, awake = 0, going = false
  const may = () => mass && !document.hidden && (document.hasFocus() || Scene.force) && (!eco || performance.now() < awake)
  function go() { if (!going && !calm.matches) { going = true; last = performance.now(); requestAnimationFrame(frame) } }
  function frame(t) {
    if (!may()) { going = false; return }
    requestAnimationFrame(frame)
    if (t - last < (eco ? 45 : 30)) return
    const dt = Math.min(.05, (t - last) / 1000); last = t
    draw(dt)
  }
  function wake(ms) { awake = Math.max(awake, performance.now() + ms); go() }
  function still() { const s = zeit; draw(9); zeit = s; flash = 0; draw(0) } // ein großer Schritt: alles ist gleich am Ziel
  new ResizeObserver(() => { const da = mass; size(); if (!da && mass) wake(900) }).observe(cv)
  return {
    force: false,
    set(v, light) {
      const old = JSON.stringify(want); want = { ...want, ...v }
      if (light !== undefined && light !== eco) { eco = light; wake(1) }
      if (old !== JSON.stringify(want)) { if (calm.matches) still(); else wake(2600) }
    },
    wake,
    begin() { size(); if (calm.matches) return; addEventListener('focus', () => wake(1200)); document.addEventListener('visibilitychange', go); wake(3500) }
  }
})()
Scene.begin()
