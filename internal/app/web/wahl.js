'use strict'
// Die drei Schritte: erst das Auto, dann die Map, dann das Wetter. Bei „Fahren“
// und bei „Hosten“ gleich. Dazu in jedem Schritt „Installiert“ und „Alle“.

const HOSTPART = { car: 'cars', map: 'track', wx: 'sky' }
const stepNow = () => page === 'home' ? ui.step : page === 'host' ? Object.keys(HOSTPART).find(k => HOSTPART[k] === part) || '' : ''
function steps() {
  const on = stepNow(), el = $('#steps'), host = page === 'host'
  el.hidden = !on || !S.setup.found
  if (el.hidden) return
  const s = cfg, anzahl = host ? garage(s).filter(car).length : 0, l = layout(s.track, s.layout)
  const list = [['car', host ? 'Autos' : 'Auto', anzahl > 1 ? anzahl + ' Autos' : car(mine())?.name || 'Noch keins'],
    ['map', 'Map', track(s.track)?.name || l?.name || 'Noch keine'],
    ['wx', 'Wetter', `${s.realTime ? 'Jetzt' : clock(s.minutes)}, ${wx(s.weather)}`]]
  paint(el, [on, list], () => list.map(([k, n, v], i) => `<button data-wiz="${k}" ${k === on ? 'aria-current="step"' : ''}><i>${i + 1}</i><span><b>${n}</b><small>${esc(v)}</small></span></button>`).join(''))
}
function wiz(id) { // zu einem Schritt, jeder geht auch einzeln
  if (page === 'host') part = HOSTPART[id]; else { page = 'home'; ui.step = id }
  ui.setQ = ''; render(); tick()
  const box = $('main>section:not([hidden]) .home'); if (box) box.scrollTop = 0
}
const backSlot = step => slot('#b-one', { act: 'back' }, 'Zurück', { car: 'Start', map: 'Auto', wx: 'Map' }[step], '', 'back')

// ---------- Start ----------
function welcome() {
  const n = S.friends.filter(f => f.online || f.raum).length
  paint('#page-start', [live(), n], () => `<div class="start"><h1>Was willst du machen?</h1><div class="ways">
    <button class="way" data-act="fahren"><img alt="" src="himmel/gold.jpg"><span><b>Fahren</b><small>Auto, Map und Wetter aussuchen, dann los</small></span></button>
    <button class="way" data-act="hosten"><img alt="" src="himmel/nacht.jpg"><span><b>Hosten</b><small>${live() ? 'Dein Server läuft' : 'Dein Server für dich und deine Freunde'}</small></span></button>
  </div><button class="btn ghost" data-go="join">Bei Freunden mitfahren${n ? `, ${n} gerade da` : ''}</button></div>`)
}

// ---------- Installiert oder alle ----------
const tabOf = kind => ui.tab[kind] || (S.scanning && !LIB.cars.length || (kind === 'car' ? LIB.cars.some(c => !c.traffic) : LIB.tracks.length) ? 'own' : 'all')
function tabs(kind) {
  const on = tabOf(kind), p = POOL[kind], have = kind === 'car' ? LIB.cars.filter(c => !c.traffic).length : LIB.tracks.length
  return `<div class="tabs" role="tablist">${[['own', 'Installiert', have], ['all', 'Alle', p && !p.wait ? p.list.length : 0]].map(([v, n, z]) => `<button role="tab" data-tab="${kind}:${v}" aria-selected="${v === on}">${n}${z ? `<i>${num(z)}</i>` : ''}</button>`).join('')}</div>`
}

