'use strict'
// Der Bereich „Fahren“: Auto wählen, Ziel wählen, los. Dazu die Server der Freunde
// und die Bestenliste. Alles rund um den eigenen Server steht in host.js.

// ---------- Garage ----------
// Viele Mods tragen als Marke ihren Ersteller ein. Steht im Namen eine echte Marke, zählt die.
const MAKES = 'Abarth|Acura|Alfa Romeo|Alpina|Alpine|Aston Martin|Audi|Bentley|BMW|Bugatti|Cadillac|Chevrolet|Chrysler|Citroen|Corvette|Datsun|Dodge|Ferrari|Fiat|Ford|Honda|Hyundai|Infiniti|Jaguar|Kia|Koenigsegg|KTM|Lada|Lamborghini|Lancia|Land Rover|Lexus|Lotus|Maserati|Mazda|McLaren|Mercedes|Mini|Mitsubishi|Nissan|Opel|Pagani|Peugeot|Pontiac|Porsche|Renault|Rolls-Royce|Saab|Seat|Skoda|Subaru|Suzuki|Tesla|Toyota|Volkswagen|Volvo'.split('|').map(m => [m, new RegExp('(^|\\W)' + m + '(\\W|$)', 'i')])
const make = c => { const m = MAKES.find(([m, x]) => x.test(c.brand)) || MAKES.find(([m, x]) => x.test(c.name)); return m ? m[0] : c.brand || 'Andere' }
function rack() { // alle eigenen Autos, nach Marken
  const all = LIB.cars.filter(c => !c.traffic), list = all.filter(c => hit(ui.garQ, c.name, c.brand, c.id, c.class))
  $('#garage-n').textContent = all.length ? num(all.length) : ''
  paint('#garage', [libN, ui.garQ, S.scanning && !all.length], () => {
    if (!list.length) return `<p class="soft" style="padding:6px 20px">${all.length ? 'Kein Auto mit diesem Namen.' : S.scanning ? 'Wird eingelesen …' : 'Noch leer.'}</p>`
    const by = new Map(); for (const c of list) { const b = make(c); by.set(b, [...by.get(b) || [], c]) }
    return [...by].sort((a, b) => a[0].localeCompare(b[0])).map(([b, l]) => `<h4>${esc(b)}</h4>` + l.map(c => `<button class="g" data-hero="lib:car:${esc(c.id)}" title="${esc(c.name)}">${c.pic ? `<img loading="lazy" decoding="async" alt="" src="${libPic('car', c.id, '', '', 160)}">` : '<i></i>'}<span><b>${esc(c.name.replace(new RegExp('^' + b + '(-Benz)?\\s+', 'i'), ''))}</b><small>${esc([c.power, c.year].filter(Boolean).join(', '))}</small></span></button>`).join('')).join('')
  })
  const on = mine()
  press('#garage .g', b => b.dataset.hero === 'lib:car:' + on)
  if (rack.on !== on && !$('#garage').matches(':hover')) $('#garage .g[aria-pressed=true]')?.scrollIntoView({ block: 'nearest' })
  rack.on = on
}

