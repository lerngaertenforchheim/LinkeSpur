'use strict'
const $ = (s, r = document) => r.querySelector(s), $$ = (s, r = document) => [...r.querySelectorAll(s)]
const esc = v => String(v ?? '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]))
const num = n => Number(n).toLocaleString('de-DE'), pad = n => String(n).padStart(2, '0')
const clock = m => `${Math.floor(m / 60)}:${pad(m % 60)}`
const size = b => b >= 1073741824 ? (b / 1073741824).toFixed(1).replace('.', ',') + ' GB' : b >= 1048576 ? Math.round(b / 1048576) + ' MB' : b ? 'unter 1 MB' : ''
const many = (n, one, more) => `${num(n)} ${n === 1 ? one : more}`

const P = { // Icons, 24er Raster
  x: 'M6 6l12 12M18 6L6 18', back: 'M15 5l-7 7 7 7', play: 'M7 4l13 8-13 8z', copy: 'M9 9h11v11H9zM5 15H4V4h11v1', folder: 'M3 6h6l2 2h10v11H3z', out: 'M14 4h6v6M20 4l-9 9M18 14v6H4V6h6',
  car: 'M3 16v-4l3-1 3-4h7l3 4 2 1v4M3 16h18M7 18.5a2 2 0 100-4 2 2 0 000 4zM17 18.5a2 2 0 100-4 2 2 0 000 4z', road: 'M8 3L4 21M16 3l4 18M12 4v3M12 11v3M12 18v3',
  sun: 'M12 8a4 4 0 100 8 4 4 0 000-8M12 2v3M12 19v3M2 12h3M19 12h3M5 5l2 2M17 17l2 2M19 5l-2 2M7 17l-2 2', few: 'M8 5a4 4 0 014 3M8 1v1M2 8h1M3.5 3.5l.8.8M7 20h10a4 4 0 000-8 6 6 0 00-11-1 4.5 4.5 0 001 9z',
  cloud: 'M7 19h10a4.5 4.5 0 000-9 6 6 0 00-11.500 1A4 4 0 007 19z', grau: 'M6 16h11a4 4 0 000-8 5.5 5.5 0 00-10.500 1A3.500 3.500 0 006 16zM5 20h14', fog: 'M4 8h13M7 12h14M3 16h12M9 20h9', rain1: 'M7 14h10a4 4 0 000-8 6 6 0 00-11 1 3.500 3.500 0 001 7zM12 18v2',
  rain2: 'M7 14h10a4 4 0 000-8 6 6 0 00-11 1 3.500 3.500 0 001 7zM8 17l-1 3M12.500 17l-1 3M17 17l-1 3', rain3: 'M7 13h10a4 4 0 000-8 6 6 0 00-11 1 3.500 3.500 0 001 7zM7 16l-2 6M11 16l-2 6M15 16l-2 6M19 16l-2 6',
  bolt: 'M7 13h10a4 4 0 000-8 6 6 0 00-11 1 3.500 3.500 0 001 7zM13 14l-3 4h4l-3 4', snow: 'M12 3v18M4.200 7.500l15.600 9M19.800 7.500l-15.600 9M12 6l-2-2M12 6l2-2M12 18l-2 2M12 18l2 2',
  trash: 'M5 7h14M10 7V4h4v3M7 7l1 13h8l1-13', reload: 'M20 12a8 8 0 11-2.500-5.800M20 3v4h-4', plus: 'M12 5v14M5 12h14', minus: 'M5 12h14', send: 'M4 12l16-8-6 16-3-6z', check: 'M5 12.500l5 5 9-11'
}
const icon = n => `<svg class="i" viewBox="0 0 24 24" aria-hidden="true"><path d="${P[n]}"/></svg>`
const WX = [['Clear', 'Klar', 'sun'], ['FewClouds', 'Paar Wolken', 'few'], ['ScatteredClouds', 'Wolkig', 'cloud'], ['OvercastClouds', 'Bedeckt', 'grau'], ['Fog', 'Nebel', 'fog'], ['LightRain', 'Niesel', 'rain1'], ['Rain', 'Regen', 'rain2'], ['HeavyRain', 'Starkregen', 'rain3'], ['Thunderstorm', 'Gewitter', 'bolt'], ['Snow', 'Schnee', 'snow']]
const RAINY = ['LightRain', 'Rain', 'HeavyRain', 'Thunderstorm']
const wxOf = id => id === 'BrokenClouds' ? 'ScatteredClouds' : id // so heißt es in der Auswahl
const wx = id => (WX.find(w => w[0] === id) || ['', { BrokenClouds: 'Viele Wolken', Mist: 'Dunst' }[id] || id])[1]
const DENS = ['', 'Leer', 'Normal', 'Dicht', 'Feierabend']

let S = null, LIB = { cars: [], tracks: [] }, libN = -1, SITES = [], cfg = null, dirty = 0
let page = 'start', part = 'live', logN = 0, logLines = [], inviteAt = 0
const ui = { slot: null, slotQ: '', slotPS: 'all', fps: 'all', trackQ: '', trackF: 'all', carQ: '', carF: 'all', trafQ: '', setQ: '', shop: 'store', shopQ: '', shopF: 'Alle', car: '', garQ: '', big: null, step: 'car', tab: {}, more: {}, fcar: 'Alle', ftrack: 'Alle', qcar: '', qtrack: '', allCars: false, drv: -1, offers: [], ticks: {},
  ride: '', rideAt: 0, want: '', go: '', gone: '', again: null, last: {}, deaf: 0, tafF: null, tafM: '', tafA: '', tafW: '' } // ride, want und go: was danach von selbst weitergeht
const car = id => LIB.cars.find(c => c.id === id), track = id => LIB.tracks.find(t => t.id === id)
// Zwei Bereiche: „Fahren“ zum Mitspielen, „Hosten“ für den eigenen Server. Dazu Mods und Einstellungen.
const AREA = { start: 'start', home: 'drive', join: 'drive', board: 'drive', host: 'host', mods: 'mods', grafik: 'set', set: 'set', check: 'set' }
const layout = (t, l) => track(t)?.layouts.find(x => x.id === l)
const bots = l => !!l && (l.spline || !!l.offer?.line && !l.offer.skip) // notfalls lädt „Fahren“ die Traffic-Linie selbst
const garage = s => [...new Set([s.car, ...s.cars].filter(Boolean))] // dein Auto zuerst
const psZahl = t => +(String(t || '').replace(/(\d)\.(?=\d{3})/g, '$1').match(/\d+/)?.[0] || 0) // „800–1100 PS“ zählt als 800
const PS_STUFEN = [['all', 'Alle PS'], ['low', 'unter 250 PS'], ['mid', '250 bis 600 PS'], ['high', 'über 600 PS']]
const psVon = w => psZahl((w.specs || []).find(v => / PS$/.test(v))) // PS eines Mods im Katalog
const inStufe = (n, s) => s === 'all' || !!n && (s === 'low' ? n < 250 : s === 'high' ? n > 600 : n >= 250 && n <= 600)
// Die Reihenfolge in allen Autolisten: deutsche zuerst, davon die schärfsten. Kleiner steht weiter vorn.
// Lahmes (unter 200 PS, ohne großen Namen unter 250) kommt ganz ans Ende.
const DE_KERN = /\b(bmw|mercedes|amg|brabus|audi|porsche|alpina)\b/i, DE_AUCH = /\b(volkswagen|vw|opel)\b/i, TRAUM = /pagani|koenigsegg|bugatti|ferrari|lamborghini|mclaren/i
const SCHARF = /\b(m[1-8](\d\di)?|1 ?m|amg|brabus|rs( ?[2-7])?|stage ?\d|s[3-8]|r8|sls|slr|turbo|carrera gt|911|918|959|csl|gts|gti|golf r|black series|x[3-6] ?m|evo(lution)?)\b/i
const RENNAUTO = /\b(gt[234e](?! ?rs\b)r?|lmp\d?|lms|dtm|cup|formula|fw\d+|fx\/?\d+|f1|tcr|wrc|silhouette|racing|safety car|vln|stw|btcc)\b/i
function reihe(name, brand, ps) {
  const n = `${brand || ''} ${name}`, scharf = SCHARF.test(name)
  const land = DE_KERN.test(n) ? 0 : DE_AUCH.test(n) ? 1 : TRAUM.test(n) ? 2 : 3
  const art = RENNAUTO.test(name) ? 1 : scharf || land === 2 ? 0 : 2
  return (ps && ps < (scharf ? 200 : 250) ? 4e7 : 0) + land * 1e7 + art * 2e6 - Math.min(ps, 999999)
}
const reiheCar = c => reihe(c.name, c.brand, psZahl(c.power)), reiheWare = w => reihe(w.name, '', psVon(w))
const modell = n => ((n.match(/\b(m\d{3}[id]?|m[1-8]|c ?63|e ?63|rs ?\d|r8|911|190e|500e|a45|x[3-6] ?m|golf)\b/i)?.[0] || n) + (n.match(/\b([efg]\d\d|w\d{3})\b/i)?.[0] || '')).toLowerCase().replace(/ /g, '')
function einmal(list) { // in den Vorschlägen erst jedes Modell einmal, dann die weiteren Fassungen
  const n = {}
  return list.map(w => { const k = modell(w.name); return [n[k] = (n[k] || 0) + 1, w] }).sort((a, b) => a[0] - b[0]).map(x => x[1])
}
const bunt = list => [...einmal(list.filter(w => !owned(w))), ...list.filter(owned)] // Eigenes bleibt hinten
const live = () => S && S.status === 'running'
const busy = () => S && ['preparing', 'starting', 'stopping'].includes(S.status)

// ---------- Verbindung ----------
async function api(path, body) {
  const r = await fetch(path, body === undefined ? {} : { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
  const v = await r.json().catch(() => ({ error: 'Der Launcher hat nicht geantwortet.' }))
  if (!r.ok) throw new Error(v.error || 'Das hat nicht geklappt.')
  return v
}
async function run(path, body, ok) {
  try { const v = await api(path, body); if (ok) toast(ok); tick(); return v } catch (e) { toast(e.message, true) }
}
function toast(text, bad) {
  const box = $('#toasts'), same = [...box.children].find(x => x.textContent === text); if (same) same.remove()
  while (box.children.length > 1) box.firstChild.remove()
  const d = document.createElement('div'); d.className = 'toast' + (bad ? ' bad' : ''); d.textContent = text
  box.append(d); if (box.showPopover) { if (box.matches(':popover-open')) box.hidePopover(); box.showPopover() } // auch über offenen Datenblättern
  setTimeout(() => d.remove(), bad ? 7000 : 3200)
}
let timer, lost = 0
async function tick() {
  clearTimeout(timer)
  const back = document.hidden || !document.hasFocus() && !Scene.force // liegt hinter dem Spiel
  document.body.classList.toggle('idle', back)
  try {
    const n = await api('/api/state' + (back ? '?bg' : '')); lost = 0
    if (changeMe.open) n.driver = S.driver // noch nicht gespeichert
    S = n
    if (!dirty) cfg = n.settings; else S.settings = cfg
    if (n.libN !== libN) { LIB = await api('/api/library'); LIB.cars ||= []; LIB.tracks ||= []; libN = n.libN }
    if (S.status === 'preparing') { logLines = []; logN = 0 }
    if ($('#l-det')?.open) await readLog()
    follow(); render()
  } catch (e) { if (++lost === 3) toast(S?.neu.stand === 'startet' ? 'Der Launcher ist mit der anderen Version in einem neuen Fenster. Dieses hier kannst du schließen.' : 'Der Launcher antwortet nicht mehr. Bitte neu starten.', true) }
  timer = setTimeout(tick, document.hidden ? 8000 : back ? 4000 : cfg?.light ? 1500 : 1000)
}
async function readLog() {
  const more = await api('/api/log?after=' + logN)
  if (!more.length) return
  if (more[0].n < logN) logLines = []
  for (const l of more) { logLines.push(l); logN = l.n }
  logLines = logLines.slice(-250)
}
let saver
function change(v) { // sofort zeigen, kurz danach speichern
  Object.assign(cfg, v); S.settings = cfg; dirty++
  clearTimeout(saver)
  saver = setTimeout(save, 120)
  render()
}
async function save() {
  const mine = dirty
  try { const r = await api('/api/settings', cfg); if (mine === dirty) { cfg = S.settings = r.settings; S.plan = r.plan; dirty = 0 } } catch (e) { toast(e.message, true); dirty = 0 }
  render()
}

// ---------- Zeichnen ----------
const seen = new WeakMap()
function paint(el, key, html) { // nur neu bauen, wenn sich wirklich etwas geändert hat
  if (typeof el === 'string') el = $(el)
  key = JSON.stringify(key)
  if (!el || seen.get(el) === key) return false
  const on = document.activeElement, back = on?.tagName === 'BUTTON' && el.contains(on) && Object.entries(on.dataset).map(([k, v]) => `[data-${k}="${CSS.escape(v)}"]`).join('')
  seen.set(el, key); el.innerHTML = html(); $$('input[type=range]', el).forEach(fill)
  if (back) $('button' + back, el)?.focus({ preventScroll: true })
  return true
}
const empty = el => { el = $(el); if (el.firstChild) { el.textContent = ''; seen.delete(el) } }
const fill = i => i.style.setProperty('--p', (i.value - i.min) / (i.max - i.min) * 100 + '%')
const typing = el => el && el.contains(document.activeElement) && document.activeElement.matches('input[type=text],input[type=number]')

function render() {
  if (!S) return
  const area = AREA[page]
  document.body.dataset.page = page; document.body.classList.toggle('light', !!cfg.light)
  for (const p in AREA) $('#page-' + p).hidden = p !== page
  if (page !== 'grafik') Optik.end()
  if (page !== 'home') { empty('#flow'); empty('#hero') } // sonst gäbe es Einstellungen und Spurenanzeige doppelt
  if (page !== 'host') empty('#host-right')
  $('#areas').hidden = $('#nav').hidden = page === 'start'
  $$('#side [data-area]').forEach(b => b.dataset.area === area ? b.setAttribute('aria-current', 'page') : b.removeAttribute('aria-current'))
  const badge = (id, n, what) => { const b = $(id); b.hidden = !n; b.textContent = n || ''; b.title = n ? `${n} ${what}` : '' }
  badge('#nav-mods', S.mods.jobs.filter(j => ['loading', 'queued', 'working', 'choose'].includes(j.state)).length + S.mods.active, 'laden gerade oder warten auf dich')
  badge('#nav-check', checks().filter(c => c.state === 'bad').length, 'fehlt')
  offers(); nav(area); lane(); fresh(); steps()
  ;({ start: welcome, home, host, join, board, mods, grafik, set: setup, check })[page]()
  bar(); note(); big(); slotBox(); optikBox(); news()
}
function nav(area) { // links stehen immer nur die Punkte des Bereichs, in dem man ist
  const on = { drive: page, host: part, mods: ui.shop, set: page }[area], open = S.mods.jobs.filter(j => j.state === 'choose').length
  const list = { // Art, Ziel, Name, was eingestellt ist, Zahl daneben, Farbe
    drive: [['go', 'home', 'Losfahren'], ['go', 'join', 'Freunde', '', S.friends.filter(f => f.online || f.raum).length], ['go', 'board', 'Bestenliste']],
    host: summary().map(([id, v, miss]) => ['part', id, TAB[id], v, miss ? '!' : '', 'bad']),
    mods: [['shop', 'store', 'Store'], ['shop', 'cars', 'Autos'], ['shop', 'tracks', 'Maps'], ['shop', 'sites', 'Andere Seiten'], ['shop', 'import', 'Importieren', '', open]],
    set: [['go', 'grafik', 'Grafik'], ['go', 'set', 'Allgemein'], ['go', 'check', 'Check', '', checks().filter(c => c.state === 'bad').length, 'bad']]
  }[area] || []
  paint('#nav', [area, list, on], () => list.map(([k, v, t, sub, n, cls]) => `${v === 'ride' ? '<h4>Genauer einstellen</h4>' : ''}<button data-${k}="${v}" ${v === on ? 'aria-current="page"' : ''}><span>${t}</span>${sub ? `<small>${esc(sub)}</small>` : ''}${n ? `<i class="${cls || ''}">${n}</i>` : ''}</button>`).join(''))
}
function lane() {
  const n = S.live.players.length
  const [cls, t] = { stopped: ['', 'Server aus'], failed: ['bad', 'Server abgebrochen'], preparing: ['wait', 'Wird vorbereitet'], starting: ['wait', 'Server startet'], stopping: ['wait', 'Server wird beendet'], running: ['run', n ? `Server läuft, ${many(n, 'Fahrer', 'Fahrer')}` : 'Server läuft'] }[S.status]
  const share = S.sharing && (S.status === 'stopped' || S.status === 'failed') // Server aus, Freunde laden noch bei dir
  $('#lane').textContent = share ? 'Server aus, Freunde laden' : t; $('#lane').className = share ? 'wait' : cls
}

// ---------- Leiste unten ----------
const seg = (label, list, on, attr) => `<div class="seg" role="group" aria-label="${label}">${list.map(([v, n]) => `<button ${attr} data-v="${v}" aria-pressed="${v === on}">${n}</button>`).join('')}</div>`
const GRADE = [['full', 'Original', 'Alles wie vom Ersteller, braucht am meisten Platz'], ['mid', 'Ausgewogen', 'Sieht fast gleich aus, braucht deutlich weniger'], ['low', 'Sparsam', 'Für schwache PCs: kleine Texturen, wenige Lacke']]
const play = (act, text, small, more = '') => `<button class="play ${text.length > 11 ? text.length > 17 ? 'long' : 'mid' : ''}" data-act="${act}" ${more}><b>${esc(text)}</b>${small ? `<small>${esc(small)}</small>` : ''}</button>`
const work = (title, done, total, right, btn) => `<div class="work"><div><b>${esc(title)}</b>${btn}</div><div class="bar ${total > 0 ? '' : 'idle'}"><i style="width:${total > 0 ? Math.min(100, done / total * 100) + '%' : ''}"></i></div><small class="soft">${right}</small></div>`
function slot(el, to, k, v, pic, i) { // ein Feld und wohin es führt
  el = $(el); for (const x of ['go', 'to', 'act', 'part']) delete el.dataset[x]
  Object.assign(el.dataset, to)
  paint(el, [k, v, pic], () => `${pic ? `<img alt="" src="${pic}">` : `<i>${icon(i)}</i>`}<span><small>${k}</small><b>${esc(v)}</b></span>`)
}
function bar() { // nur da, wo man losfährt oder startet, und solange etwas läuft
  const on = page === 'host' || page === 'home' || AREA[page] === 'drive' && (busy() || inGame())
  $('#bar').classList.toggle('none', !on)
  $('#bar').classList.toggle('wiz', on && !!stepNow())
  if (on) page === 'host' ? hostBar() : driveBar()
}
function note() { // Meldungen über der Leiste, nur was gerade hilft
  const G = S.game, hosting = page === 'host', c = page === 'home' && car(mine()), a = S.active
  const block = live() || busy() || S.error === ui.gone ? [] : S.blocked, bad = S.status === 'failed' && S.error !== ui.gone && !block.length ? S.error : ''
  const pick = page === 'mods' && ui.shop === 'import' ? null : S.mods.jobs.find(j => j.state === 'choose'), sick = c && !busy() && !inGame() ? (facts(infoOf('car', c.id))?.notes || []).filter(n => n.bad) : []
  const soon = S.soon && (hosting || !S.follow) ? S.soon : null, fol = soon ? null : S.follow, same = x => a && x.track === a.track && x.layout === a.layout
  const changed = hosting && live() && S.changed && !S.soon ? same(cfg) ? 'Geändert. Das gilt erst nach einem Neustart, alle kommen von selbst zurück.' : `Neue Map: ${layout(cfg.track, cfg.layout)?.name || cfg.track}. Alle kommen von selbst mit.` : ''
  const shut = `<button class="btn small icon" data-act="okay" aria-label="Schließen">${icon('x')}</button>`, at = x => x ? ` <span data-at="${x}"></span>` : ''
  const [lobK, lob] = lobbyNote()
  paint('#note', [lobK, bad, block, hosting && live() && S.notice, G.why, pick?.id, sick, soon, fol, S.stay, S.crash, ui.last, changed], () => lob + (fol ? `<div class="go"><p><b>${esc(fol.name)}${at(fol.at)}</b> ${esc(fol.text)}</p><button class="btn" data-act="stay">Nicht mitkommen</button></div>` : '')
    + (S.crash && !busy() ? `<div class="why"><p><b>Assetto Corsa ist abgestürzt.</b> ${esc(S.crash)}</p>${ui.last.id && S.friends.some(f => f.id === ui.last.id && f.online) || !ui.last.id && live() ? '<button class="btn" data-act="rejoin">Nochmal fahren</button>' : ''}<button class="btn" data-act="stay">Okay</button></div>` : '')
    + (S.stay ? `<div class="why"><p><b>Du bist nicht mitgekommen.</b> ${esc(S.stay)}</p><button class="btn" data-act="stay">Okay</button></div>` : '')
    + (soon ? `<div class="go"><p><b>${same(soon) ? 'Neustart' : esc(soon.name)}${at(soon.at)}</b> ${soon.at ? 'Alle kommen von selbst mit.' : 'Wird vorbereitet. So lange fahrt ihr einfach weiter.'}</p><button class="btn" data-act="noswitch">Abbrechen</button></div>` : '')
    + (changed ? `<div class="go"><p>${esc(changed)}</p><button class="btn ghost" data-act="revert">Verwerfen</button><button class="btn" data-act="renew">${same(cfg) ? 'Jetzt übernehmen' : 'Jetzt wechseln'}</button></div>` : '')
    + sick.map(n => `<div class="why"><p><b>${esc(c.name)} gibt so kein Gas.</b> ${esc(n.text)}</p>${n.fix === 'csp' ? '<button class="btn" data-csp="0.3.1">Patch einbauen</button>' : `<button class="btn" data-toggle="${n.fix}">Erlauben</button>`}</div>`).join('') + (G.why ? `<div class="why"><p><b>Kein Gas?</b> ${esc(G.why)}</p></div>` : '')
    + (bad ? `<div class="err"><p>${esc(bad)}</p>${hosting ? '' : '<button class="btn" data-go="host" data-to="live">Zum Server</button>'}${shut}</div>` : '')
    + block.map(p => { const o = p.owners[0], kill = o && !o.system && !o.self; return `<div class="err"><p>Port ${p.port} ${portWhy(p)}</p>${kill ? `<button class="btn" data-kill="${o.pid}" data-v="${p.port}" data-name="${esc(o.name)}">Programm beenden</button>` : ''}<button class="btn" data-nextport="${p.which}">Anderen Port nehmen</button>${shut}</div>` }).join('')
    + (pick ? `<div><p>In „${esc(pick.title)}“ ${pick.count === 1 ? 'steckt 1 Mod' : `stecken ${pick.count} Mods`}. Such dir aus, was du haben willst.</p><button class="btn" data-go="mods" data-to="import">Auswählen</button></div>` : '')
    + (hosting && live() && S.notice ? `<div><p>${esc(S.notice)}</p></div>` : ''))
  $$('[data-at]').forEach(e => { const n = Math.ceil((e.dataset.at - Date.now()) / 1000); e.textContent = n > 0 ? `in ${n} s` : 'jetzt' })
}
const isMap = w => /tracks|autobahn|freeroam|touge/.test(w.kind)
const pace = j => j.state === 'loading' ? [j.total > 0 ? `${size(j.done) || '0 MB'} von ${size(j.total)}` : size(j.done), j.speed > 0 && size(j.speed) + ' pro Sekunde', j.left > 0 && 'noch ' + (j.left < 60 ? `${j.left} Sekunden` : many(Math.round(j.left / 60), 'Minute', 'Minuten'))].filter(Boolean).join(', ') : j.state === 'working' && j.total > 0 ? `${size(j.done) || '0 MB'} von ${size(j.total)}` : ''

function notFound(el) {
  paint(el, 'nf' + S.scanning, () => `<div class="empty" style="padding-top:18vh"><h2>Wo liegt Assetto Corsa?</h2><p>In den Steam-Ordnern war es nicht zu finden. Zeig dem Launcher den Ordner „assettocorsa“. In Steam: Rechtsklick auf das Spiel, Verwalten, Lokale Dateien durchsuchen.</p>
    <button class="btn hot" data-act="folder">${icon('folder')}Ordner auswählen</button><form class="inline" data-form="root" style="width:min(560px,100%)"><input type="text" name="path" placeholder="oder Pfad hier einfügen" aria-label="Pfad zu Assetto Corsa"><button class="btn">Übernehmen</button></form></div>`)
}

const card = (kind, id, img, map, name, sub, tag) => `<button class="card" data-${kind}="${esc(id)}"><span class="pic">${icon(kind === 'track' || kind === 'open' ? 'road' : 'car')}${img ? `<img loading="lazy" decoding="async" alt="" src="${img}">` : ''}${map ? `<img class="map" loading="lazy" alt="" src="${map}">` : ''}${tag || ''}</span><span class="t"><b>${esc(name)}</b><small>${esc(sub)}</small></span></button>`
const tile = (name, sub, pic, tag, map) => `<span class="pic">${icon('car')}${pic ? `<img loading="lazy" decoding="async" alt="" src="${pic}">` : ''}${map ? `<img class="map" loading="lazy" alt="" src="${map}">` : ''}${tag || ''}</span><span class="t"><b>${esc(name)}</b><small>${esc(sub)}</small></span>`
const hit = (q, ...f) => { const t = f.join(' ').toLowerCase(); return q.toLowerCase().split(/\s+/).every(w => t.includes(w)) }
const chips = (name, list, val) => `<div class="chips">${list.map(([v, t]) => `<button class="chip" data-chip="${name}" data-v="${v}" aria-pressed="${v === val}">${t}</button>`).join('')}</div>`
const find = (name, ph, cls = '') => `<input type="search" class="find ${cls}" data-find="${name}" value="${esc(ui[name])}" placeholder="${ph}" aria-label="${ph}">`
const head = (title, rest) => `<div class="head"><h2>${title}</h2>${rest || ''}</div>`
const press = (sel, on) => $$(sel).forEach(b => b.setAttribute('aria-pressed', on(b)))

// ---------- Datenblätter ----------
const FACTS = {}
function facts(path) { // einmal holen, dann aus dem Speicher
  const key = libN + path
  if (FACTS[key] === undefined) { FACTS[key] = null; api(path).then(v => FACTS[key] = v, e => FACTS[key] = { rows: [], tags: [], text: e.message, skins: [], bad: true }).then(render) }
  return FACTS[key]
}
const infoOf = (kind, id, lay) => `/api/info/${kind}/${encodeURIComponent(id)}?${kind === 'car' ? `x=${+cfg.extPhysics}${+cfg.autoClutch}` : 'layout=' + encodeURIComponent(lay || '')}`
// Balken wie im Rennspiel, länger ist immer besser: [Datenblatt-Zeile, Anteil am vollen Balken, was er zeigt, Titel]
// Die Grenzen liegen so hoch, dass auch starke Autos sich noch unterscheiden.
const BARS = [['Leistung', v => v / 1200, 'Voll ab 1200 PS'], ['Höchsttempo', v => (v - 100) / 350, 'Leer bei 100, voll ab 450 km/h', 'Tempo'],
  ['0 auf 100', v => 2 / v, 'Voll bis 2 s'], ['0 auf 96', v => 2 / v, 'Voll bis 2 s'], ['Drehmoment', v => v / 1400, 'Voll ab 1400 Nm'], ['Gewicht', v => 600 / v, 'Voll bis 600 kg', 'Leichtbau']]
const amount = s => { const t = String(s).match(/\d[\d.,]*/)?.[0] || ''; return +(/^\d{1,3}([.,]\d{3})+$/.test(t) ? t.replace(/[.,]/g, '') : t.replace(',', '.')) || 0 }
function bars(list) { // die Balken und die Zeilen, die als Text bleiben
  const used = new Set(), html = BARS.map(([key, share, full, title = key]) => {
    const row = list.find(r => r[0] === key), v = row ? amount(row[1]) : 0
    if (!(v > 0)) return ''
    used.add(row)
    const pct = Math.max(1, Math.round(Math.min(1, share(v)) * 10)) * 10
    return `<span>${title}</span><i style="--v:${pct}%" role="meter" aria-label="${title}" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${pct}" aria-valuetext="${esc(row[1])}" title="${full}"></i><b>${esc(row[1])}</b>`
  }).join('')
  return [html && `<div class="bars">${html}</div>`, list.filter(r => !used.has(r))]
}
const rows = (list, n = 99) => `<dl>${list.slice(0, n).map(([k, v]) => `<div><dt>${esc(k)}</dt><dd>${esc(v)}</dd></div>`).join('')}</dl>`
const libPic = (kind, id, lay, skin, w) => `/img/${kind}/${encodeURIComponent(id)}?w=${w}${kind === 'track' ? '&layout=' + encodeURIComponent(lay) : skin ? '&skin=' + encodeURIComponent(skin) : ''}`
const skinRow = (id, list, on) => list.length > 1 ? `<div class="skins">${list.map((k, n) => `<button data-skin="${esc(k.id)}" title="${esc(k.name)}" aria-label="${esc(k.name)}" aria-pressed="${on ? k.id === on : !n}"><img loading="lazy" decoding="async" alt="" src="${libPic('car', id, '', k.id, 360)}"></button>`).join('')}</div>` : ''
function showcase(kind, id, lay, extra) { // das gewählte Auto oder die gewählte Map groß über der Liste
  const c = kind === 'car' ? car(id) : track(id), l = kind === 'track' && c?.layouts.find(x => x.id === lay)
  if (!c || kind === 'track' && !l) return paint('#show', 0, () => '')
  if (ui.skinOf !== id) { ui.skinOf = id; ui.skin = '' }
  if (kind === 'car' && id === cfg.car && cfg.skin) ui.skin = cfg.skin
  const f = facts(infoOf(kind, id, lay)), more = extra()
  const [meter, rest] = bars(f?.rows || [])
  paint('#show', [kind, id, lay, ui.skin, more, !!f, libN], () => `<div class="sheet" data-kind="${kind}" data-id="${esc(id)}" data-layout="${esc(lay)}"><button class="shot" data-act="full" aria-label="Groß ansehen">${icon(kind === 'track' ? 'road' : 'car')}${(l || c).pic ? `<img decoding="async" alt="" src="${libPic(kind, id, lay, ui.skin, 960)}">` : ''}${l?.map ? `<img class="map" alt="" src="/img/map/${encodeURIComponent(id)}?layout=${encodeURIComponent(lay)}">` : ''}</button>
    <div class="facts"><div class="top"><h3>${esc(l ? l.name : c.name)}</h3>${kind === 'car' ? more : ''}</div>${kind === 'track' ? more : ''}${meter}${f ? rows(rest, meter ? 3 : 6) : ''}${f && kind === 'car' ? skinRow(id, f.skins.slice(0, 16), ui.skin) : ''}${l ? '<div id="way"></div>' : ''}${f?.text && !(kind === 'car' && f.skins.length > 1) && !l ? `<p>${esc(f.text)}</p>` : ''}</div></div>`)
}
function big() { // alles über ein Auto oder eine Map, installiert oder im Katalog
  const d = $('#big'), b = ui.big
  if (!b) { if (d.open) d.close(); return }
  const shop = b.src === 'shop'
  const it = shop ? shopList(b.kind)?.find(w => w.id === b.id) : b.kind === 'car' ? car(b.id) : track(b.id), l = !shop && b.kind === 'track' && it?.layouts.find(x => x.id === b.layout)
  if (!it) { ui.big = null; return }
  const f = facts(shop ? `/api/katalog/${b.kind}/${encodeURIComponent(b.id)}` : infoOf(b.kind, b.id, b.layout))
  const w = shop && f?.specs ? f : it, [meter, rest] = bars(shop ? factsOf(w) : f?.rows || []) // die Einzelseite weiß oft mehr als die Liste
  const src = shop ? `/img/shop-${b.kind}/${encodeURIComponent(b.id)}?w=960&n=${b.n}` : (l || it).pic ? libPic(b.kind, b.id, b.layout, b.skin, 960) : ''
  const st = shop && stock(it), chosen = b.kind === 'car' && !shop && garage(cfg).includes(b.id)
  const picking = page === 'home' && ui.step === 'car'
  paint(d, [b, !!f, st, chosen, libN, picking], () => `<div class="full"><div class="left"><div class="shot">${src ? `<img alt="" src="${src}">` : icon('car')}${l?.map ? `<img class="map" alt="" src="/img/map/${encodeURIComponent(b.id)}?layout=${encodeURIComponent(b.layout)}">` : ''}</div>
    ${shop && f?.pics > 1 ? `<div class="skins">${Array.from({ length: f.pics }, (_, n) => `<button data-n="${n + 1}" aria-label="Bild ${n + 1}" aria-pressed="${b.n === n + 1}"><img loading="lazy" alt="" src="/img/shop-${b.kind}/${encodeURIComponent(b.id)}?w=360&n=${n + 1}"></button>`).join('')}</div>` : ''}${f?.skins ? skinRow(b.id, f.skins, b.skin) : ''}
    ${f?.notes?.length ? `<div class="notes">${f.notes.map(n => `<p class="${n.bad ? 'bad' : ''}">${esc(n.text)}</p>`).join('')}</div>` : ''}${(f?.tags || it.tags)?.length ? `<div class="chips">${(shop ? it.tags : f.tags).map(t => `<span class="mark">${esc(t)}</span>`).join('')}</div>` : ''}<p class="long">${f ? esc(f.text) : 'Wird geladen …'}</p></div>
    <div class="facts"><div class="top"><h2>${esc(l ? l.name : it.name)}</h2><button class="btn icon ghost" data-act="close" aria-label="Schließen">${icon('x')}</button></div>${meter}${meter && shop && w.note ? `<small class="soft">${esc(w.note)}</small>` : ''}${rows(rest)}
      ${shop ? `<button class="btn hot wide" data-act="order" data-kind="${b.kind}" data-id="${esc(b.id)}" ${['Laden', 'Zur Seite'].includes(st) ? '' : 'disabled'}>${st === 'Zur Seite' ? `Bei ${esc(f?.host || 'der Seite')} holen` : st}</button>${st === 'Zur Seite' ? '<small class="soft">Dieser Mod liegt beim Ersteller. Dort auf Download klicken, installiert wird von selbst.</small>' : ''}<small class="soft">${b.kind === 'geil' ? 'Von Linke Spur ausgesucht' : 'Aus dem Katalog von ' + (b.kind.startsWith('arc-') ? 'Arcmite Collective' : 'assettocorsa.club')}</small>` : b.kind === 'car' ? `<button class="btn hot wide" data-act="${picking ? 'take' : 'fahr'}" data-id="${esc(b.id)}">${picking ? 'Dieses Auto nehmen' : 'Fahren'}</button>${b.id === cfg.car ? '' : `<button class="btn wide" data-pick="${esc(b.id)}">${chosen ? icon('check') + 'Steht für alle auf dem Server' : 'Für alle auf den Server stellen'}</button>`}` : ''}</div></div>`)
  if (!d.open) d.showModal()
}

// ---------- Stellplätze: ein Auto für einen Platz auf dem Server aussuchen ----------
const setGarage = ids => change({ car: ids[0] || '', cars: ids.slice(1), ...ids[0] !== cfg.car && { skin: '' } })
function optikBox() { // vor dem Fahren: Grafik anders als beim Gastgeber, oder das Bild würde weiß
  const d = $('#optik'), q = ui.optik
  if (!q) { if (d.open) d.close(); return }
  const andere = q.anders?.length
  paint(d, q, () => `<div class="optik"><h2>${andere ? 'Beim Gastgeber sieht es anders aus' : 'So würde dein Bild weiß'}</h2>
    ${q.weiss ? `<p class="warn">${esc(q.weiss)}</p>` : ''}
    ${andere ? `<table><tr><td></td><th>Gastgeber</th><th>Du</th></tr>${q.anders.map(x => `<tr><th>${esc(x.was)}</th><td>${esc(x.host)}</td><td>${esc(x.ich)}</td></tr>`).join('')}</table>
    <p class="soft">Himmel, Filter und Look hat jeder PC für sich. Ihr könnt auch verschieden fahren. Uhrzeit und Wetter kommen vom Server und sind bei allen gleich.</p>` : ''}
    ${q.fehlt?.length ? `<p class="soft">Dir fehlt: ${esc(q.fehlt.join(', '))}. Übernommen wird der Rest.</p>` : ''}
    <div class="chips">${andere ? `<button class="btn hot" data-optik="host">Wie beim Gastgeber</button><button class="btn" data-optik="eigen">${q.weiss ? 'Meine behalten und reparieren' : 'Meine behalten'}</button>` : '<button class="btn hot" data-optik="eigen">Reparieren und fahren</button><button class="btn" data-optik="so">Trotzdem so</button>'}<button class="btn ghost" data-optik="">Abbrechen</button></div></div>`)
  if (!d.open) d.showModal()
}
function slotBox() {
  const d = $('#slot'), o = ui.slot
  if (!o || page !== 'host') { ui.slot = null; if (d.open) d.close(); return }
  const ids = garage(cfg), i = o.i === 'new' ? ids.length : o.i
  paint(d, ['slot', o.i === 'new'], () => `<div class="pick"><header><h2></h2><button class="btn icon ghost" data-act="slotclose" aria-label="Schließen">${icon('x')}</button></header>
    <div class="tools">${find('slotQ', 'Auto suchen', 'long')}<div id="slotps"></div></div><ol class="slots choose" id="slotlist"></ol>${o.i === 'new' ? '<button class="btn hot wide" data-act="slotclose">Fertig</button>' : ''}</div>`)
  $('h2', d).textContent = `Platz ${i + 1}: ${i < ids.length ? 'anderes Auto' : 'Auto dazu'}`
  paint('#slotps', ui.slotPS, () => chips('slotPS', PS_STUFEN, ui.slotPS))
  const list = LIB.cars.filter(c => !c.traffic && inStufe(psZahl(c.power), ui.slotPS) && hit(ui.slotQ, c.name, c.brand, c.id, c.class)).sort((a, b) => reiheCar(a) - reiheCar(b) || a.name.localeCompare(b.name))
  paint('#slotlist', [libN, ui.slotQ, ui.slotPS, ids, i], () => list.map(c => {
    const at = ids.indexOf(c.id)
    return `<li><button data-choose="${esc(c.id)}" ${at >= 0 && at !== i ? 'disabled' : ''} ${at === i ? 'aria-current="true"' : ''}><span class="pic">${icon('car')}${c.pic ? `<img loading="lazy" decoding="async" alt="" src="${myPic(c.id, 360)}">` : ''}</span><span class="what"><b>${esc(c.name)}</b><small>${esc(specs(c))}</small></span><span class="where">${at >= 0 ? 'Platz ' + (at + 1) : ''}</span></button></li>`
  }).join('') || `<li class="soft">Nichts gefunden.</li>`)
  if (!d.open) d.showModal()
}
function putSlot(id) {
  const o = ui.slot, ids = garage(cfg)
  if (!o || !car(id)) return
  const i = o.i === 'new' ? ids.length : o.i
  if (ids.includes(id) && ids[i] !== id) return
  ids[i] = id
  if (o.i !== 'new') ui.slot = null
  setGarage(ids)
}

// ---------- Mods ----------
const RES = { new: 'installiert', replaced: 'ersetzt, alte Version gesichert', added: 'ergänzt', exists: 'hast du schon', incomplete: 'gehört zu einem Mod, den du nicht hast', unassigned: 'wartet auf eine Map' }
const KIND = { car: 'Auto', track: 'Map', spline: 'Traffic-Linie', config: 'Lichter und Effekte', grafik: 'Grafik', patch: 'Shaders Patch' }
const SHOP = {}
function shopList(kind) { // Liste aus dem Katalog, null solange geladen wird
  if (SHOP[kind] === undefined) { SHOP[kind] = null; api('/api/katalog/' + kind).then(v => SHOP[kind] = v, e => SHOP[kind] = e.message).then(render) }
  return Array.isArray(SHOP[kind]) ? SHOP[kind] : null
}
const ORDER = [/PS$/, /Nm$/, /kg$/, /km\/h$/], sorted = w => [...w.specs].sort((a, b) => (ORDER.findIndex(x => x.test(a)) + 9) % 9 - (ORDER.findIndex(x => x.test(b)) + 9) % 9)
const wareLine = w => [w.year, ...sorted(w).filter(v => !/( s| bis 96)$/.test(v)), w.country, w.by && 'von ' + w.by].filter(Boolean).join(', ') || w.tags.join(', ') || w.version
const priceTag = w => w.price ? `<span class="tag warn">${w.price === 'Paid' ? 'Kostet Geld' : esc(w.price.replace('Under $', 'Unter ') + (w.price.startsWith('Under') ? ' $' : ''))}</span>` : ''
const factName = v => /PS$/.test(v) ? 'Leistung' : /Nm$/.test(v) ? 'Drehmoment' : /kg$/.test(v) ? 'Gewicht' : /km\/h$/.test(v) ? 'Höchsttempo' : / s$/.test(v) ? '0 auf 100' : /bis 96$/.test(v) ? '0 auf 96' : /Varianten$/.test(v) ? 'Varianten' : 'Länge'
const factsOf = w => [...sorted(w).map(v => [factName(v), v.replace(/ Varianten| bis 96/, '')]), w.year && ['Baujahr', w.year], w.country && [w.kind.startsWith('arc-') ? 'Marke' : 'Land', w.country], w.by && ['Mod von', w.by], w.price && ['Preis', w.price === 'Paid' ? 'kostet Geld' : w.price], w.version && ['Version', w.version], w.likes && ['Gefällt', num(w.likes)]].filter(Boolean)
const FILTER = { // Name, Liste bei Arcmite, Suchmuster für die übrigen Mods
  tracks: [['Alle'], ['1 Klick'], ['Autobahn', 'autobahn', /highway|autobahn|motorway|freeway/i], ['Freeroam', 'freeroam'], ['Touge', 'touge', /touge|akina|haruna|irohazaka|usui|happogahara/i], ['Rundkurs'], ['Von A nach B'], ['Bergstrecke'], ['Drift'], ['Stadt'], ['Vollgas'], ['Rallye']],
  cars: [['Alle'], ['1 Klick'], ['Hypercars', 'hypercars', /koenigsegg|bugatti|pagani|laferrari|enzo|mclaren|diablo/i], ...['BMW', 'Audi', 'Porsche', 'Mercedes', 'Ferrari', 'Pagani', 'Lamborghini', 'McLaren', 'Nissan', 'Toyota', 'Honda', 'Mazda', 'Ford', 'Volkswagen'].map(n => [n, n.toLowerCase(), new RegExp(n === 'Porsche' ? 'porsche|996' : n, 'i')])]
}
const mehrAutos = () => `<div class="site"><b>Noch viel mehr Autos: VOSAN</b><p class="soft">Dort nach Leistung filtern und „Direct Download“ klicken, installiert wird von selbst.</p><div class="chips"><button class="btn small" data-open="vosan" data-kind="cars">VOSAN öffnen</button></div></div>`
function goods() { // die gerade gefilterten Mods aus beiden Quellen, null solange geladen wird
  const [name, arc, re] = FILTER[ui.shop].find(f => f[0] === ui.shopF) || ['Alle'], cars = ui.shop === 'cars', keys = [ui.shop, ...arc ? ['arc-' + arc] : cars ? ['arc-free'] : []] // ohne Marke: alle freien Autos
  const own = ui.shop === 'cars' ? (shopList('geil'), SHOP.geil) : [] // das Schaufenster zählt bei den Autos mit
  keys.forEach(shopList)
  const got = keys.map(k => SHOP[k])
  if (got.includes(null) || !own) return null
  if (got.every(v => typeof v === 'string')) return got[0]
  const fits = w => name === 'Alle' || (name === '1 Klick' ? w.direct : re?.test(w.name) || w.tags.includes(name))
  const stark = w => !cars || inStufe(psVon(w), ui.fps), vorn = (a, b) => cars ? reiheWare(a) - reiheWare(b) : 0
  const base = [own, got[0]].filter(Array.isArray).flat().filter(fits), more = (Array.isArray(got[1]) ? got[1] : []).filter(arc ? () => true : fits)
  const seen = new Set(), rank = w => w.direct ? 0 : w.price ? 3 : w.kind === 'geil' || w.kind.startsWith('arc-') ? 1 : 2
  const out = [...base, ...more].filter(w => !seen.has(bare(w.name)) && seen.add(bare(w.name)) && hit(ui.shopQ, w.name, w.country, w.by, w.year, ...w.tags)).filter(stark).sort((a, b) => owned(a) - owned(b) || vorn(a, b) || rank(a) - rank(b))
  return name === 'Hypercars' ? out.sort((a, b) => (posh(a) + 99) % 99 - (posh(b) + 99) % 99 || rank(a) - rank(b)) : cars ? bunt(out) : out
}
const words = t => t.toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '').split(/[^a-z0-9]+/).filter(Boolean), bare = t => words(t).join('')
let own = [-1, [], new Map()]
function owned(w) { // steckt jedes Wort des Katalognamens in einem installierten Namen, ist er da
  if (own[0] !== libN) own = [libN, [...LIB.cars.map(c => ['cars', new Set(words(c.brand + ' ' + c.name + ' ' + c.id))]), ...LIB.tracks.map(t => ['tracks', new Set(words([t.name, t.id, ...t.layouts.map(l => l.name)].join(' ')))])], new Map()]
  const kind = /tracks|autobahn|freeroam|touge/.test(w.kind) ? 'tracks' : 'cars', key = kind + w.name
  if (!own[2].has(key)) { const n = words(w.name); own[2].set(key, n.length > 1 && own[1].some(([k, s]) => k === kind && n.every(x => s.has(x))) || own[1].some(([k, s]) => k === kind && n.length === 1 && s.has(n[0]) && s.size < 5)) }
  return own[2].get(key)
}
function stock(w) { // was der Ladeknopf gerade sagt
  const j = S.mods.jobs.find(j => j.title === w.name)
  if (j?.state === 'loading') return j.total > 0 ? `Lädt ${Math.floor(j.done / j.total * 100)} %` : 'Lädt …'
  if (j?.state === 'queued') return 'Gleich dran'
  if (j?.state === 'working') return 'Installiert …'
  return j?.state === 'done' || owned(w) ? 'Hast du' : w.direct ? 'Laden' : 'Zur Seite'
}
const ware = w => `<div class="card ware"><button class="open" data-big="shop:${w.kind}:${esc(w.id)}" aria-label="${esc(w.name)} ansehen">${tile(w.name, wareLine(w), shelfPic(w), w.direct ? '<span class="tag go">1 Klick</span>' : priceTag(w))}</button><button class="btn small" data-act="order" data-kind="${w.kind}" data-id="${esc(w.id)}"></button></div>`
function sites() {
  return `<div class="how"><p>1. Seite anklicken<small>Sie geht in einem Fenster vom Launcher auf</small></p><p>2. Dort auf Download klicken<small>ZIP, RAR und 7z, egal wie verpackt</small></p><p>3. Fertig<small>Der Launcher installiert den Mod von selbst</small></p></div>
    <form class="inline" data-form="search" style="margin-bottom:14px"><input type="text" name="q" placeholder="Was suchst du? Zum Beispiel RS6 oder Autobahn" aria-label="Mods suchen" id="modq"><button class="btn hot" name="k" value="cars">Autos suchen</button><button class="btn hot" name="k" value="tracks">Maps suchen</button></form>
    ${SITES.map(s => `<div class="site"><b>${esc(s.name)}</b><div class="chips">${s.kind !== 'tracks' ? `<button class="btn" data-open="${s.id}" data-kind="cars">Autos</button>` : ''}${s.kind !== 'cars' ? `<button class="btn" data-open="${s.id}" data-kind="tracks">${s.id === 'srp' ? 'Map holen' : 'Maps'}</button>` : ''}</div><p>${esc(s.text)}</p><small>${esc(s.note)}</small></div>`).join('')}
    <div class="site"><b>Traffic-Linien</b><div class="chips"><button class="btn" data-open="lines">Sammlung</button><button class="btn" data-open="splines">Discord</button></div><p>Damit Verkehr fährt, braucht eine Map eine Traffic-Linie. Für 29 bekannte Maps holt der Launcher sie beim Fahren selbst, zum Beispiel Shutoko, Nordschleife und die meisten Touge-Pässe. Für andere gibt es sie im Discord von AssettoServer, Kanal ai-spline-releases.</p><small>Sammlung: AssettoServer Community Releases, Lizenz CC BY-SA 4.0</small></div>`
}
function importer() {
  return `<div class="opts" style="margin-bottom:20px">${[['files', 'Dateien', 'ZIP, RAR oder 7z, auch viele auf einmal'], ['folder', 'Ordner', 'Entpackte Mods oder ein zweites Assetto Corsa'], ['downloads', 'Downloads-Ordner', 'Was dort schon herumliegt']].map(([v, n, d]) => `<button class="opt" data-import="${v}"><b>${n}</b><small>${d}</small></button>`).join('')}</div><div id="choose"></div>`
}
function offers() { // was auf eine Auswahl wartet, einmal holen und Neues ankreuzen
  const key = S.mods.jobs.filter(j => j.state === 'choose').map(j => j.id).join()
  if (offers.key === key) return
  offers.key = key
  if (!key) { ui.offers = []; return }
  api('/api/import/offers').then(v => {
    ui.offers = v
    for (const o of v) ui.ticks[o.id] ||= new Set(o.found.filter(f => f.full ? !f.have : f.have).map(f => f.key))
    render()
  }, () => { offers.key = '' })
}
const picked = () => ui.offers.flatMap(o => o.found.filter(f => ui.ticks[o.id]?.has(f.key)))
function chooser() {
  const wait = S.mods.jobs.filter(j => ['queued', 'working'].includes(j.state)).length
  paint('#choose', [ui.offers.map(o => [o.id, o.found.length]), !ui.offers.length && wait], () => ui.offers.length ? ui.offers.map(o => `<section class="block"><div class="pickhead"><h3>${esc(o.title)}</h3><button class="btn small ghost" data-all="${o.id}" data-v="new">Nur Neues</button><button class="btn small ghost" data-all="${o.id}" data-v="all">Alles</button><button class="btn small ghost" data-all="${o.id}" data-v="none">Nichts</button><button class="btn small icon ghost" data-act="dismiss" data-id="${o.id}" aria-label="${esc(o.title)} verwerfen">${icon('x')}</button></div>
      <div class="ticks">${o.found.map(f => `<button class="tick" role="checkbox" data-tick="${o.id}" data-v="${esc(f.key)}"><span><b>${esc(f.name || f.id)}</b><small>${esc([KIND[f.kind], size(f.size), f.kind === 'patch' ? S.setup.csp && 'deine jetzige Fassung wird gesichert' : f.full ? f.have && 'hast du, wird ersetzt' : f.have ? 'ergänzt, was du hast' : 'gehört zu einem Mod, der dir fehlt'].filter(Boolean).join(', '))}</small></span></button>`).join('')}</div></section>`).join('') + '<div class="pickbar" id="pickbar"></div>'
    : `<div class="empty"><p>${wait ? 'Wird durchgesehen …' : 'Wähl oben aus, woher die Mods kommen. Danach siehst du hier jedes Auto und jede Map einzeln und kreuzt an, was du haben willst.'}</p></div>`)
  if (!ui.offers.length) return
  $$('[data-tick]').forEach(b => b.setAttribute('aria-checked', !!ui.ticks[b.dataset.tick]?.has(b.dataset.v)))
  const l = picked(), bytes = l.reduce((a, f) => a + f.size, 0)
  paint('#pickbar', [l.length, bytes, cfg.detail], () => `<button class="btn hot" data-act="import" ${l.length ? '' : 'disabled'}>${l.length ? many(l.length, 'Mod', 'Mods') + ' importieren' : 'Nichts angekreuzt'}</button><span class="soft">${bytes ? size(bytes) + ', ' : ''}Detailgrad ${GRADE.find(g => g[0] === cfg.detail)[1]}</span>`)
}
function mods() {
  const R = $('#page-mods'), k = ui.shop, web = k === 'sites' || k === 'import', shelf = k === 'store'
  paint(R, 'mods', () => `<div class="page mods"><div class="head"><h2 id="m-title"></h2><input type="search" class="find" id="shopq" data-find="shopQ" placeholder="Im Katalog suchen" aria-label="Im Katalog suchen"></div>
    <div class="two"><div class="scroll" id="shop"></div><div class="scroll"><div class="panel"><h3>Detailgrad</h3><div id="grade" class="grade"></div><h3>Downloads</h3><div id="loose"></div><div id="jobs"></div>
      <div class="dropzone">Archiv hier ins Fenster ziehen</div><button class="btn wide" data-shop="import" style="margin-top:8px">${icon('folder')}Dateien oder Ordner importieren</button><form class="inline" data-form="url" style="margin-top:10px"><input type="text" name="url" placeholder="Direktlink einfügen" aria-label="Direktlink"><button class="btn">Laden</button></form>
      <div class="chips" style="margin-top:12px"><button class="btn small ghost" data-open="downloads">${icon('folder')}Downloads-Ordner</button><button class="btn small ghost" data-open="backups">Alte Versionen</button></div></div></div></div></div>`)
  $('#m-title').textContent = { store: 'Store', cars: 'Autos holen', tracks: 'Maps holen', sites: 'Andere Seiten', import: 'Importieren' }[k]
  $('#shopq').hidden = web || shelf
  const list = web ? [] : shelf ? aisles() : goods(), ok = shelf ? !!list?.rows : Array.isArray(list)
  const key = !ok ? list : shelf ? [list.top, ...list.rows.flatMap(r => r[2])].map(w => w?.id) : list.length
  if (paint('#shop', [k, web && SITES.length, key, ui.shopF, ui.shopQ, ui.fps], () => {
    if (web) return k === 'import' ? importer() : sites()
    if (shelf) return ok ? storePage(list) : storeWait(list)
    const f = ui.shopF, top = `<div class="chips" style="margin-bottom:12px">${FILTER[k].map(([v]) => `<button class="chip" data-chip="shopF" data-v="${v}" aria-pressed="${v === f}">${v}</button>`).join('')}</div>` + (k === 'cars' ? `<div style="margin-bottom:12px">${chips('fps', PS_STUFEN, ui.fps)}</div>` : '')
    if (!ok) return top + `<div class="empty"><p>${list ? esc(list) : 'Katalog wird geladen …'}</p>${list ? '<div class="chips"><button class="btn" data-act="again">Noch einmal versuchen</button><button class="btn hot" data-shop="sites">Zu den anderen Seiten</button></div>' : ''}</div>`
    return top + `${k === 'cars' ? mehrAutos() : ''}
      ${k === 'tracks' && ['Alle', 'Autobahn'].includes(f) && hit(ui.shopQ, 'deutsche german autobahn deutschland a81 a3 a5 a61 a6') ? `<div class="site srp"><b>Deutsche Autobahn</b><div class="chips"><button class="btn hot" data-open="bahn30">30 km holen</button><button class="btn" data-open="bahn320">320 km holen</button></div><p>Gratis beim Ersteller, OverTake-Konto nötig. Dort auf Download klicken, installiert wird von selbst.</p></div>` : ''}
      ${k === 'tracks' && ['Alle', 'Autobahn', 'Freeroam'].includes(f) && hit(ui.shopQ, 'shutoko revival project srp japan tokio autobahn') ? `<div class="site srp"><b>Shutoko Revival Project</b><div class="chips"><button class="btn hot" data-open="srp" data-kind="tracks">Map holen</button></div><p>Die Stadtautobahn von Tokio, auf der auch No Hesi fährt. Auf der Seite Download klicken und den Bedingungen zustimmen, installiert wird von selbst.</p></div>` : ''}
      <div class="grid maps" id="wares">${list.map(ware).join('')}</div>${list.length ? `<p class="soft" style="padding:18px 0 4px">„1 Klick“ lädt und installiert sofort. „Zur Seite“ zeigt die Seite des Erstellers im Launcher, dort einmal auf Download klicken, installiert wird von selbst. Bilder und Angaben: assettocorsa.club, Arcmite Collective und ChemFlummi. Nicht dabei, was du suchst? <button class="link" data-shop="sites">Andere Seiten</button></p>` : `<div class="empty"><p>Das gibt es im Katalog nicht.</p><button class="btn hot" data-shop="sites">Auf den anderen Seiten suchen</button></div>`}`
  })) $('#shop').scrollTop = 0
  if (shelf) storeButtons()
  else if (ok) { const by = new Map(list.map(w => [w.id, w])); $$('#wares [data-act=order]').forEach(b => { const t = stock(by.get(b.dataset.id)); if (b.textContent !== t) { b.textContent = t; b.disabled = t !== 'Laden' && t !== 'Zur Seite'; b.classList.toggle('hot', t === 'Laden') } }) }
  if (k === 'import') chooser()
  paint('#grade', cfg.detail, () => GRADE.map(([v, t, d]) => `<button data-set="detail" data-v="${v}" aria-pressed="${v === cfg.detail}"><b>${t}</b><small>${d}</small></button>`).join(''))
  paint('#loose', [S.loose, libN], () => S.loose ? `<div class="job"><b>Zu welcher Map gehört die neue Traffic-Linie?</b><form class="inline" data-form="spline"><select name="t" aria-label="Map" class="btn" style="flex:1;width:0">${LIB.tracks.flatMap(t => t.layouts.map(l => `<option value="${esc(t.id + '@' + l.id)}">${esc(l.name)}</option>`)).join('')}</select><button class="btn hot">Zuordnen</button></form></div>` : '')
  const M = S.mods
  paint('#jobs', M, () => (M.active ? `<div class="job"><div><b>${many(M.active, 'Download läuft', 'Downloads laufen')} auf der Seite</b></div><div class="bar idle"><i></i></div><small>${size(M.loading)} geladen</small></div>` : '') + M.jobs.map(j => {
    const on = ['loading', 'working'].includes(j.state), p = j.total > 0 ? Math.min(100, j.done / j.total * 100) : 0
    const res = j.results.slice(0, 6).map(r => `${['grafik', 'patch'].includes(r.kind) ? '' : KIND[r.kind] + ' '}${esc(r.name || '')} ${r.kind === 'patch' && r.result === 'exists' ? 'ist noch nicht im Spiel' : RES[r.result]}`)
    if (j.results.length > 6) res.push(`und ${j.results.length - 6} weitere`)
    return `<div class="job"><div><span class="lamp ${{ done: 'ok', error: 'bad' }[j.state] || 'wait'}"></span><b title="${esc(j.title)}">${esc(j.title)}</b>${j.state === 'exists' ? `<button class="btn small" data-act="replace" data-id="${j.id}">Ersetzen</button>` : j.state === 'choose' ? '<button class="btn small hot" data-shop="import">Auswählen</button>' : j.state === 'done' && j.results.some(r => r.kind === 'grafik') ? '<button class="btn small hot" data-go="grafik">Einstellen</button>' : ''}<button class="btn small icon ghost" data-act="dismiss" data-id="${j.id}" aria-label="${on ? 'Abbrechen' : 'Aus der Liste nehmen'}">${icon('x')}</button></div>
      ${on ? `<div class="bar ${p ? '' : 'idle'}"><i style="width:${p ? p + '%' : ''}"></i></div>` : ''}<small>${j.state === 'loading' ? [j.stall ? 'Verbindung hängt, versucht es weiter' : 'Wird geladen', pace(j)].filter(Boolean).join(', ') : j.state === 'working' ? j.text || 'Wird installiert' : j.state === 'queued' ? j.text || 'Ist gleich dran' : j.state === 'choose' ? `${many(j.count, 'Mod', 'Mods')}, such dir aus, was du willst` : [...res, esc(j.text)].filter(Boolean).join('<br>')}</small></div>`
  }).join('') || (S.loose || M.active ? '' : '<p class="soft">Noch nichts geladen. Sobald du auf einer Seite etwas herunterlädst, taucht es hier auf.</p>'))
}

// ---------- Check ----------
function checks() {
  const s = S.setup
  return [
    { state: s.found ? 'ok' : 'bad', t: 'Assetto Corsa', d: s.found ? `${many(LIB.cars.length, 'Auto', 'Autos')} und ${many(LIB.tracks.length, 'Map', 'Maps')} in ${s.root}` : 'Nicht gefunden. Zeig dem Launcher den Ordner.', a: `<button class="btn" data-act="folder">Ordner ändern</button>${s.found ? `<button class="btn icon" data-act="rescan" aria-label="Neu einlesen">${icon('reload')}</button>` : ''}` },
    { state: s.cm ? 'ok' : 'bad', t: 'Content Manager', d: s.cm ? 'Ist eingerichtet. Damit geht „Reinfahren“ mit einem Klick.' : 'Fehlt oder wurde noch nie gestartet. Laden, entpacken, einmal öffnen. Die kostenlose Version reicht.', a: s.cm ? '' : '<button class="btn hot" data-open="cm">Content Manager holen</button>' },
    { state: s.cspOk ? 'ok' : 'bad', t: 'Custom Shaders Patch', d: s.cspOk ? `Version ${s.csp} ist neu genug.` : s.csp ? `Version ${s.csp} ist zu alt, gebraucht wird 0.2.0 oder neuer.` : 'Fehlt. Ohne ihn kommst du auf keinen Server. Er ist gratis und kommt direkt vom Ersteller.', a: s.cspOk ? '' : '<button class="btn hot" data-csp="0.3.1">Einbauen</button>' },
    ...LIB.broken?.length ? [{ state: 'wait', t: 'Kaputte Autos', d: `${many(LIB.broken.length, 'Auto ist', 'Autos sind')} ausgeblendet, weil Dateien fehlen: ${LIB.broken.slice(0, 6).join(', ')}${LIB.broken.length > 6 ? ' …' : ''}`, a: '' }] : [],
    ...(S.locks || []).map((l, n) => ({ state: 'bad', t: l.name + ' geht nicht', d: `${l.text} Es geht um ${l.path}`, a: `<button class="btn" data-open="lock:${n}">Ordner öffnen</button><button class="btn hot" data-act="locks">Neu prüfen</button>` }))
  ]
}
const ECO = () => row(SET.light, cfg)
function check() {
  const c = checks(), G = S.game, sick = facts(`/api/doctor?x=${+cfg.extPhysics}${+cfg.autoClutch}`), list = Array.isArray(sick) ? sick : null
  paint('#page-check', 'check', () => `<div class="page"><div class="scroll"><div class="head"><h2 id="c-title"></h2></div><div class="checks block" id="c-list"></div><div class="sets">
    <section class="block"><h3>Ports</h3><div class="form"><div class="port" data-port="port"></div><div class="port" data-port="httpPort"></div><div class="field one"><form class="inline" data-form="port"><input type="number" name="n" min="1" max="65535" placeholder="Anderer Port" aria-label="Port prüfen"><button class="btn">Prüfen</button></form><small>Zeigt, welches Programm auf einem Port sitzt, und beendet es auf Wunsch. Die Ports deines Servers stehen unter <button class="link" data-go="host" data-to="net">Hosten, Netz</button>.</small></div><div class="port" data-port=""></div></div></section>
    <section class="block"><h3>Kein Gas?</h3><div class="form"><div class="field one" id="c-gas"></div><div id="c-sick"></div></div></section></div>
    <p class="soft">Linke Spur ${esc(S.version)}. Der Server darunter ist AssettoServer von compujuckel (AGPL 3).<br>Autos in den Bildern: BMW M6 von tyrant monkey (CC0), Sportwagen von Yasutoshi Mori (CC BY 2.0, Farben und Materialien geändert). Landschaft: Poly Haven (CC0).</p></div></div>`)
  paint('#c-title', c.some(x => x.state === 'bad'), () => c.some(x => x.state === 'bad') ? 'Das fehlt noch' : 'Alles bereit')
  paint('#c-list', c, () => c.map(x => `<div class="chk"><span class="lamp ${x.state}"></span><div><b>${x.t}</b><p>${esc(x.d)}</p></div><div class="chips">${x.a}</div></div>`).join(''))
  paint('#c-gas', [G.running && [G.state, G.gas, G.brake, G.gear, G.rpm, G.speed, G.why, G.carName]], () => G.running && G.state === 'faehrt'
    ? `<b>${esc(G.why || (G.gas ? 'Gas kommt im Spiel an.' : 'Tritt aufs Gas und schau hierher.'))}</b><small>${esc(G.carName || 'Dein Auto')}: Gas ${G.gas} %, Bremse ${G.brake} %, ${gear(G.gear)}, ${num(G.rpm)} U/min, ${G.speed} km/h</small>`
    : '<b>Fahr los und schau hierher</b><small>Solange du im Spiel sitzt, steht hier live, was von deinem Pedal ankommt und woran es hängt. Im Spiel sagt es dir das Menü „Linke Spur“.</small>')
  const bad = (list || []).filter(d => d.notes.some(n => n.bad)), rest = (list || []).length - bad.length
  paint('#c-sick', [!!list, bad, rest, ui.allSick], () => !list ? `<p class="soft pad">${sick?.bad ? 'Die Autos ließen sich nicht prüfen.' : 'Autos werden geprüft …'}</p>` : bad.map(d => sickRow(d)).join('') + (ui.allSick ? list.filter(d => !bad.includes(d)).slice(0, 60).map(sickRow).join('') : '')
    + (rest ? `<div class="field sw"><span>${many(rest, 'Auto hat', 'Autos haben')} eine Eigenheit<small>Meist fehlen dem Mod Werte für die Automatik</small></span><button class="btn small ghost" data-act="sick">${ui.allSick ? 'Zuklappen' : 'Anzeigen'}</button></div>` : bad.length ? '' : '<p class="soft pad">Bei allen Autos sind die Physikdaten in Ordnung.</p>'))
  ports()
}
const sickRow = d => `<button class="sick" data-big="lib:car:${esc(d.id)}"><b>${esc(d.name)}</b>${d.notes.map(n => `<small class="${n.bad ? 'bad' : ''}">${esc(n.text)}</small>`).join('')}</button>`

// ---------- Bedienung ----------
const acts = {
  ...neuActs,
  okay() { ui.gone = S.error; render() }, async locks() { const l = await run('/api/locks', {}); if (l) { S.locks = l; toast(l.length ? 'Noch nicht. Hier klemmt es weiter.' : 'Jetzt geht es überall.', !!l.length); render() } },
  async start() { ui.again = acts.start; if (!S.setup.found) return go('check'); if (dirty) { clearTimeout(saver); await save() } if (S.plan.ready) { part = 'live'; return run('/api/start', {}) } part = S.plan.errors[0]?.includes('Auto') ? 'cars' : 'track'; toast(S.plan.errors[0] || 'Einen Moment noch.', true); render() },
  async stop() { if (live() && S.live.players.length && !sure('stop', `Es ${S.live.players.length === 1 ? 'fährt noch jemand' : `fahren noch ${S.live.players.length} Leute`}. Zum Stoppen noch einmal klicken.`)) return; run('/api/stop', {}) },
  drive: () => enter('', mine()), window: () => enter(ui.last.id || '', ui.last.car || '', { window: true, force: true }), quit() { if (sure('quit', 'Das Spiel wird beendet. Dafür noch einmal klicken.')) run('/api/game/quit', {}, 'Assetto Corsa ist zu') }, sick() { ui.allSick = !ui.allSick; render() }, needspline() { ui.shop = 'sites'; go('mods') },
  garage() { ui.step = 'car'; ui.tab.car = LIB.cars.length ? 'own' : 'all'; go('home'); $('#own .find')?.focus() }, where() { ui.step = 'map'; ui.tab.track = LIB.tracks.length ? 'own' : 'all'; go('home') },
  fahren() { if (page === 'start') ui.step = 'car'; go('home') }, hosten() { part = live() || busy() ? 'live' : 'cars'; go('host') },
  next() { wiz(stepNow() === 'car' ? 'map' : 'wx') }, back() { const x = stepNow(); x === 'car' ? go('start') : wiz(x === 'map' ? 'car' : 'map') },
  take(b) { pickCar(b.dataset.id); ui.big = null; wiz('map') }, allcars() { ui.allCars = !ui.allCars; render() },
  fullroad() { const l = layout(cfg.track, cfg.layout) || track(cfg.track)?.layouts[0]; if (l) { ui.big = { src: 'lib', kind: 'track', id: cfg.track, layout: l.id, skin: '', n: 1 }; render() } },
  ways() { ui.ways = true; render() }, dice,
  discordoff: () => run('/api/discord', { url: '' }, 'Getrennt'),
  renew: () => run('/api/renew', {}), noswitch: () => run('/api/switch/cancel', {}), bereit: b => run('/api/bereit', { id: b.dataset.id }), rufen: () => run('/api/rufen', {}, 'Alle, die den Launcher offen haben, sehen jetzt deinen Ruf'), deaf(b) { ui.deaf = S.friends.find(f => f.id === b.dataset.id)?.called; render() }, stay: () => run('/api/stay', {}), async revert() { if (await run('/api/revert', {}, 'Wieder wie beim Start')) dirty = 0 },
  wall: () => run('/api/firewall', {}, 'Die Firewall lässt den Server jetzt durch'), async dropboard(b) { if (sure('t' + b.dataset.track, 'Die Rekorde dieser Map sind dann weg. Dafür noch einmal klicken.') && await run('/api/tafel/drop', { track: b.dataset.track, layout: b.dataset.layout })) { tafelAt = 0; render() } }, line: b => run('/api/line', { track: cfg.track, layout: cfg.layout, drop: !!b.dataset.drop }, b.dataset.drop ? 'Entfernt' : 'Die Bots haben jetzt Spuren'),
  folder: () => run('/api/root', { path: '' }), again() { for (const k in SHOP) if (typeof SHOP[k] === 'string') delete SHOP[k]; render() }, rescan: () => run('/api/rescan', {}, 'Wird neu eingelesen'), trafauto: () => change({ trafficCars: [] }),
  rejoin: () => enter(ui.last.id || '', ui.last.car || mine()),
  async lobby() { const v = await run('/api/code', {}); if (v) copy(v.text) },
  invite() { const v = S.invites[Math.min(inviteAt, S.invites.length - 1)]; if (v) copy(v.text) },
  joinf: b => enter(b.dataset.id, seatOf(S.friends.find(f => f.id === b.dataset.id)), { force: !!b.dataset.force }), joinw: b => enter(b.dataset.id, '', { window: true, force: true }),
  async load(b) { ui.go = b.dataset.id; if (!await run('/api/friends/load', { id: b.dataset.id })) ui.go = '' },
  async import() { const pick = {}; for (const o of ui.offers) { const l = o.found.filter(f => ui.ticks[o.id]?.has(f.key)).map(f => f.key); if (l.length) pick[o.id] = l } await run('/api/import/run', { pick }, 'Wird importiert') }, retry: b => run('/api/friends/retry', { id: b.dataset.id }),
  forget(b) { if (sure('f' + b.dataset.id, 'Zum Entfernen noch einmal klicken.')) run('/api/friends/edit', { id: b.dataset.id, remove: true }) },
  foto() { const x = B.stufen.find(x => x.id === (B.wahl.stufe || B.passt)); look({ look: FOTO, staerke: 85, himmel: OWN, filter: '', stufe: x.id, kamera: { ...B.wahl.kamera, hinten: true, kopf: true }, ...!B.wahl.stufe && { fsr: x.fsr } }); toast(S.game.running ? 'Der Look ist sofort da, Himmel und Stufe beim nächsten Start des Spiels.' : 'Ist an. Beim nächsten Start des Spiels siehst du es.') },
  async himmel() { const v = await run('/api/grafik/himmel', {}, 'Neuer Versuch beim nächsten Start des Spiels'); if (v) { gfxN++; B = v; render() } },
  async cspback(b) { if (sure('csp', 'Der Patch wird getauscht. Dafür noch einmal klicken.')) { b.disabled = true; if (await run('/api/csp/zurueck', {}, 'Die vorige Fassung ist wieder drin') !== undefined) gfxKey = ''; render() } },
  async gfxundo() { const v = await run('/api/grafik', { stufe: '', look: '', staerke: 80, fsr: -1, fps: -1 }, 'Alles wieder wie vorher'); if (v) { gfxN++; B = v; render() } },
  close() { ui.big = null; big() }, slotclose() { ui.slot = null; render() }, full() { const w = $('#show .sheet').dataset; ui.big = { src: 'lib', kind: w.kind, id: w.id, layout: w.layout, skin: ui.skin || '', n: 1 }; render() },
  fahr(b) { ui.big = null; fahr(b.dataset.id) },
  async order(b) { const w = shopList(b.dataset.kind)?.find(w => w.id === b.dataset.id); if (w?.direct && stepNow()) ui.want = w.name; const v = await run(`/api/katalog/${b.dataset.kind}/${encodeURIComponent(b.dataset.id)}`, {}); if (v?.opened) toast(`Liegt bei ${v.opened}. Dort auf Download klicken, den Rest macht der Launcher.`); else if (v) toast('Wird geladen und danach installiert.') },
  replace: b => run('/api/mods/replace', { id: +b.dataset.id }), dismiss: b => run('/api/mods/dismiss', { id: +b.dataset.id })
}
function dice() { // Zufall: ein Auto und, solange kein Server läuft, auch eine Map
  const any = l => l[Math.floor(Math.random() * l.length)], on = live() || busy()
  const c = any(LIB.cars.filter(c => !c.traffic && c.id !== cfg.car && (!live() || garage(S.active).includes(c.id))))
  if (!c) return toast('Dafür brauchst du noch ein Auto.')
  const t = on ? null : any(LIB.tracks.map(t => [t, t.layouts.filter(l => cfg.mode !== 'traffic' || bots(l))]).filter(([t, l]) => l.length && t.id !== cfg.track)), l = t && any(t[1])
  pickCar(c.id, l && { track: t[0].id, layout: l.id }); toast(l ? `${c.name} auf ${l.name}` : c.name)
}
let asked = ['', 0]
function sure(key, text) { if (asked[0] === key && Date.now() - asked[1] < 5000) { asked = ['', 0]; return true } asked = [key, Date.now()]; toast(text); return false }
async function copy(t, done = 'Einladung kopiert. Schick sie deinen Freunden.') {
  try { await navigator.clipboard.writeText(t) } catch { const a = document.createElement('textarea'); a.value = t; document.body.append(a); a.select(); document.execCommand('copy'); a.remove() }
  toast(done)
}
function go(p) { page = p; ui.setQ = ''; render(); tick() }
async function clearPort(path, body, ok) { // Port frei oder gewechselt: weiter, wo der Start hängen geblieben war
  const stuck = S.status === 'failed' && S.blocked.length
  if (!await run(path, body, ok)) return
  dirty = 0; portAt = 0; await tick()
  if (stuck && !S.blocked.length && ui.again) ui.again()
}

document.addEventListener('click', ev => {
  const b = ev.target.closest('button'); if (!b || !S) return; const d = b.dataset
  const put = b.closest('[data-scope]') ? changeMe : change, now = b.closest('[data-scope]') ? S.driver : cfg, all = b.closest('[data-scope]') ? ME : SET
  if (d.go) { if (d.to && d.go === 'host') part = d.to; else if (d.to && d.go === 'mods') { if (['import', 'store'].includes(d.to)) ui.shop = d.to; else { ui.shop = 'cars'; ui.shopF = d.to } } go(d.go) }
  else if (d.wiz) wiz(d.wiz)
  else if (d.tab) { const [kind, v] = d.tab.split(':'); ui.tab[kind] = v; render() }
  else if (d.more) { ui.more[d.more] = (ui.more[d.more] || 1) + 1; render() }
  else if (d.slot !== undefined) { ui.slot = { i: d.slot === 'new' ? 'new' : +d.slot }; ui.slotQ = ''; render() }
  else if (d.optik !== undefined) { const q = ui.optik; ui.optik = null; render(); if (q && d.optik) enter(q.id, q.carId, { ...q.more, optik: d.optik }) }
  else if (d.slotdrop !== undefined) { const ids = garage(cfg); ids.splice(+d.slotdrop, 1); setGarage(ids) }
  else if (d.choose !== undefined) putSlot(d.choose)
  else if (d.own) { pickCar(d.own); $('.home').scrollTo({ top: 0, behavior: cfg.light ? 'auto' : 'smooth' }) }
  else if (d.big) { const [src, kind, ...id] = d.big.split(':'); ui.big = { src, kind, id: id.join(':'), skin: '', n: 1 }; render() }
  else if (d.skin !== undefined) {
    const id = ui.big ? ui.big.id : $('#show .sheet')?.dataset.id; if (ui.big) ui.big.skin = d.skin; else ui.skin = d.skin
    if (id && id === cfg.car && !live()) change({ skin: d.skin }); else render()
  }
  else if (d.n) { ui.big.n = +d.n; render() }
  else if (d.shop) { ui.shop = d.shop; ui.shopF = 'Alle'; render() }
  else if (d.aisle) { ui.shop = d.aisle; ui.shopF = '1 Klick'; render() }
  else if (d.part) { part = d.part; ui.setQ = ''; if (d.to) ui.trackF = cfg.maps.length ? d.to : 'all'; render() }
  else if (d.part2) { ui.pre.on.has(d.part2) ? ui.pre.on.delete(d.part2) : ui.pre.on.add(d.part2); render() }
  else if (d.profile) profile[d.profile](d.name)
  else if (d.preset) change(PHYS[d.preset][2])
  else if (d.seat !== undefined) { if (!d.seat) pickCar(d.v); else { S.friends.find(f => f.id === d.seat).car = d.v; render(); run('/api/friends/car', { id: d.seat, car: d.v }) } }
  else if (d.drv) { ui.drv = ui.drv === +d.drv ? -1 : +d.drv; render() }
  else if (d.kill) { if (sure('kill' + d.kill, `${d.name || 'Das Programm'} wird sofort beendet, Ungespeichertes ist dann weg. Dafür noch einmal klicken.`)) clearPort('/api/ports/free', { port: +d.v, pid: +d.kill }, `Port ${d.v} ist wieder frei`) }
  else if (d.nextport) clearPort('/api/ports/next', { which: d.nextport }, 'Der nächste freie Port ist eingestellt')
  else if (d.import) run('/api/import/pick', { what: d.import })
  else if (d.tick) { const s = ui.ticks[d.tick]; s.has(d.v) ? s.delete(d.v) : s.add(d.v); render() }
  else if (d.all) { const o = ui.offers.find(o => o.id === +d.all); ui.ticks[o.id] = new Set(d.v === 'none' ? [] : o.found.filter(f => d.v === 'all' || (f.full ? !f.have : f.have)).map(f => f.key)); render() }
  else if (d.ask) run('/api/ask', { when: d.v })
  else if (d.act) acts[d.act](b)
  else if (d.laune) setMood(d.laune)
  else if (d.track !== undefined) { const t = track(d.track), l = t.layouts.find(l => l.id === cfg.layout && cfg.track === t.id) || (cfg.mode === 'traffic' && t.layouts.find(bots)) || t.layouts[0]; change({ track: t.id, layout: l.id }) }
  else if (d.layout !== undefined) change({ layout: d.layout })
  else if (d.vote) { const l = cfg.maps.includes(d.vote) ? cfg.maps.filter(x => x !== d.vote) : [...cfg.maps, d.vote]; if (l.length > 12) return toast('Mehr als 12 Maps passen nicht zur Wahl.', true); change({ maps: l }) }
  else if (d.switch) { const [track, layout] = d.switch.split('|'); if (!S.live.players.length || sure('sw' + d.switch, 'Alle wechseln mit. Dafür noch einmal klicken.')) run('/api/switch', { track, layout }) }
  else if (d.car || d.pick) {
    const id = d.car || d.pick
    if (b.closest('#trafgrid')) { const l = cfg.trafficCars; return change({ trafficCars: l.includes(id) ? l.filter(x => x !== id) : [...l, id] }) }
    ui.car = id; if (id === cfg.car) return render() // dein eigenes ist immer dabei
    change({ cars: cfg.cars.includes(id) ? cfg.cars.filter(x => x !== id) : [...cfg.cars, id] })
  }
  else if (d.chip) { ui[d.chip] = d.v; ui.more = {}; render() }
  else if (d.set) put({ [d.set]: isNaN(d.v) ? d.v : +d.v })
  else if (d.toggle) put({ [d.toggle]: !now[d.toggle] })
  else if (d.step) put({ [d.step]: step(all[d.step], now[d.step], +d.d) })
  else if (d.cmd) {
    if (d.cmd === 'kick' && !sure('k' + d.v, 'Zum Rauswerfen noch einmal klicken.') || d.cmd === 'ban' && !sure('b' + d.v, 'Gesperrt heißt: kommt auch später nicht mehr rein. Dafür noch einmal klicken.')) return
    if (['ballast', 'restrict', 'lights'].includes(d.cmd)) { const [who, v] = d.v.split(':'); ui.drvSet = { ...ui.drvSet, [d.cmd + who]: v } }
    if (d.cmd === 'weather') S.live.weather = d.v; if (d.cmd === 'density') S.live.density = +d.v; render(); run('/api/command', { kind: d.cmd, value: d.v || '' }) }
  else if (d.inv) { inviteAt = +d.inv; render() }
  else if (d.open) run('/api/open', { what: d.open, kind: d.kind || '' })
  else if (d.newauto) run('/api/neu/an', { on: !S.neu.an })
  else if (d.auto) run('/api/auto', { on: !S.autoInstall })
  else if (d.open2) run('/api/lobby', { on: !S.open })
})
document.addEventListener('input', ev => {
  const i = ev.target, d = i.dataset
  if (i.type === 'range') fill(i)
  const me = i.closest('[data-scope]'), put = me ? changeMe : change
  if (d.find) { ui[d.find] = i.value; ui.more = {}; render() }
  else if (d.range) put({ [d.range]: +i.value })
  else if (d.tune) change({ tune: { ...cfg.tune, [d.tune]: { ballast: 0, restrictor: 0, ...cfg.tune[d.tune], [d.k]: +i.value } } })
  else if (d.live) { const v = +i.value; i.nextElementSibling.textContent = { time: clock, speed: F.kmh, grip: F.pct, rain: F.pct }[d.live](v); S.live[d.live === 'time' ? 'minutes' : d.live] = v; if (d.live === 'time') Scene.set({ minutes: sunny(v) }) }
  else if (d.text && i.type !== 'number') { Object.assign(cfg, { [d.text]: i.value }); change({}) }
})
document.addEventListener('change', ev => {
  const i = ev.target, d = i.dataset
  if (i.id === 'brand') { ui.brand = i.value; render() }
  if (d.live) run('/api/command', { kind: d.live, value: i.value })
  if (d.text && i.type === 'number') { const v = Math.round(Math.max(i.min, Math.min(i.max, +i.value || 0))); i.value = v; change({ [d.text]: v }) }
})
document.addEventListener('toggle', ev => { if (ev.target.id === 'traf') { ui.trafOpen = ev.target.open; render() } if (ev.target.id === 'l-det' && ev.target.open) tick() }, true)
$('#big').addEventListener('close', () => { ui.big = null })
$('#slot').addEventListener('close', () => { ui.slot = null })
$('#optik').addEventListener('close', () => { ui.optik = null })
$('#slot').addEventListener('click', ev => { if (ev.target.id === 'slot') acts.slotclose() })
$('#big').addEventListener('click', ev => { if (ev.target.id === 'big') acts.close() })
document.addEventListener('submit', async ev => {
  ev.preventDefault(); const f = ev.target, v = new FormData(f), k = f.dataset.form
  if (k === 'root') run('/api/root', { path: v.get('path') || ' ' })
  if (k === 'say') { if (await run('/api/command', { kind: 'say', value: v.get('text') }, 'Gesendet')) f.reset() }
  if (k === 'friend') { if (await run('/api/friends/add', { text: v.get('text') }, 'Gespeichert')) f.reset() }
  if (k === 'pw') { document.activeElement.blur(); run('/api/friends/edit', { id: f.dataset.id, password: v.get('pw') }) }
  if (k === 'search') run('/api/open', { what: 'search', query: v.get('q'), kind: ev.submitter?.value || 'cars' })
  if (k === 'profile') { if (await run('/api/profiles/save', { name: v.get('name') }, 'Gespeichert')) f.reset() }
  if (k === 'preset') { if (await readPreset({ text: v.get('text') || ' ' })) f.reset() }
  if (k === 'port') { ui.extraPort = +v.get('n') || 0; portAt = 0; render() }
  if (k === 'url') { if (await run('/api/mods/url', { url: v.get('url') })) f.reset() }
  if (k === 'discord') { const url = (v.get('url') || '').trim(); if (url && await run('/api/discord', { url }, 'Verbunden')) f.reset() } // leer trennt nicht, dafür gibt es den Knopf
  if (k === 'spline') { const [t, l] = v.get('t').split('@'); run('/api/mods/spline', { track: t, layout: l }, 'Zugeordnet') }
})
// Dateien ins Fenster ziehen
let over = 0
for (const t of ['dragenter', 'dragover', 'dragleave', 'drop']) addEventListener(t, async ev => {
  if (!ev.dataTransfer?.types.includes('Files')) return
  ev.preventDefault(); if (t === 'dragenter') over++; if (t === 'dragleave') over--; if (t === 'drop') over = 0
  $('#drop').hidden = over < 1
  if (t !== 'drop') return
  const files = [...ev.dataTransfer.files], nvidia = f => /^nvngx_dlssnr.*\.dll$/i.test(f.name) // NVIDIAs Datei für DLSS 5
  go(files.every(nvidia) ? 'grafik' : 'mods')
  for (const f of files) {
    toast(nvidia(f) ? 'NVIDIAs Datei wird geprüft' : `${f.name} wird übernommen`)
    const r = await fetch(nvidia(f) ? '/api/grafik/dlss/datei' : '/api/mods/upload?name=' + encodeURIComponent(f.name), { method: 'POST', body: f }).catch(() => null)
    if (!r?.ok) toast((await r?.json().catch(() => null))?.error || 'Die Datei ließ sich nicht übernehmen.', true)
    else if (nvidia(f)) { gfxKey = ''; toast('NVIDIAs Datei ist drin') }
  }
  tick()
})
addEventListener('focus', () => tick())
addEventListener('keydown', ev => { if (ev.key === '/' && !ev.target.matches('input')) { const i = $('main>section:not([hidden]) input[type=search]:not([hidden]),main>section:not([hidden]) #modq,main>section:not([hidden]) #code'); if (i) { ev.preventDefault(); i.focus() } } })
// Fehlende Vorschaubilder still ausblenden
document.addEventListener('error', ev => { if (ev.target.tagName === 'IMG') ev.target.style.visibility = 'hidden' }, true)
Scene.begin()
api('/api/sites').then(v => { SITES = v; render() }, () => {})
api('/api/raenge').then(v => { RANG = v; render() }, () => {})
tick()