// Alle Listen aus dem Katalog, die großen Sammellisten zuletzt.
const LISTS = {
  car: ['cars', 'geil', ...'bmw audi porsche mercedes volkswagen ferrari lamborghini mclaren pagani nissan toyota honda mazda ford hypercars european jdm american classic race free'.split(' ').map(n => 'arc-' + n)],
  track: ['tracks', ...'autobahn freeroam touge best drift laser'.split(' ').map(n => 'arc-' + n)]
}
const POOL = {}
const grade = w => w.direct ? 0 : w.kind === 'geil' ? 1 : w.price ? 3 : w.kind.startsWith('arc-') ? 1 : 2
function pool(kind) { // jeder Mod nur einmal, mit allen Listen, in denen er steht
  const got = LISTS[kind].map(k => (shopList(k), [k, SHOP[k]]))
  const sig = got.map(([, v]) => Array.isArray(v) ? v.length : typeof v === 'string' ? 'x' : '').join()
  if (POOL[kind]?.sig === sig) return POOL[kind]
  const by = new Map()
  for (const [k, list] of got) if (Array.isArray(list)) for (const w of list) {
    const key = bare(w.name), e = by.get(key)
    if (!e) by.set(key, { w, in: new Set([k]), tags: new Set(w.tags) })
    else { e.in.add(k); w.tags.forEach(t => e.tags.add(t)); if (grade(w) < grade(e.w)) e.w = w }
  }
  return POOL[kind] = { sig, list: [...by.values()], wait: got.filter(([, v]) => v === null).length, bad: got.filter(([, v]) => typeof v === 'string').length }
}
const named = re => e => re.test(e.w.name)
const listed = (re, ...lists) => e => lists.some(k => e.in.has(k)) || re.test(e.w.name)
const tagged = (t, re) => e => e.tags.has(t) || !!re?.test(e.w.name)
const SORTEN = {
  car: [['Alle'], ['1 Klick', e => e.w.direct], ['BMW', listed(/^bmw\b/i, 'arc-bmw')], ['Mercedes', listed(/mercedes|\bamg\b/i, 'arc-mercedes')], ['Porsche', listed(/porsche/i, 'arc-porsche')], ['Audi', listed(/\baudi\b/i, 'arc-audi')], ['VW', listed(/volkswagen|\bvw\b/i, 'arc-volkswagen')],
    ['Supersport', listed(SUPER, 'arc-hypercars')], ['Japan', listed(/nissan|toyota|honda|mazda|subaru|mitsubishi|skyline|supra|lexus/i, 'arc-jdm')], ['USA', listed(/ford|chevrolet|dodge|corvette|mustang|shelby/i, 'arc-american')], ['Klassiker', e => e.in.has('arc-classic')], ['Rennwagen', listed(/\bgt[234e]\b|\bdtm\b|formula|\blmp\d?\b/i, 'arc-race')]],
  track: [['Alle'], ['1 Klick', e => e.w.direct], ['Autobahn', listed(/highway|autobahn|motorway|freeway|expressway|shutoko/i, 'arc-autobahn')], ['Freeroam', listed(/free ?roam/i, 'arc-freeroam')], ['Touge', listed(/touge|akina|haruna|irohazaka|usui|happogahara/i, 'arc-touge')],
    ['Rundkurs', tagged('Rundkurs')], ['Bergstrecke', tagged('Bergstrecke')], ['Drift', e => e.in.has('arc-drift') || e.tags.has('Drift')], ['Stadt', tagged('Stadt', /city|downtown/i)], ['Vermessen', e => e.in.has('arc-laser')]]
}
const PAGE = 48
function found(kind) { // was gerade passt: Neues zuerst, davon zuerst, was mit einem Klick geht
  const p = pool(kind), f = ui['f' + kind], q = ui['q' + kind], fit = SORTEN[kind].find(x => x[0] === f)?.[1]
  const stufe = kind === 'car' ? ui.fps : 'all', key = [p.sig, f, q, libN, stufe].join('|'), vorn = kind === 'car' ? (a, b) => reiheWare(a) - reiheWare(b) : () => 0
  if (p.key === key) return p.out
  p.key = key
  const out = p.list.filter(e => (!fit || fit(e)) && inStufe(psVon(e.w), stufe) && hit(q, e.w.name, e.w.country, e.w.by, e.w.year, ...e.tags)).map(e => e.w)
    .sort((a, b) => owned(a) - owned(b) || vorn(a, b) || b.direct - a.direct || (b.likes || 0) - (a.likes || 0) || a.name.localeCompare(b.name))
  return p.out = kind === 'car' ? bunt(out) : out
}
function regale(kind) { // Vorschläge, solange nichts gesucht wird
  const shelf = (title, text, items) => items.length ? `<section class="shelf"><header><h2>${title}</h2><p>${text}</p></header><div class="rail">${items.join('')}</div></section>` : ''
  const fresh = list => list.filter(w => stock(w) !== 'Hast du')
  if (kind === 'track') {
    const bahn = BAHN.filter(b => !LIB.tracks.some(x => b.da.test(x.name) || b.da.test(x.id)))
    const roads = fresh(pool(kind).list.map(e => e.w).filter(w => w.direct && /expressway|transf|akina|irohazaka|pikes|isle of|haruna|norway|dragon|touge|top gear/i.test(w.name))).slice(0, 10)
    return shelf('Deutsche Autobahn', 'Seite geht auf, dort Download klicken, fertig. Gratis-Konto bei OverTake nötig.', bahn.map(b => card('open', b.id, b.pic, '', b.name, b.sub)))
      + shelf('Straßen mit einem Klick', 'Lädt und installiert sich von selbst.', roads.map(ware))
  }
  const all = fresh(pool(kind).list.map(e => e.w)).sort((a, b) => reiheWare(a) - reiheWare(b) || b.direct - a.direct)
  const beste = re => einmal(all.filter(w => re.test(w.name) && reiheWare(w) < 4e7)).slice(0, 14).map(ware) // ohne Lahmes
  const fast = best(all.filter(w => w.direct && !DE_KERN.test(w.name) && SUPER.test(w.name)), 14)
  return shelf('BMW', 'Die schärfsten zuerst. „1 Klick“ lädt von selbst, sonst geht die Seite des Erstellers auf.', beste(/\bbmw\b/i))
    + shelf('Mercedes-AMG', 'AMG und Brabus', beste(/mercedes|\bamg\b|brabus/i))
    + shelf('Audi', 'RS, R8 und Rennwagen', beste(/\baudi\b/i))
    + shelf('Porsche und VW', '911, GT und Golf', beste(/porsche|volkswagen|\bvw\b/i))
    + shelf('Supersportwagen', 'Ein Klick, und sie gehören dir.', fast.map(ware))
}
function alle(el, kind) { // der ganze Katalog mit Suche, Sorten und allen Treffern
  const f = ui['f' + kind], q = ui['q' + kind]
  const stufe = kind === 'car' ? ui.fps : 'all'
  paint(el, ['alle', kind, f, stufe], () => `<div class="alle"><div class="tools">${find('q' + kind, kind === 'car' ? 'In allen Autos suchen' : 'In allen Maps suchen', 'long')}${chips('f' + kind, SORTEN[kind].map(x => [x[0], x[0]]), f)}${kind === 'car' ? chips('fps', PS_STUFEN, ui.fps) : ''}</div>
    <div class="tips"></div><p class="soft count" aria-live="polite"></p><div class="grid${kind === 'track' ? ' maps' : ''} wares"></div><button class="btn wide mehr" data-more="${kind}"></button>${kind === 'car' ? mehrAutos() : ''}</div>`)
  const p = pool(kind), list = found(kind), n = PAGE * (ui.more[kind] || 1), shown = list.slice(0, n), tips = f === 'Alle' && !q && stufe === 'all'
  paint($('.tips', el), ['tips', kind, tips && p.sig, libN], () => tips ? regale(kind) : '')
  const count = $('.count', el)
  count.textContent = [p.list.length ? many(list.length, 'Treffer', 'Treffer') : '', p.wait ? 'der Katalog lädt noch' : '', p.bad ? 'ein Teil ist gerade nicht erreichbar' : ''].filter(Boolean).join(', ')
  paint($('.wares', el), ['wares', kind, shown.map(w => w.kind + w.id), p.wait && !p.list.length, p.bad], () => shown.map(ware).join('')
    || (p.wait ? '' : p.bad && !p.list.length ? '<div class="empty" style="grid-column:1/-1"><p>Der Katalog ist gerade nicht erreichbar.</p><button class="btn" data-act="again">Noch einmal versuchen</button></div>' : '<div class="empty" style="grid-column:1/-1"><p>Nichts gefunden.</p></div>'))
  const more = $('.mehr', el); more.hidden = list.length <= n; more.textContent = `Mehr zeigen, noch ${num(list.length - n)}`
  knoepfe(el)
}
function knoepfe(el) { // jeder Ladeknopf sagt, wie weit sein Mod ist
  $$('[data-act=order]', el).forEach(b => {
    const w = shopList(b.dataset.kind)?.find(w => w.id === b.dataset.id), t = w && stock(w)
    if (!w || b.textContent === t) return
    b.textContent = t; b.disabled = t !== 'Laden' && t !== 'Zur Seite'; b.classList.toggle('hot', t === 'Laden')
  })
}