// ---------- Leiste unten ----------
// Dein Auto. Vom Server aus gesehen eins, das dort steht.
const mine = () => page === 'home' && ui.hero?.src === 'shop' ? '' : live() && page === 'host' && !garage(S.active).includes(cfg.car) ? garage(S.active)[0] : car(cfg.car) ? cfg.car : garage(cfg).find(car) || ''
const myPic = (id, w) => libPic('car', id, '', id === cfg.car ? cfg.skin : '', w) // in deiner Lackierung
const inGame = () => S.game.running || S.game.coming
const elsewhere = () => inGame() && ui.last.id && S.friends.find(f => f.id === ui.last.id) // auf dem Server von jemand anderem
const gear = g => g < 0 ? 'Rückwärtsgang' : g ? g + '. Gang' : 'Leerlauf'
const crowd = s => { const l = layout(s.track, s.layout), n = S.plan.traffic; return s.mode === 'race' ? `Rennen, ${distance(s)}` : s.mode === 'cruise' ? 'Freie Fahrt, nur ihr' : l && !bots(l) ? 'Diese Map kann keine Bots' : n ? `${n} Bots, ${DENS[s.density]}, ${s.speed} km/h` : '' }
function driveBar() { // Auto, Ziel, los
  const s = live() ? S.active : cfg, t = track(s.track), l = layout(s.track, s.layout), p = S.plan, st = S.step, G = S.game, on = inGame(), there = elsewhere(), n = S.live.players.length
  const w = page === 'home' && ui.hero?.src === 'shop' && !busy() && !on ? heroItem() : null, id = on ? G.running && G.car || ui.last.car || mine() : mine(), c = car(id)
  if (w) slot('#b-one', { act: 'garage' }, isMap(w) ? 'Map aus dem Katalog' : 'Auto aus dem Katalog', w.name, shelfPic(w).replace('w=520', 'w=360'), 'car')
  else slot('#b-one', { act: 'garage' }, 'Dein Auto', c?.name || 'Auto aussuchen', c?.pic && myPic(id, 360), 'car')
  if (there) slot('#b-two', { go: 'join' }, 'Server', nameOf(there), layout(there.track, there.layout)?.pic && libPic('track', there.track, there.layout, '', 360), 'road')
  else slot('#b-two', live() ? { go: 'host', to: 'live' } : { act: 'where' }, live() ? 'Dein Server' : 'Map', l?.name || t?.name || 'Map aussuchen', l?.pic && libPic('track', t.id, l.id, '', 360), 'road')
  $('#bar').classList.toggle('slim', !!w)
  const text = crowd(cfg)
  paint('#b-mode', ['fahren', live() && !there && n, busy() || on, G.running, w && [w.direct, cfg.detail], cfg.mode, text], () => `<div class="mode">${G.running ? '<p class="soft"><b>Strg + Umschalt + S</b> speichert die letzten 30 Sekunden als Replay.</p>' : busy() || on ? ''
    : live() ? `<p>Dein Server läuft${n ? ', ' + many(n, 'Fahrer', 'Fahrer') : ''}</p><button class="btn small ghost" data-act="stop">Server stoppen</button>`
    : w ? w.direct ? seg('Detailgrad', GRADE, cfg.detail, 'data-set="detail"') + `<span class="soft">${GRADE.find(g => g[0] === cfg.detail)[2]}</span>` : '<span class="soft">Dort einmal auf Download klicken, installiert wird von selbst.</span>'
    : seg('Bots', MODES.slice(0, 2), cfg.mode, 'data-set="mode"') + `<span class="soft">${esc(text)}</span>`}</div>`)
  const f = w && !w.direct ? facts(`/api/katalog/${w.kind}/${encodeURIComponent(w.id)}`) : null, job = w && S.mods.jobs.find(j => j.title === w.name && ['loading', 'queued', 'working'].includes(j.state))
  paint('#b-act', ['fahren', S.status, busy() && st, w && stock(w), job, f?.host, p.errors, S.setup.found, S.scanning && !LIB.cars.length, live() && garage(S.active).includes(id), id, G.running, G.coming, G.carName], () => {
    if (G.running) return `<div class="work"><div><b>${esc(G.carName || 'Assetto Corsa läuft')}</b><button class="btn small" data-act="quit">Spiel beenden</button></div><p id="g-now"></p></div>`
    if (G.coming) return work('Assetto Corsa startet', 0, 0, 'Dauert je nach Map eine Minute', '<button class="btn small" data-act="window">Startet nicht?</button>')
    if (S.status === 'stopping') return work('Server wird beendet', 0, 0, '', '')
    if (busy()) return work(st.text || 'Server startet', st.done, st.total, st.total > 0 ? `${size(st.done)} von ${size(st.total)}` : ui.ride ? 'Danach geht es direkt rein' : 'Einen Moment noch', '<button class="btn small" data-act="stop">Abbrechen</button>')
    if (job) return work(job.state === 'working' ? job.text || 'Wird installiert' : job.state === 'queued' ? 'Ist gleich dran' : 'Wird geladen', job.done, job.total, pace(job), `<button class="btn small" data-act="dismiss" data-id="${job.id}">Abbrechen</button>`)
    if (w) { const k = stock(w), on = ['Laden', 'Zur Seite'].includes(k); return play('order', k === 'Laden' ? isMap(w) ? 'Laden' : 'Laden und fahren' : k, k === 'Zur Seite' ? `${f?.host || 'Beim Ersteller'}${w.price ? ', kostet dort Geld' : ''}` : '', `data-kind="${w.kind}" data-id="${esc(w.id)}" ${on ? '' : 'disabled'}`) }
    if (live()) return garage(S.active).includes(id) ? play('drive', 'Fahren', 'Auf deinem Server') : play('fahr', 'Umsteigen', 'Dein Server startet dafür neu', `data-id="${esc(id)}"`)
    const e = S.setup.found ? S.scanning && !LIB.cars.length ? 'Autos und Maps werden eingelesen' : p.errors[0] : 'Assetto Corsa fehlt noch'
    return play('fahr', 'Fahren', e || 'Auf deinem eigenen Server', `data-id="${esc(id)}" ${S.setup.found && LIB.cars.length ? '' : 'disabled'}`)
  })
  if (G.running) paint('#g-now', [G.state, G.speed, G.gear, G.fps], () => ({ laedt: 'Lädt noch', menue: 'Du bist im Menü', pause: 'Pause', replay: 'Replay läuft' })[G.state] || `<b>${G.speed} km/h</b> ${gear(G.gear)}${G.fps ? `, ${G.fps} FPS` : ''}`)
}
// ---------- Losfahren ----------
// Reihenfolge der Traumautos. Es zählt der erste Treffer in Marke und Name.
const POSH = ['pagani', 'koenigsegg', 'bugatti', 'laferrari|enzo|f40|f50', 'mclaren', 'lamborghini', 'ferrari', 'aston martin|vulcan|valkyrie', '918|carrera gt', 'gumpert|apollo', 'mercedes|amg', 'porsche', 'maserati', 'bentley|rolls', 'bmw', 'audi', 'nissan', 'corvette|dodge|mustang'].map(p => new RegExp(p, 'i'))
const posh = c => POSH.findIndex(p => p.test((c.brand || '') + ' ' + c.name))
function best(list, n) { // die teuersten zuerst, aber von jeder Marke erst mal nur eins
  const seen = {}, out = list.map(c => [posh(c), c]).filter(([k]) => k >= 0).sort((a, b) => a[0] - b[0]).map(([k, c]) => [seen[k] = (seen[k] || 0) + 1, k, c])
  return out.sort((a, b) => a[0] - b[0] || a[1] - b[1]).slice(0, n).map(x => x[2])
}
const shelfPic = w => `/img/shop-${w.kind}/${encodeURIComponent(w.id)}?w=520&n=${w.kind === 'geil' || w.kind.startsWith('arc-') ? 0 : 1}`
const BAHN = [ // frei, aber nur auf der Seite des Erstellers; da: so heißt sie, wenn man sie hat
  { id: 'bahn30', name: 'Autobahn', sub: '30 km, 38 MB', pic: '/img/shop-tracks/autobahn?w=520&n=1', da: /^autobahn$/i },
  { id: 'bahn320', name: 'A81, A3, A5, A61, A6', sub: '320 km, rund 4,6 GB', pic: '', da: /deutsche[ _-]?autobahn/i }
]
function home() {
  if (!S.setup.found) { paint('#near', 0, () => ''); paint('#shelves', 0, () => ''); return notFound('#hero') }
  const once = (shopList('cars') || []).filter(w => w.direct && stock(w) !== 'Hast du'), fremd = once.filter(w => !DEUTSCH.test(w.name))
  const click = [...best(fremd, 12), ...fremd.filter(w => posh(w) < 0).sort((a, b) => (b.likes || 0) - (a.likes || 0))].slice(0, 5)
  // Deutsche Autos: erst alles mit einem Klick, dann was beim Ersteller liegt. BMW zuerst.
  const de = [...geil(), ...once].filter(w => DEUTSCH.test(w.name) && stock(w) !== 'Hast du').sort((a, b) => b.direct - a.direct)
  const marken = [['r-bmw', 'BMW', de.filter(w => /^bmw/i.test(w.name))], ['r-de', 'Deutsche Autos', de.filter(w => !/^bmw/i.test(w.name))]]
  const fast = [...geil().filter(w => w.direct), ...once.filter(w => SUPER.test(w.name) && !click.includes(w)).sort((a, b) => (b.likes || 0) - (a.likes || 0))].filter(w => !DEUTSCH.test(w.name) && stock(w) !== 'Hast du').slice(0, 14)
  if (!ui.hero || !heroItem()) { const c = car(cfg.car) || best(LIB.cars.filter(c => !c.traffic && c.pic), 1)[0]; ui.hero = c ? { src: 'lib', kind: 'car', id: c.id } : click[0] ? { src: 'shop', kind: click[0].kind, id: click[0].id } : null; if (c && !cfg.car && !live()) change({ car: c.id }) }
  near(); hero()
  const t = track(cfg.track), sorted = [...LIB.tracks].sort((a, b) => b.layouts.some(bots) - a.layouts.some(bots) || b.layouts.some(l => l.pic) - a.layouts.some(l => l.pic) || a.kunos - b.kunos)
  let maps = ui.allMaps ? [...LIB.tracks].sort((a, b) => a.name.localeCompare(b.name)) : sorted.slice(0, 8)
  if (t && !maps.includes(t)) maps = [t, ...maps.slice(0, 7)]
  const roads = ui.allMaps ? [] : (shopList('tracks') || []).filter(w => w.direct && stock(w) !== 'Hast du' && /expressway|transf|akina|irohazaka|pikes|isle of|haruna|norway|dragon|touge|top gear/i.test(w.name)).slice(0, 10)
  const shelf = (id, cls, title, text, items, more) => items.length ? `<section class="shelf"><header><h2>${title}</h2>${text}${more}</header><div class="${cls}" id="${id}">${items.join('')}</div></section>` : '', line = x => `<p>${x}</p>`
  const seats = live() && S.live.seats, picks = !seats && t && t.layouts.length > 1 ? t : null
  const bahn = BAHN.filter(b => !LIB.tracks.some(x => b.da.test(x.name) || b.da.test(x.id)))
  paint('#shelves', [libN, seats, seats && cfg.skin, ui.allMaps, picks && picks.id, click.map(w => w.id), fast.map(w => w.id), de.map(w => w.id), maps.map(t => t.id), roads.map(w => w.id), bahn.map(b => b.id)], () =>
    (seats ? shelf('r-seats', '', 'Diese Autos stehen auf deinem Server', '<p></p>', [seatRow(seats, '', '') || '<p class="soft">Der Server meldet sich gleich.</p>'], '<button class="link" data-go="host" data-to="cars">Ändern</button>')
      : shelf('r-maps', ui.allMaps ? 'grid maps' : 'rail', 'Wohin?', picks ? `<div class="chips" id="r-lay">${picks.layouts.map(l => `<button class="chip" data-layout="${esc(l.id)}">${esc(short(picks, l))}</button>`).join('')}</div>` : line(''), [...maps.map(t => { const l = t.layouts.find(l => l.pic) || t.layouts[0]; return card('track', t.id, l.pic && libPic('track', t.id, l.id, '', 520), l.map && `/img/map/${encodeURIComponent(t.id)}?layout=${encodeURIComponent(l.id)}`, t.name, [t.country, l.length].filter(Boolean).join(', '), t.layouts.some(bots) ? '<span class="tag">Mit Bots</span>' : '') }), ...roads.map(w => card('hero', `shop:${w.kind}:${w.id}`, shelfPic(w), '', w.name, wareLine(w), '<span class="tag go">1 Klick</span>'))], `<button class="link" data-act="allmaps">${ui.allMaps ? 'Weniger zeigen' : 'Alle Maps'}</button>`))
    + shelf('r-bahn', 'rail', 'Deutsche Autobahn', line('Seite geht auf, dort Download klicken, fertig. Gratis-Konto bei OverTake nötig.'), bahn.map(b => card('open', b.id, b.pic, '', b.name, b.sub)), '')
    + marken.map(([id, titel, autos]) => shelf(id, 'rail', titel, line('„1 Klick“ lädt von selbst. „Seite“: dort gratis herunterladen, meist fragt sie nach deiner E-Mail.'), autos.map(w => card('hero', `shop:${w.kind}:${w.id}`, shelfPic(w), '', w.name, wareLine(w), w.direct ? '<span class="tag go">1 Klick</span>' : '<span class="tag">Seite</span>')), '')).join('')
    + shelf('r-click', 'mosaic', 'Neue Autos mit einem Klick', line('Lädt und installiert sich von selbst, dann fährst du.'), click.map((w, n) => card('hero', `shop:${w.kind}:${w.id}`, shelfPic(w).replace('w=520', n ? 'w=520' : 'w=960'), '', w.name, wareLine(w))), '<button class="link" data-go="mods" data-to="1 Klick">Alle ansehen</button>')
    + shelf('r-hyper', 'rail', 'Supersportwagen', line('Ein Klick, und sie gehören dir.'), fast.map(w => card('hero', `shop:${w.kind}:${w.id}`, shelfPic(w), '', w.name, wareLine(w))), '<button class="link" data-go="mods" data-to="store">Zum Store</button>'))
  press('#shelves [data-hero]', b => b.dataset.hero === `${ui.hero?.src}:${ui.hero?.kind}:${ui.hero?.id}`)
  press('#r-maps [data-track]', b => b.dataset.track === cfg.track)
  press('#r-lay [data-layout]', b => b.dataset.layout === cfg.layout)
  press('#r-seats [data-seat]', b => b.dataset.v === mine())
}
function near() { // Freunde, die gerade fahren oder da sind, stehen ganz oben
  const list = inGame() ? [] : S.friends.filter(f => f.online || f.raum).sort((a, b) => b.online - a.online || b.players - a.players).slice(0, 3)
  paint('#near', [libN, S.bereit, list.map(f => [f.id, nameOf(f), f.online, f.raum, f.players, f.max, f.track, f.layout, ready(f)])], () => list.map(f => f.online ? `<div class="near"><span class="lamp ok"></span><p><b>${esc(nameOf(f))}</b>${esc([layout(f.track, f.layout)?.name || f.trackName || f.track, f.players ? `${f.players} von ${f.max} drauf` : 'noch niemand drauf'].filter(Boolean).join(', '))}</p>${ready(f) ? `<button class="btn small" data-act="joinf" data-id="${f.id}">Mitfahren</button>` : '<button class="btn small" data-go="join">Ansehen</button>'}</div>`
    : `<div class="near"><span class="lamp wait"></span><p><b>${esc(who(f))}</b>${esc(there(f))}</p>${S.bereit === f.id ? '' : `<button class="btn small" data-act="bereit" data-id="${f.id}">Bereit</button>`}</div>`).join(''))
}
// ---------- Lobby ----------
const who = f => f.raum?.name || nameOf(f)
const there = f => [{ aus: 'ist da, Server aus', startet: 'startet gerade den Server', laeuft: 'Server läuft' }[f.raum.server], f.raum.map, older(f.raum.v) && 'alte Version'].filter(Boolean).join(', ')
const MOOD = { da: 'ist da', bereit: 'bereit', faehrt: 'fährt', woanders: 'fährt woanders' }
const mood = m => m.stand === 'laedt' ? `lädt Mods, ${m.pct || 0} %` : MOOD[m.stand]
const people = list => list.map(m => `<div class="li"><span class="lamp ${{ bereit: 'ok', faehrt: 'ok', laedt: 'wait' }[m.stand] || ''}"></span><div><b>${esc(m.name)}</b></div><small>${mood(m)}${older(m.v) ? ', alte Version' : ''}</small></div>`).join('')
const big1 = t => t[0].toUpperCase() + t.slice(1)
const both = l => l.length < 2 ? l.join('') : l.slice(0, -1).join(', ') + ' und ' + l.at(-1)
function lobbyNote() { // was gerade zwischen den Launchern los ist
  const on = live() || busy() || inGame(), wait = on ? [] : S.lobby.filter(m => m.stand === 'bereit').map(m => m.name)
  const f = !S.follow && S.friends.find(f => f.id === S.bereit), call = inGame() ? null : S.friends.find(f => f.called && f.id !== S.bereit && f.called !== ui.deaf)
  return [[wait, f?.id, f && who(f), f?.raum?.server, call?.id, call && who(call)], (call ? `<div class="go"><p><b>${esc(who(call))} ruft dich.</b> Es geht los.</p><button class="btn ghost" data-act="deaf" data-id="${call.id}">Jetzt nicht</button><button class="btn" data-act="bereit" data-id="${call.id}">Mitfahren</button></div>` : '')
    + (wait.length ? `<div class="go"><p><b>${esc(both(wait))} ${wait.length > 1 ? 'sind' : 'ist'} bereit.</b> Starte den Server, dann geht es von allein los.</p><button class="btn" data-act="fahr" data-id="${esc(mine())}">Losfahren</button></div>` : '')
    + (f ? `<div class="go"><p><b>Du bist bereit.</b> ${f.raum?.server === 'startet' ? `${esc(who(f))} startet gerade den Server.` : `Sobald der Server von ${esc(who(f))} läuft, geht es von allein los.`}</p><button class="btn" data-act="bereit" data-id="">Doch nicht</button></div>` : '')]
}
function pickCar(id, more) { // dein Auto; wer schon Autos für alle ausgesucht hat, behält das alte auf dem Server
  if (!car(id)) return
  const was = cfg.car, cars = was && was !== id && cfg.cars.length && !cfg.cars.includes(was) ? [was, ...cfg.cars] : cfg.cars
  ui.hero = { src: 'lib', kind: 'car', id }
  change({ car: id, cars, ...id !== was && { skin: '' }, ...more })
}
const heroItem = () => { const h = ui.hero; return !h ? null : h.src === 'lib' ? car(h.id) : shopList(h.kind)?.find(w => w.id === h.id) }
function hero() {
  const h = ui.hero
  if (!h) return paint('#hero', [S.scanning, LIB.cars.length], () => `<div class="hero"><div class="in"><h1>${S.scanning ? 'Deine Autos werden eingelesen' : 'Hol dir dein erstes Auto'}</h1></div></div>`)
  const c = heroItem(), lib = h.src === 'lib'
  const f = facts(lib ? infoOf('car', h.id) : `/api/katalog/${h.kind}/${encodeURIComponent(h.id)}`)
  const w = !lib && f?.specs ? f : c
  const nums = lib ? (f?.rows || []).filter(([k]) => ['Leistung', 'Drehmoment', 'Gewicht', 'Höchsttempo', '0 auf 100', 'Antrieb'].includes(k)) : factsOf(w).filter(([k]) => ['Leistung', 'Drehmoment', 'Gewicht', 'Höchsttempo', '0 auf 100', '0 auf 96', 'Länge', 'Baujahr'].includes(k))
  paint('#hero', [h, libN, lib && h.id === cfg.car && cfg.skin], () => `<div class="hero">${!lib || c.pic ? `<img alt="" class="${lib ? 'studio' : ''}" src="${lib ? myPic(h.id, 1600) : `/img/shop-${h.kind}/${encodeURIComponent(h.id)}?w=1600&n=1`}">` : ''}<div class="in"></div></div>`)
  const by = lib ? c.brand && !c.name.includes(c.brand) ? c.brand : '' : c.by && 'Mod von ' + c.by
  const [meter, rest] = bars(nums)
  paint('#hero .in', [h, nums], () => `<div>${by ? `<p class="by">${esc(by)}</p>` : ''}<h1${c.name.length > 24 ? ' class="long"' : ''}>${esc(c.name)}</h1>${meter}${meter && !lib && w.note ? `<small>${esc(w.note)}</small>` : ''}${rows(rest, 3)}</div><button class="btn" data-big="${h.src}:${h.kind}:${esc(h.id)}">Alle Angaben</button>`)
}
async function fahr(id) { // Auto wählen, Server starten, reinfahren
  ui.again = () => fahr(id)
  if (live() && garage(S.active).includes(id)) return enter('', id)
  if (!car(id)) { toast(LIB.cars.length ? 'Such dir links ein Auto aus.' : 'Hol dir zuerst ein Auto.', true); return LIB.cars.length ? acts.garage() : go('mods') }
  const on = live()
  if (on && S.live.players.length && !sure('fahr' + id, 'Dein Auto steht noch nicht auf dem Server. Er startet dafür neu, alle kommen von selbst zurück. Dafür noch einmal klicken.')) return
  if (!on && busy()) {
    await run('/api/stop', {})
    for (let n = 0; n < 60 && busy(); n++) { await new Promise(r => setTimeout(r, 150)); await tick() } // erst wenn der alte weg ist, geht der neue
  }
  clearTimeout(saver); pickCar(id); clearTimeout(saver)
  const save = async () => { const r = await api('/api/settings', cfg); cfg = S.settings = r.settings; S.plan = r.plan; dirty = 0 }
  try {
    await save()
    const l = layout(cfg.track, cfg.layout)
    if (!on && cfg.mode === 'traffic' && l && !bots(l)) { cfg.mode = 'cruise'; await save(); toast('Diese Map kann keine Bots. Ihr fahrt unter euch.') }
  } catch (e) { return toast(e.message, true) }
  if (!S.plan.ready) { toast(S.plan.errors[0], true); return S.plan.errors[0]?.includes('Auto') ? acts.garage() : acts.where() }
  ui.ride = id; ui.rideAt = Date.now()
  if (!await run(on ? '/api/renew' : '/api/start', {})) ui.ride = ''
}
const must = f => f.needs.filter(n => !n.extra) // ohne das geht es nicht
const ready = f => f.online && !must(f).length && !(f.locked && !f.password)
const nameOf = f => f.title || f.name || f.raum?.name || (f.code ? 'Freund ' + f.code.slice(-4) : `${f.host}:${f.port}`)
function follow() { // nach „Fahren“ und „Laden und reinfahren“ von selbst weitermachen
  if (ui.ride) {
    if (live() && S.active && garage(S.active).includes(ui.ride)) { const id = ui.ride; ui.ride = ''; enter('', id) }
    else if (['failed', 'stopped'].includes(S.status) || live() && !S.soon && Date.now() - ui.rideAt > 5000) ui.ride = '' // hat nicht geklappt
  }
  const f = ui.go && S.friends.find(f => f.id === ui.go), loading = f && S.mods.jobs.some(j => ['loading', 'queued', 'working'].includes(j.state) && f.needs.some(n => n.id === j.title))
  if (f && !loading && !S.scanning) {
    const left = must(f)
    if (!left.length && f.online) { ui.go = ''; enter(f.id, seatOf(f)) }
    else if (S.mods.jobs.some(j => j.state === 'error' && left.some(n => n.id === j.title))) { ui.go = ''; toast('Nicht alle Mods sind angekommen. Klick noch einmal auf „Laden und reinfahren“.', true) }
    else if (left.length && left.every(n => !n.load)) { ui.go = ''; toast(`Geladen. Es fehlt noch: ${left.map(n => n.name).slice(0, 3).join(', ')}. Das kann der Launcher nicht holen.`, true) }
  }
  const j = ui.want && S.mods.jobs.find(j => j.title === ui.want)
  if (!j || !['done', 'error'].includes(j.state)) return
  const got = j.results?.find(r => r.kind === 'car' && car(r.id))
  if (j.state === 'done' && !got) return // Bibliothek wird gerade neu eingelesen
  const name = ui.want; ui.want = ''
  if (!got) return toast(`${name}: ${j.text}`, true)
  ui.hero = { src: 'lib', kind: 'car', id: got.id }
  if (page === 'home' && document.hasFocus() && !live() && !busy() && !inGame()) fahr(got.id); else toast(`${name} ist installiert.`)
}
async function enter(id, carId, more) { // auf einen Server, eigener = leere Nummer
  ui.last = { id, car: carId }
  const v = await run('/api/join', { id, car: carId, ...more })
  if (v) toast(v.coming ? 'Assetto Corsa wird gestartet' : 'Der Content Manager zeigt gleich den Server. Dort trittst du bei.')
  return v
}
// Autos eines Servers mit freien Plätzen, zum Aussuchen
const seatRow = (list, on, id) => list.length ? `<div class="seats">${list.map(c => `<button data-seat="${esc(id)}" data-v="${esc(c.id)}" aria-pressed="${c.id === on}" ${c.have && c.free ? '' : 'disabled'} title="${esc(c.name)}"><span class="pic">${icon('car')}${c.have ? `<img loading="lazy" decoding="async" alt="" src="${id ? libPic('car', c.id, '', '', 360) : myPic(c.id, 360)}">` : ''}</span><b>${esc(c.name)}</b><small>${!c.have ? 'Fehlt dir' : c.free ? c.free + ' frei' : 'Alle vergeben'}</small></button>`).join('')}</div>` : ''
const seatOf = f => { const ok = c => c.have && c.free > 0; return (f.seats.find(c => c.id === f.car && ok(c)) || f.seats.find(ok))?.id || '' }


