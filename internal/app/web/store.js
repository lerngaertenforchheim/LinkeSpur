// Der Store: Vorschläge, die mit einem Klick installiert sind. Gezeigt wird
// nur, was direkt lädt und noch fehlt.
const ROAD = /highway|autobahn|expressway|motorway|freeway/i
const roadMap = w => !w.tags.includes('Formel 1') && (ROAD.test(w.name) || w.tags.includes('Stadt') || w.tags.includes('Vollgas'))
const geil = () => shopList('geil') || [] // das Schaufenster: handverlesene Autos beim Ersteller selbst
const DEUTSCH = /^(bmw|audi|porsche|mercedes|volkswagen|vw|opel)/i
const SUPER = /ferrari|lamborghini|koenigsegg|porsche|pagani|mclaren|bugatti|r\.s\.01|xj13|boss 302|bmw m5|rs2|gt3|gt-r/i
const art = w => w.kind === 'tracks' ? 'tracks' : 'cars'
const AISLES = [ // Titel, Art, was hineingehört, wie viele
  ['Deutsche Autos', 'cars', w => DEUTSCH.test(w.name), 8],
  ['Supersportwagen', 'cars', w => SUPER.test(w.name), 8],
  ['Stadt und Vollgas', 'tracks', roadMap, 4],
  ['Marken aus deiner Garage', 'cars', (w, mine) => mine.some(b => b.every(x => words(w.name).includes(x))), 6],
  ['Touge und Drift', 'tracks', w => w.tags.includes('Drift') || w.tags.includes('Bergstrecke'), 4],
  ['Beliebte Autos', 'cars', () => true, 6],
  ['Rennstrecken', 'tracks', w => w.tags.includes('Rundkurs'), 4]
]

function aisles() { // die Regale; null solange geladen wird, ein Text wenn es nicht geht
  const both = ['cars', 'tracks'].map(k => (shopList(k), SHOP[k]))
  if (both.includes(null) || (shopList('geil'), !SHOP.geil)) return null
  const error = both.find(v => typeof v === 'string') // fehlt Arcmite, geht der Rest trotzdem
  if (error) return error
  // Was gerade geladen wurde, bleibt stehen. Sonst springt das Regal unterm Finger weg.
  const jobs = new Set(S.mods.jobs.map(j => j.title))
  let free = [...geil(), ...both.flat()].filter(w => w.direct && (jobs.has(w.name) || !owned(w))).sort((a, b) => ((b.kind === 'geil') - (a.kind === 'geil')) || (b.likes || 0) - (a.likes || 0))
  const mine = garage(cfg).map(car).filter(Boolean).map(c => words(c.brand || '')).filter(b => b.length)
  const take = (kind, fits, n) => {
    const got = free.filter(w => art(w) === kind && fits(w, mine)).sort((a, b) => kind === 'cars' ? reiheWare(a) - reiheWare(b) : 0).slice(0, n)
    free = free.filter(w => !got.includes(w))
    return got
  }
  const top = take('tracks', roadMap, 1)[0] || free.shift()
  return { top, rows: AISLES.map(([title, kind, fits, n]) => [title, kind, take(kind, fits, n)]).filter(r => r[2].length) }
}

const storeWait = error => error
  ? `<div class="empty"><p>${esc(error)}</p><div class="chips"><button class="btn" data-act="again">Noch einmal versuchen</button></div></div>`
  : '<div class="empty"><p>Store wird geladen …</p></div>'

const buy = w => `<button class="btn" data-act="order" data-kind="${w.kind}" data-id="${esc(w.id)}"></button>`
const item = w => `<div class="card ware"><button class="open" data-big="shop:${w.kind}:${esc(w.id)}" aria-label="${esc(w.name)} ansehen">${tile(w.name, wareLine(w), shelfPic(w))}</button>${buy(w)}</div>`

function storePage({ top, rows }) {
  const all = '<p class="soft">Mehr gibt es im ganzen Katalog: <button class="link" data-shop="cars">Autos</button> <button class="link" data-shop="tracks">Maps</button></p>'
  if (!top) return `<div class="empty"><p>Alles, was mit einem Klick geht, hast du schon.</p></div>${all}`
  return `<div class="feature"><button class="open" data-big="shop:${top.kind}:${esc(top.id)}" aria-label="${esc(top.name)} ansehen"><img alt="" src="/img/shop-${top.kind}/${encodeURIComponent(top.id)}?w=960&n=1"></button>
      <div class="in"><div><h3>${esc(top.name)}</h3><p>${esc(wareLine(top))}</p></div>${buy(top)}</div></div>`
    + rows.map(([title, kind, list]) => `<section class="aisle"><header><h3>${title}</h3><button class="link" data-aisle="${kind}">Alle mit 1 Klick</button></header><div class="grid${kind === 'tracks' ? ' maps' : ''}">${list.map(item).join('')}</div></section>`).join('')
    + all + '<p class="soft">Lädt und installiert von selbst. Bilder und Angaben: assettocorsa.club und arcmitecollective.com.</p>'
}

function storeButtons() { // jeder Knopf sagt, wie weit sein Mod ist
  $$('#shop [data-act=order]').forEach(b => {
    const w = shopList(b.dataset.kind)?.find(w => w.id === b.dataset.id)
    if (!w) return
    const s = stock(w), t = { Laden: 'Installieren', 'Hast du': 'Installiert' }[s] || s
    if (b.textContent === t) return
    b.textContent = t
    b.disabled = s !== 'Laden'
    b.classList.toggle('hot', s === 'Laden')
  })
}