// ---------- Das Gewählte groß ----------
function buehne() { // dein Auto: ganz zu sehen, daneben die Balken
  const id = mine(), c = car(id)
  if (!c) return paint('#hero', ['leer', S.scanning], () => `<div class="stage leer"><h1>${S.scanning ? 'Deine Autos werden eingelesen' : 'Such dir unter „Alle“ dein erstes Auto aus'}</h1></div>`)
  const f = facts(infoOf('car', id)), nums = (f?.rows || []).filter(([k]) => ['Leistung', 'Drehmoment', 'Gewicht', 'Höchsttempo', '0 auf 100', 'Antrieb', 'Baujahr'].includes(k))
  const [meter, rest] = bars(nums)
  paint('#hero', ['car', id, libN, id === cfg.car && cfg.skin, !!f], () => `<div class="stage"><button class="view" data-big="lib:car:${esc(id)}" aria-label="Groß ansehen">${icon('car')}${c.pic ? `<img alt="" src="${myPic(id, 1600)}">` : ''}</button>
    <div class="info">${c.brand && !c.name.includes(c.brand) ? `<p class="by">${esc(c.brand)}</p>` : ''}<h1>${esc(c.name)}</h1>${meter}${rows(rest, 2)}<button class="btn" data-big="lib:car:${esc(id)}">Alle Angaben</button></div></div>`)
}
function road() { // die gewählte Map
  const t = track(cfg.track), l = layout(cfg.track, cfg.layout) || t?.layouts[0]
  if (!l) return paint('#hero', ['keine', S.scanning], () => `<div class="stage leer"><h1>${S.scanning ? 'Deine Maps werden eingelesen' : 'Such dir unter „Alle“ eine Map aus'}</h1></div>`)
  const q = '?layout=' + encodeURIComponent(l.id), id = encodeURIComponent(t.id)
  const info = [['Länge', l.length], ['Boxen', l.pits && String(l.pits)], ['Land', t.country], ['Verkehr', bots(l) ? 'Bots fahren mit' : 'ohne Bots']].filter(r => r[1])
  paint('#hero', ['map', t.id, l.id, libN], () => `<div class="stage"><button class="view" data-act="fullroad" aria-label="Groß ansehen">${icon('road')}${l.pic ? `<img alt="" src="/img/track/${id}${q}&w=1600">` : ''}${l.map ? `<img class="map" alt="" src="/img/map/${id}${q}">` : ''}</button>
    <div class="info"><h1>${esc(t.name)}</h1>${t.layouts.length > 1 ? `<div class="chips">${t.layouts.map(x => `<button class="chip" data-layout="${esc(x.id)}" aria-pressed="${x.id === l.id}">${esc(short(t, x))}</button>`).join('')}</div>` : ''}${rows(info)}<div id="way"></div><button class="btn" data-act="fullroad">Alle Angaben</button></div></div>`)
  way(t, l)
}