// ---------- Freunde ----------
function join() {
  const R = $('#page-join')
  paint(R, 'join', () => `<div class="page"><div class="scroll"><div class="enter"><form data-form="friend"><label for="code">Bei Freunden mitfahren</label><input type="text" id="code" name="text" placeholder="Einladung einfügen: Code, ganze Nachricht oder IP:Port" autocomplete="off"><button class="btn hot">Hinzufügen</button><small>Den Code bekommst du von dem, der den Server startet. Was dir fehlt, lädt der Launcher.</small></form></div><div id="srv"></div></div></div>`)
  const jobs = S.mods.jobs.filter(j => ['loading', 'queued', 'working'].includes(j.state))
  const box = $('#srv'); if (typing(box)) return
  paint(box, [S.friends.map(f => ({ ...f, ping: 0 })), jobs, libN, S.bereit], () => [...S.friends].sort((a, b) => b.online - a.online || !!b.raum - !!a.raum).map(f => server(f, jobs)).join('') || '<div class="empty"><p>Noch kein Server gespeichert. Frag deine Freunde nach dem Code, danach steht der Server immer hier.</p></div>')
}
function server(f, jobs) {
  const t = track(f.track), l = t?.layouts.find(x => x.id === f.layout), need = must(f), off = need.find(n => n.site), miss = need.filter(n => !n.kunos && !n.site), get = miss.filter(n => n.load), cannot = miss.filter(n => !n.load), dlc = need.filter(n => n.kunos), other = f.needs.length - need.length
  const mine = jobs.filter(j => f.needs.some(n => n.id === j.title)), sum = get.reduce((a, n) => a + n.size, 0)
  const lines = []
  if (!f.online && f.raum) lines.push(big1(there(f)) + '.', ...f.raum.server === 'laeuft' && f.note ? [f.note] : [], ...f.raum.leute.length ? ['In der Lobby: ' + f.raum.leute.slice(0, 8).map(m => `${m.name} (${mood(m)})`).join(', ')] : [])
  else if (!f.checked) lines.push('Wird abgefragt …')
  else if (!f.online) lines.push(f.note || 'Gerade offline oder nicht erreichbar.')
  else {
    lines.push([l?.name || t?.name || f.trackName || f.track, { traffic: 'mit Verkehr', cruise: 'nur Spieler', race: 'Rennen' }[f.mode], f.weather && `${clock(f.minutes)} Uhr, ${wx(f.weather)}`].filter(Boolean).join(', '))
    lines.push(f.players ? `Drauf sind ${f.drivers.slice(0, 6).join(', ')}${f.drivers.length > 6 ? ` und ${f.drivers.length - 6} weitere` : ''}.` : 'Noch niemand drauf.')
    if (get.length) lines.push(`Dir ${get.length === 1 ? 'fehlt 1 Mod' : `fehlen ${get.length} Mods`}${sum ? ` (${size(sum)})` : ''}${get.some(n => n.why === 'other') ? ', oder du hast eine andere Version' : ''}.`)
    if (cannot.length) lines.push(`Selbst besorgen: ${cannot.map(n => n.name).slice(0, 4).join(', ')}${cannot.length > 4 ? ` und ${cannot.length - 4} weitere` : ''}`)
    if (off) lines.push('Die Map gibt es nur beim Shutoko Revival Project. Dort herunterladen, installiert wird von selbst.')
    if (dlc.length) lines.push(`Aus dem Spiel oder einem DLC fehlt dir: ${dlc.map(n => n.name).slice(0, 4).join(', ')}`)
    if (other) lines.push(`Bei ${many(other, 'Auto', 'Autos')} hast du eine andere Fassung. Mitfahren geht trotzdem.`)
    if (cannot.length || dlc.length) lines.push('Fehlt eins der Autos, kann das Spiel beim Laden abstürzen.')
  }
  const done = mine.reduce((a, j) => a + j.done, 0), all = mine.reduce((a, j) => a + j.total, 0)
  const act = mine.length ? `<b>Mods werden geladen</b><div class="bar ${all ? '' : 'idle'}"><i style="width:${all ? done / all * 100 + '%' : ''}"></i></div><small class="soft">Noch ${mine.length}</small>`
    : !f.online ? (S.bereit === f.id ? '<button class="btn" data-act="bereit" data-id="">Doch nicht</button><small class="soft">Fährt los, sobald der Server läuft</small>' : `<button class="btn hot" data-act="bereit" data-id="${f.id}">Bereit</button><small class="soft">Fährt dann von allein los</small>`) + (f.code && !f.raum ? `<button class="btn small ghost" data-act="retry" data-id="${f.id}">Nochmal versuchen</button>` : '')
      : f.locked && !f.password ? `<form data-form="pw" data-id="${f.id}" style="display:grid;gap:8px"><input type="text" name="pw" placeholder="Passwort" aria-label="Passwort"><button class="btn hot">Merken</button></form>`
        : off ? `<button class="btn hot" data-open="srp" data-kind="tracks">Map holen</button><button class="btn small ghost" data-act="joinf" data-id="${f.id}" data-force="1">Trotzdem reinfahren</button>`
        : get.length ? `<button class="btn hot" data-act="load" data-id="${f.id}">Laden und reinfahren</button><button class="btn small ghost" data-act="joinf" data-id="${f.id}" data-force="1">Trotzdem reinfahren</button>`
        : need.length ? `<button class="btn" data-act="joinf" data-id="${f.id}" data-force="1">Trotzdem reinfahren</button>`
          : `<button class="btn hot" data-act="joinf" data-id="${f.id}">Reinfahren</button>${S.driver.direct ? `<button class="btn small ghost" data-act="joinw" data-id="${f.id}">Im Content Manager</button>` : ''}`
  return `<article class="srv ${f.online ? '' : 'off'}"><div class="pic">${icon('road')}${(l || t?.layouts[0])?.pic ? `<img alt="" src="/img/track/${encodeURIComponent(f.track)}?w=520&layout=${encodeURIComponent((l || t.layouts[0]).id)}">` : ''}</div>
    <div class="m"><b><span class="lamp ${f.online ? 'ok' : f.raum ? 'wait' : ''}" style="display:inline-block;margin-right:9px"></span>${esc(nameOf(f))}</b>${lines.map(x => `<p class="soft">${esc(x)}</p>`).join('')}</div>
    <div class="a">${act}<button class="btn small ghost" data-act="forget" data-id="${f.id}">${icon('trash')}Entfernen</button></div>
    ${f.online && f.seats.length ? `<div class="more">${seatRow(f.seats, seatOf(f), f.id)}${f.rules.length ? `<p class="soft">Regeln: ${esc(f.rules.join(', '))}</p>` : ''}</div>` : ''}</article>`
}


// ---------- Bestenliste ----------
const lapTime = ms => `${Math.floor(ms / 60000)}:${pad(Math.floor(ms / 1000) % 60)},${String(ms % 1000).padStart(3, '0')}`
const zahl = n => num(n) // num kommt erst mit app.js
const ARTEN = { punkte: ['Endlos', zahl], sprint: ['Sprint', zahl], lang: ['Lang', zahl], drift: ['Drift', zahl], runden: ['Runden', lapTime], duelle: ['Duelle', zahl] }
const FAHRTEN = { punkte: 'Bis zum dritten Crash, ohne Uhr.', sprint: 'So viele Punkte wie möglich in 3 Minuten.', lang: 'So viele Punkte wie möglich in 10 Minuten.', drift: 'Der beste einzelne Drift.', runden: 'Schnellste Runde ohne Abkürzen.', duelle: 'Gewonnene Duelle.' }
let RANG = { namen: [], stufen: {}, ich: '' }
const stufen = art => RANG.stufen[art === 'punkte' ? 'endlos' : art]
const rang = (art, n) => { const s = stufen(art); return s ? s.filter(x => n >= x).length : -1 }
const records = (list, art, n) => list.slice(0, n).map((r, i) => `<div class="li"><span class="n">${i + 1}</span><div><b>${esc(r.name)}</b>${r.auto ? `<small>${esc(r.auto)}</small>` : ''}</div><span class="pt">${ARTEN[art][1](r.wert)}</span></div>`).join('')
const komma = (n, k = 1) => n.toLocaleString('de-DE', { minimumFractionDigits: k, maximumFractionDigits: k })
// Die Tabelle: bei Punkten fürs Überholen steht dabei, wie sie zustande kamen.
function table(list, art) {
  const run = !!stufen(art), day = t => t ? new Date(t * 1000).toLocaleDateString('de-DE', { day: '2-digit', month: '2-digit' }) : ''
  const cells = r => run ? r.fahrt ? ['x' + komma(r.fahrt.kombi), num(r.fahrt.zahl), num(r.fahrt.kmh) + ' km/h', komma(r.fahrt.km) + ' km', `${Math.floor(r.fahrt.sek / 60)}:${pad(r.fahrt.sek % 60)}`] : ['', '', '', '', ''] : [day(r.am)]
  return `<table class="rang"><thead><tr><th></th><th>Fahrer</th><th>${art === 'runden' ? 'Zeit' : art === 'duelle' ? 'Siege' : 'Punkte'}</th>${(run ? ['Kombi', 'Überholt', 'Schnitt', 'Strecke', 'Zeit'] : ['Am']).map(h => `<th>${h}</th>`).join('')}</tr></thead><tbody>${list.map((r, i) =>
    `<tr${r.name === RANG.ich ? ' class="ich"' : ''}><td>${i + 1}</td><td><b>${esc(r.name)}</b><small>${esc([run ? RANG.namen[rang(art, r.wert)] : '', r.auto].filter(Boolean).join(', '))}</small></td><td>${ARTEN[art][1](r.wert)}</td>${cells(r).map(c => `<td>${c}</td>`).join('')}</tr>`).join('')}</tbody></table>`
}
// Wo stehe ich, und wie viel fehlt bis zum nächsten Rang?
function standing(list, art) {
  const i = list.findIndex(r => r.name === RANG.ich), s = stufen(art)
  if (i < 0 || !s) return ''
  const w = list[i].wert, k = rang(art, w), from = k ? s[k - 1] : 0, next = s[k]
  return `<div class="stand"><b>${esc(RANG.namen[k])}</b><span class="soft">Du bist auf Platz ${i + 1}.${next ? ` Noch ${num(next - w)} Punkte bis ${esc(RANG.namen[k + 1])}.` : ' Höher geht es nicht.'}</span><i style="--p:${next ? Math.round((w - from) / (next - from) * 100) : 100}%"></i></div>`
}
let tafeln = [], tafelAt = 0, tafelOf = null
function board() {
  const from = S.friends.filter(f => f.online && f.launcher), who = from.some(f => f.id === ui.tafF) ? ui.tafF : ''
  if (tafelOf !== who || Date.now() - tafelAt > 10000) {
    if (tafelOf !== who) tafeln = null
    tafelOf = who; tafelAt = Date.now()
    api('/api/tafel?friend=' + encodeURIComponent(who)).then(v => { if (tafelOf === who) { tafeln = v; if (ui.tafF === null) ui.tafF = v.length ? '' : from[0]?.id || ''; render() } }, () => { tafeln ||= [] })
  }
  const list = (tafeln || []).filter(t => Object.keys(t.boards).length), key = t => t.track + '|' + t.layout, here = (S.active || cfg).track
  const on = list.find(t => key(t) === ui.tafM) || list.find(t => t.track === here) || list[0]
  const arts = Object.keys(ARTEN).filter(a => on?.boards[a]), art = arts.includes(ui.tafA) ? ui.tafA : arts[0]
  const rows = on ? on.boards[(ui.tafW && art !== 'drift' && art !== 'duelle' ? 'woche:' : '') + art] || [] : []
  paint('#page-board', [who, from.map(f => [f.id, nameOf(f)]), tafeln && list, on && key(on), libN, art, ui.tafW, RANG], () => `<div class="page"><div class="head"><h2>Bestenliste</h2>${from.length ? `<div class="chips">${[['', 'Mein Server'], ...from.map(f => [f.id, nameOf(f)])].map(([v, n]) => `<button class="chip" data-chip="tafF" data-v="${esc(v)}" aria-pressed="${v === who}">${esc(n)}</button>`).join('')}</div>` : ''}</div>
    ${!tafeln ? '<p class="soft">Wird geladen …</p>' : !on ? '<div class="empty"><p>Noch keine Rekorde. Punkte fürs Überholen, Drifts, Runden und Duelle stehen hier von selbst, sobald ihr auf dem Server fahrt.</p></div>' : `<div class="chart"><div class="scroll">${list.map(t => { const l = layout(t.track, t.layout) || track(t.track)?.layouts[0]; return `<button class="g" data-chip="tafM" data-v="${esc(key(t))}" aria-pressed="${t === on}">${l?.pic ? `<img loading="lazy" alt="" src="${libPic('track', t.track, l.id, '', 160)}">` : '<i></i>'}<span><b>${esc(t.name || t.track)}</b><small>${Object.keys(ARTEN).filter(a => t.boards[a]).map(a => ARTEN[a][0]).join(', ')}</small></span></button>` }).join('')}</div>
      <div class="scroll"><div class="chips">${arts.map(a => `<button class="chip" data-chip="tafA" data-v="${a}" aria-pressed="${a === art}">${ARTEN[a][0]}</button>`).join('')}
        ${art === 'drift' || art === 'duelle' ? '' : `<span class="wann">${[['', 'Immer'], ['1', 'Diese Woche']].map(([v, n]) => `<button class="chip" data-chip="tafW" data-v="${v}" aria-pressed="${v === ui.tafW}">${n}</button>`).join('')}</span>`}</div>
        <p class="soft">${FAHRTEN[art]}</p>${rows.length ? standing(rows, art) + table(rows, art) : '<p class="soft">Diese Woche steht hier noch nichts.</p>'}
        ${who ? '' : `<button class="btn small ghost" data-act="dropboard" data-track="${esc(on.track)}" data-layout="${esc(on.layout)}" style="margin-top:18px">${icon('trash')}Liste dieser Map löschen</button>`}</div>`}</div>`)
}