// ---------- Was schon installiert ist ----------
function rack() { // alle eigenen Autos, die schärfsten deutschen zuerst
  const all = LIB.cars.filter(c => !c.traffic), list = all.filter(c => hit(ui.garQ, c.name, c.brand, c.id, c.class)).sort((a, b) => reiheCar(a) - reiheCar(b) || a.name.localeCompare(b.name))
  const shown = !ui.allCars && !ui.garQ ? list.slice(0, 24) : list
  $('#garage-n').textContent = all.length ? num(all.length) : ''
  const more = $('#allcars'); more.hidden = !!ui.garQ || list.length <= 24; more.textContent = ui.allCars ? 'Weniger zeigen' : `Alle ${num(list.length)} zeigen`
  paint('#garage', [libN, ui.garQ, shown.length, cfg.light, S.scanning && !all.length], () => shown.map(c => card('own', c.id, c.pic && '/img/car/' + encodeURIComponent(c.id) + '?w=520', '', c.name, specs(c), '')).join('') || nothing(all.length, 'Auto'))
  press('#garage [data-own]', b => b.dataset.own === mine())
}
function maps() { // die eigenen Maps
  const el = $('#flow'), f = ui.trackF === 'vote' ? 'all' : ui.trackF
  paint(el, ['maps', f], () => `<section class="shelf"><header><h2>Deine Maps</h2>${chips('trackF', [['all', 'Alle'], ['spline', 'Mit Bots'], ['own', 'Mods'], ['kunos', 'Original']], f)}${find('trackQ', 'Map suchen')}</header><div class="grid maps" id="mymaps"></div></section>`)
  const has = t => t.layouts.some(bots)
  const list = LIB.tracks.filter(t => (f === 'all' || (f === 'spline' ? has(t) : f === 'kunos' ? t.kunos : !t.kunos)) && hit(ui.trackQ, t.name, t.id, t.country, t.city, ...t.layouts.map(l => l.name)))
    .sort((a, b) => has(b) - has(a) || a.name.localeCompare(b.name))
  paint('#mymaps', [libN, f, ui.trackQ, S.scanning && !LIB.tracks.length], () => list.map(mapCard).join('') || nothing(LIB.tracks.length, 'Map'))
  press('#mymaps .card', b => b.dataset.track === cfg.track)
}
const mapCard = t => {
  const l = t.layouts.find(l => l.pic) || t.layouts[0], q = '?layout=' + encodeURIComponent(l.id), id = encodeURIComponent(t.id)
  return card('track', t.id, l.pic && `/img/track/${id}${q}&w=520`, l.map && `/img/map/${id}${q}`, t.name, [t.country, t.layouts.length > 1 ? many(t.layouts.length, 'Variante', 'Varianten') : l.length].filter(Boolean).join(', '), t.layouts.some(bots) ? '<span class="tag">Mit Bots</span>' : '')
}
