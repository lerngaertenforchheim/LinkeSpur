'use strict'
// Der Bereich „Hosten“: der eigene Server. „Mein Server“ zeigt alles auf einen
// Blick, die übrigen Punkte links stellen ihn im Einzelnen ein.

const distance = s => s.raceBy === 'time' ? s.raceMinutes + ' min' : many(s.laps, 'Runde', 'Runden')
const now = () => { const d = new Date(); return d.getHours() * 60 + d.getMinutes() }
const STATE = { stopped: 'Aus', failed: 'Abgebrochen', preparing: 'Startet', starting: 'Startet', stopping: 'Hört auf', running: 'Läuft' }
function summary() { // die Punkte links: Name, was eingestellt ist, ob etwas fehlt
  const s = cfg, t = track(s.track), l = layout(s.track, s.layout), cs = garage(s).map(car).filter(Boolean), p = S.plan
  const strict = [s.noPenalties ? 'keine Strafen' : !s.wrongWay && 'kein Umdrehen', s.noTeleport && 'keine Box', s.headlights && 'Lichtpflicht', s.afk && `${s.afk} min AFK`].filter(Boolean)
  return [
    ['live', STATE[S.status]],
    ['cars', cs.length > 1 ? cs.length + ' Autos' : cs[0]?.name || 'Fehlen', !cs.length],
    ['track', l?.name || t?.name || 'Fehlt', !l],
    ['sky', `${s.realTime ? 'Jetzt' : clock(s.minutes)}, ${wx(s.weather)}`],
    ['ride', s.mode === 'traffic' ? p.traffic ? p.traffic + ' Bots' : DENS[s.density] : s.mode === 'race' ? `Rennen, ${distance(s)}` : 'Nur Spieler'],
    ['phys', PHYS.find(([, , v]) => Object.entries(v).every(([k, x]) => s[k] === x))?.[0] || 'Eigene'],
    ['rules', strict.join(', ') || 'Standard'],
    ['net', s.password ? 'Mit Passwort' : 'Offen'],
    ['save', S.profiles.length ? many(S.profiles.length, 'Profil', 'Profile') : '']
  ]
}

// ---------- Leiste unten ----------
function hostBar() { // in den Schritten: zurück und weiter. Sonst Map, Autos, starten oder stoppen
  const step = stepNow(), s = live() ? S.active : cfg, t = track(s.track), l = layout(s.track, s.layout), cs = garage(s).map(car).filter(Boolean), p = S.plan, st = S.step, inv = S.invites[Math.min(inviteAt, S.invites.length - 1)]
  if (step) backSlot(step)
  else {
    slot('#b-one', { part: 'track' }, 'Map', l?.name || t?.name || 'Map aussuchen', l?.pic && libPic('track', t.id, l.id, '', 360), 'road')
    slot('#b-two', { part: 'cars' }, cs.length === 1 ? 'Auto' : 'Autos', cs.length ? cs[0].name + (cs.length > 1 ? ` und ${cs.length - 1} mehr` : '') : 'Autos aussuchen', cs[0]?.pic && myPic(cs[0].id, 360), 'car')
  }
  $('#bar').classList.toggle('slim', !step && (live() || S.status === 'stopping'))
  const text = [crowd(cfg), p.players && many(p.players, 'Platz', 'Plätze')].filter(Boolean).join(', ')
  paint('#b-mode', ['hosten', live(), !!inv, inGame(), !busy() && text], () => `<div class="mode">${live() ? `${inv ? `<button class="btn" data-act="invite">${icon('copy')}Einladung kopieren</button>` : ''}${inGame() ? '' : '<button class="btn" data-act="drive">Selbst mitfahren</button>'}` : busy() ? '' : `<span class="soft">${esc(text)}</span>`}</div>`)
  paint('#b-act', ['hosten', step, S.status, busy() && st, p.errors, S.setup.found, S.scanning && !LIB.cars.length, inGame()], () => {
    if (S.status === 'stopping') return work('Server wird beendet', 0, 0, '', '')
    if (busy()) return work(st.text || 'Server startet', st.done, st.total, st.total > 0 ? `${size(st.done)} von ${size(st.total)}` : 'Danach schickst du deinen Freunden den Code', '<button class="btn small" data-act="stop">Abbrechen</button>')
    if (live()) return '<button class="play off mid" data-act="stop"><b>Server stoppen</b></button>'
    if (step === 'car' || step === 'map') return play('next', 'Weiter', step === 'car' ? 'zur Map' : 'zum Wetter')
    const e = S.setup.found ? S.scanning && !LIB.cars.length ? 'Autos und Maps werden eingelesen' : p.errors[0] : 'Assetto Corsa fehlt noch'
    return play('start', 'Server starten', e || '', S.setup.found && LIB.cars.length ? '' : 'disabled')
  })
}

function host() {
  const sky = part === 'sky' && S.setup.found, w = $('#widget'); if (w.hidden === sky) { w.hidden = !sky; if (sky) Scene.wake(900) }
  if (sky) {
    const min = cfg.realTime ? now() : cfg.minutes
    Scene.set({ minutes: sunny(min), weather: cfg.weather, density: cfg.density, twoWay: cfg.twoWay, mode: cfg.mode, running: live() }, cfg.light)
    paint('#sky', [min, cfg.weather], () => `<b>${clock(min)}</b><span>${wx(cfg.weather)}</span>`)
  }
  if (!S.setup.found) return notFound('#host-right')
  part !== 'live' ? pick() : live() ? liveView() : deskView()
}

// ---------- Mein Server ----------
function health() { // was für Gäste klappen muss, in Worten statt Fachbegriffen
  const out = [], on = live(), p = S.plan, s = on ? S.active : cfg, add = (state, t, d, a = '') => out.push({ state, t, d, a })
  if (on) add(S.live.ok ? 'ok' : 'wait', 'Server', S.live.ok ? 'Läuft und antwortet.' : 'Antwortet gerade nicht. Bleibt das so, startet ihn der Launcher von selbst neu.')
  else {
    const e = p.errors[0]
    add(e ? 'bad' : 'ok', 'Map und Autos', e || 'Passt zusammen.', e ? `<button class="btn small" data-part="${e.includes('Auto') ? 'cars' : 'track'}">Aussuchen</button>` : '')
    for (const h of p.hints) add('wait', 'Gut zu wissen', h)
    if (!S.server) add('wait', 'Server-Software', 'Wird beim ersten Start geladen, rund 50 MB.')
  }
  const d = S.direct, n = S.net
  if (!s.direct) add('wait', 'Einladung', 'Nur mit offenen Ports, im Heimnetz oder über VPN.', on ? '' : '<button class="btn small" data-toggle="direct">Ohne Portfreigabe einladen</button>')
  else if (!on) add('ok', 'Einladung', 'Den Code bekommst du nach dem Start. Deine Freunde brauchen nur diesen Launcher.')
  else add(d.ready ? 'ok' : d.error ? 'bad' : 'wait', 'Einladung', d.ready ? `Der Code geht ohne Portfreigabe.${d.peers ? ` ${many(d.peers, 'Freund ist', 'Freunde sind')} so verbunden.` : ''}` : d.error ? 'Die Vermittlung ist gerade nicht erreichbar. Prüf dein Internet, der Launcher versucht es weiter.' : 'Der Code wird gerade fertig gemacht.')
  const wall = S.server || S.wall !== 'fragt' ? '<button class="btn small" data-act="wall">Freigeben</button>' : ''
  if (S.wall === 'offen') add('ok', 'Windows-Firewall', 'Lässt deinen Server durch.')
  if (S.wall === 'zu') add(s.direct ? 'wait' : 'bad', 'Windows-Firewall', s.direct ? 'Sperrt den Server. Der LS-Code geht trotzdem, über Heimnetz oder VPN kommt so niemand rein.' : 'Sperrt den Server. So kommt niemand rein.', wall)
  if (S.wall === 'teils') add('wait', 'Windows-Firewall', 'Lässt den Server nur in manchen Netzen durch.', wall)
  if (S.wall === 'fragt') add('wait', 'Windows-Firewall', 'Fragt Windows beim Start nach dem Server: beide Häkchen setzen, dann „Zugriff zulassen“.', wall)
  if (on && n.state !== 'off') add({ open: 'ok', busy: 'wait' }[n.state] || (s.direct ? 'wait' : 'bad'), 'Router', n.state === 'busy' ? 'Wird geprüft …' : n.state === 'open' || !s.direct ? n.text : 'Lässt niemanden von außen durch. Für den LS-Code ist das egal.', ['shared', 'blocked'].includes(n.state) && !s.direct ? '<button class="btn small" data-open="vpn">Tailscale</button><button class="btn small" data-open="radmin">Radmin VPN</button>' : '')
  return out
}
const since = () => { const m = Math.max(0, Math.floor(Date.now() / 60000 - S.since / 60)); return m < 1 ? 'seit eben' : m < 60 ? `seit ${m} min` : `seit ${Math.floor(m / 60)} h ${m % 60} min` }
const lamps = list => list.map(x => `<div class="li"><span class="lamp ${x.state}"></span><div><b>${x.t}</b><small>${esc(x.d)}</small></div>${x.a}</div>`).join('')
const happened = list => [...list].reverse().slice(0, 8).map(e => `<div class="li"><span class="lamp ${{ gut: 'ok', schlecht: 'bad' }[e.art] || ''}"></span><div><small class="say">${esc(e.text)}</small></div><small>${new Date(e.at * 1000).toLocaleTimeString('de-DE', { hour: '2-digit', minute: '2-digit' })}</small></div>`).join('')

function deskView() { // Server aus: die paar Dinge, die man wirklich entscheiden muss
  const R = $('#host-right'), s = cfg, t = track(s.track), l = layout(s.track, s.layout), p = S.plan
  paint(R, ['desk', !S.events.length], () => `<div class="head"><h2>Mein Server</h2><p class="soft">Map, Autos und Modus aussuchen, dann unten rechts starten.</p></div><div class="scroll"><div class="desk">
    <div class="col"><button class="shot" id="d-map" data-part="track"></button><div class="panel"><h3>Klappt alles?</h3><div class="list" id="d-health"></div></div></div><div class="col"><div class="panel" id="d-mode"></div><div class="panel"><header><h3>Wer ist da?</h3><button class="btn small" data-act="lobby" id="d-inv">${icon('copy')}Einladung kopieren</button></header><div class="list" id="d-lobby"></div></div></div>
    <div class="panel wide"><header><h3>Autos für dich und deine Freunde</h3><button class="btn small" data-part="cars">Viele auf einmal</button></header><p class="soft">Was hier steht, können deine Freunde wählen. Sonst nichts.</p><div id="d-cars"></div></div>
    ${S.events.length ? '<div class="panel wide"><h3>Was zuletzt war</h3><div class="list" id="d-events"></div></div>' : ''}</div></div>`)
  paint('#d-map', [t?.id, l, libN], () => `${icon('road')}${l?.pic ? `<img alt="" src="${libPic('track', t.id, l.id, '', 960)}">` : ''}${l?.map ? `<img class="map" alt="" src="/img/map/${encodeURIComponent(t.id)}?layout=${encodeURIComponent(l.id)}">` : ''}<span class="cap"><span><b>${esc(l?.name || t?.name || 'Noch keine Map')}</b><small>${esc([l?.length, l?.pits && many(l.pits, 'Box', 'Boxen'), l && bots(l) && 'mit Bots möglich'].filter(Boolean).join(', '))}</small></span><i class="btn small">${l ? 'Andere Map' : 'Aussuchen'}</i></span>`)
  paint('#d-mode', s.mode, () => `<h3>Wie fahrt ihr?</h3>${seg('Modus', MODES, s.mode, 'data-set="mode"')}<div class="form">${s.mode === 'traffic' ? `<div class="field one"><span>Wie voll ist es?</span>${seg('Wie voll ist es?', SET.density.v, s.density, 'data-set="density"')}</div>` : s.mode === 'race' ? row(s.raceBy === 'time' ? SET.raceMinutes : SET.laps, s) + row(SET.quali, s) : ''}${row(SET.people, s)}${row(SET.name, s)}${row({ ...SET.password, d: '' }, s)}</div>${s.mode === 'race' ? '<p class="soft racehint">Nimm eine Rundstrecke: Dort stellt das Spiel alle auf die Startplätze, und jede Zeit läuft ab der Ziellinie. Erst kommt das Qualifying, mit „Nächste Session“ startest du das Rennen sofort.</p>' : ''}`)
  sync('#d-mode', s, SET)
  const ids = garage(s), da = ids.filter(car), n = da.length, frei = p.players || 0
  const plaetze = id => { // reihum verteilt; „nur für mich“ lässt dem eigenen Auto einen Platz
    const i = da.indexOf(id), m = p.ownOnly ? n - 1 : n, f = p.ownOnly ? frei - 1 : frei, k = p.ownOnly ? i - 1 : i
    return i < 0 || !frei ? 0 : k < 0 ? 1 : Math.floor(f / m) + (k < f % m ? 1 : 0)
  }
  paint('#d-cars', [libN, ids, s.car, s.skin, frei, s.ownOnly, p.ownOnly], () => `<ol class="slots">${ids.map((id, i) => { const c = car(id), z = plaetze(id)
    return `<li><span class="n">${i + 1}</span><span class="pic">${icon('car')}${c?.pic ? `<img loading="lazy" decoding="async" alt="" src="${myPic(id, 360)}">` : ''}</span><span class="what"><b>${esc(c?.name || id)}</b><small>${c ? esc(specs(c)) : 'Fehlt dir'}</small></span><span class="where">${[i === 0 && 'Dein Auto', i === 0 && p.ownOnly ? 'nur für dich' : z ? many(z, 'Platz', 'Plätze') : frei && da.includes(id) && 'kein Platz'].filter(Boolean).join(', ')}</span><button class="btn small" data-slot="${i}">Ändern</button>${i ? `<button class="btn small icon ghost" data-slotdrop="${i}" aria-label="${esc(c?.name || id)} entfernen" title="Entfernen">${icon('x')}</button>` : '<span></span>'}</li>` }).join('')}</ol><div class="chips slotmore"><button class="btn" data-slot="${ids.length ? 'new' : 0}">Auto dazu</button>${ids.length > 1 ? `<button class="chip" data-toggle="ownOnly" aria-pressed="${!!s.ownOnly}">Mein Auto nur für mich</button>` : ''}</div>`)
  paint('#d-health', [health()], () => lamps(health()))
  $('#d-inv').hidden = !S.open || !s.direct
  paint('#d-lobby', [S.lobby, S.open, s.direct], () => people(S.lobby) || `<p class="soft">${S.open && s.direct ? 'Wer deinen Code hat und den Launcher öffnet, steht hier. Klickt jemand „Bereit“, siehst du es sofort.' : 'Aus. Einschalten unter „Einstellungen“, „Allgemein“.'}</p>`)
  paint('#d-events', S.events, () => happened(S.events))
}

function liveView() { // Server läuft: einladen, Zustand, Fahrer, nächste Map
  const R = $('#host-right'), a = S.active, L = S.live, traf = a.mode === 'traffic', race = a.mode === 'race'
  paint(R, ['live', a.mode], () => `<div class="head"><h2>Mein Server</h2><p class="soft" id="l-name"></p></div><div class="scroll"><div class="live">
    <div class="panel wide" id="l-invite"></div>
    <div class="panel"><header><h3>Fahrer</h3><button class="btn small" data-act="rufen" id="l-call">Alle rufen</button></header><div class="list" id="l-players"></div><div class="list" id="l-lobby"></div></div>
    <div class="panel"><h3>Klappt alles?</h3><div class="list" id="l-health"></div></div>
    <div class="panel wide"><header><h3>Map wechseln</h3><button class="btn small" data-part="track">Andere Map</button></header><div id="l-maps"></div></div>
    ${race ? '<div class="panel wide"><h3>Rennleitung</h3><div class="chips"><button class="btn" data-cmd="next">Nächste Session</button><button class="btn" data-cmd="restart">Session neu starten</button></div></div>' : ''}
    <div class="panel wide"><h3>Sofort ändern</h3><div id="l-ctl"></div><form class="inline" data-form="say" style="margin-top:14px"><input type="text" name="text" maxlength="200" placeholder="Nachricht an alle im Spiel" aria-label="Nachricht an alle"><button class="btn">${icon('send')}Senden</button></form></div>
    <div class="panel"><header><h3>Bestenliste</h3><button class="btn small ghost" data-go="board">Alles ansehen</button></header><div class="list" id="l-board"></div></div>
    <div class="panel"><h3>Was zuletzt war</h3><div class="list" id="l-events"></div></div>
    <details class="panel wide" id="l-det"><summary style="padding:0">Server-Protokoll</summary><div class="log" id="l-log" style="margin-top:12px"></div></details></div></div>`)
  paint('#l-name', [a.name, since()], () => `„${esc(a.name)}“, läuft ${since()}`)
  const inv = S.invites, i = Math.min(inviteAt, inv.length - 1), cur = inv[i], net = S.net
  paint('#l-invite', [inv, i, !cur && net.state, ui.ways], () => `<h3>Freunde einladen</h3>${cur ? `<div class="code"><strong${cur.code.length > 12 ? ' class="long"' : ''}>${cur.code}</strong><button class="btn hot" data-act="invite">${icon('copy')}Einladung kopieren</button>${inv.length > 1 && !ui.ways ? '<button class="btn small ghost" data-act="ways">Andere Wege</button>' : ''}</div>
      ${inv.length > 1 && ui.ways ? `<div class="chips" style="margin-top:14px">${inv.map((v, n) => `<button class="chip" data-inv="${n}" aria-pressed="${n === i}">${esc(v.name)}</button>`).join('')}</div>` : ''}
      <p class="soft" style="margin-top:12px">${{ direct: 'Freunde fügen den Code unter „Fahren“, „Freunde“ ein. Geht ohne Portfreigabe.', lan: 'Gilt nur im selben Heimnetz.', internet: 'Geht nur, wenn dein Router die Ports durchlässt.' }[cur.kind] || `Gilt für alle, die mit euch im selben ${esc(cur.name)}-Netz sind.`}</p>` : `<p class="soft">${net.state === 'busy' ? 'Deine Adresse wird gesucht …' : 'Es wurde keine Adresse gefunden, unter der andere dich erreichen. Prüf deine Internetverbindung.'}</p>`}`)
  paint('#l-health', [health()], () => lamps(health()))
  const few = (kind, n, list) => `<div><small>${n}</small><div class="chips">${list.map(([v, x]) => `<button class="chip" data-cmd="${kind}" data-v="${ui.drv}:${v}" aria-pressed="${ui.drvSet?.[kind + ui.drv] === String(v)}">${x}</button>`).join('')}</div></div>`
  paint('#l-players', [L.players, libN, ui.drv, ui.drvSet], () => L.players.map(p => `<div class="li"><img alt="" src="/img/car/${encodeURIComponent(p.car)}?w=360"><div><b>${esc(p.name)}</b><small>${esc(car(p.car)?.name || p.car)}</small></div><button class="btn small ghost" data-drv="${p.slot}" aria-expanded="${ui.drv === p.slot}">${ui.drv === p.slot ? 'Zu' : 'Steuern'}</button></div>`
    + (ui.drv === p.slot ? `<div class="drv">${few('ballast', 'Ballast', [[0, 'Keiner'], [50, '50 kg'], [100, '100 kg'], [200, '200 kg']])}${few('restrict', 'Motor drosseln', [[0, 'Nein'], [10, '10 %'], [25, '25 %'], [50, '50 %']])}${few('lights', 'Licht erzwingen', [[1, 'An'], [0, 'Frei']])}
        <div class="chips"><button class="btn small" data-cmd="pit" data-v="${p.slot}">In die Box</button><button class="btn small ghost" data-cmd="kick" data-v="${p.slot}">Rauswerfen</button><button class="btn small ghost" data-cmd="ban" data-v="${p.slot}">Sperren</button></div></div>` : '')).join('') || '<p class="soft">Noch niemand drauf. Schick die Einladung raus.</p>')
  const idle = S.lobby.filter(m => m.stand !== 'faehrt') // da, aber noch nicht auf dem Server
  $('#l-call').hidden = !idle.some(m => m.stand === 'da')
  paint('#l-lobby', [idle], () => idle.length ? '<h4>Noch im Launcher</h4>' + people(idle) : '')
  // Was im Spiel zur Wahl steht, geht auch hier mit einem Klick
  const list = S.maps.filter(m => m.id !== a.track || m.layout !== a.layout)
  paint('#l-maps', [list, S.votes, !!S.soon, a.mapVote, libN], () => (list.length ? `<div class="seats">${list.map(m => { const l = layout(m.id, m.layout); return `<button data-switch="${esc(m.id + '|' + m.layout)}" ${S.soon ? 'disabled' : ''} title="${esc(m.name)}"><span class="pic">${icon('road')}${l?.pic ? `<img loading="lazy" decoding="async" alt="" src="${libPic('track', m.id, m.layout, '', 360)}">` : ''}</span><b>${esc(m.name)}</b><small>${S.votes[m.n] ? many(S.votes[m.n], 'Stimme', 'Stimmen') : a.mapVote ? 'Map ' + m.n : ''}</small></button>` }).join('')}</div>` : '')
    + `<p class="soft">Alle kommen von selbst mit, wenn sie über den Launcher fahren.${a.mapVote ? ' Abstimmen: im Spiel „Map 3“ in den Chat schreiben oder dort die Glühbirne anklicken.' : ''}</p>`)
  paint('#l-board', [S.boards], () => { const last = k => Math.max(...S.boards[k].map(r => r.am || 0)), [art] = Object.keys(ARTEN).filter(k => S.boards[k]).sort((x, y) => last(y) - last(x)); return art ? `<p class="soft">${ARTEN[art][0]}</p>` + records(S.boards[art], art, 5) : '<p class="soft">Rekorde auf dieser Map landen hier von selbst.</p>' })
  paint('#l-events', S.events, () => happened(S.events))
  const knob = (k, n, v, lo, hi, by, f) => `<div class="knob"><span>${n}</span><div class="range"><input type="range" min="${lo}" max="${hi}" step="${by}" value="${v}" data-live="${k}" aria-label="${n}"><output data-out="${k}">${f(v)}</output></div></div>`
  if (!$('#l-ctl')?.matches(':active,:has(input:active)')) paint('#l-ctl', [Math.round(L.minutes / 5), L.weather, L.rain, L.density, L.speed, L.grip, L.lanes, a.mode, moodKey(L)], () => `${moods()}<div class="range"><input type="range" class="day" min="0" max="1435" step="5" value="${L.minutes}" data-live="time" aria-label="Uhrzeit"><output data-out="time">${clock(L.minutes)}</output></div>
      <div class="chips" style="margin:12px 0">${WX.map(w => `<button class="chip" data-cmd="weather" data-v="${w[0]}" aria-pressed="${w[0] === wxOf(L.weather)}">${icon(w[2])} ${w[1]}</button>`).join('')}</div>
      ${RAINY.includes(L.weather) ? knob('rain', 'Regen', L.rain, 0, 100, 5, F.pct) : ''}
      ${traf ? `<div class="knob"><span>Verkehr</span><div class="chips">${[[0, 'Weg'], [.25, 'Wenig'], [.5, 'Halb'], [1, 'Voll']].map(([v, x]) => `<button class="chip" data-cmd="density" data-v="${v}" aria-pressed="${v === L.density}">${x}</button>`).join('')}</div></div>${L.lanes < 0 ? '' : `<div class="knob"><span>Spurwechsel der Bots</span><div class="chips">${SET.laneChange.v.map(([v, x]) => `<button class="chip" data-cmd="lanes" data-v="${v}" aria-pressed="${v === L.lanes}">${x}</button>`).join('')}</div></div>`}${knob('speed', 'Tempo des Verkehrs', L.speed, 30, 200, 5, F.kmh)}` : ''}${knob('grip', 'Grip der Straße', L.grip, 70, 100, 1, F.pct)}`)
  if ($('#l-det')?.open) { const b = $('#l-log'), low = b.scrollTop + b.clientHeight > b.scrollHeight - 30; if (paint(b, logN, () => logLines.map(l => `<div class="${esc(l.level)}">${esc(l.time)} ${esc(l.text)}</div>`).join('')) && low) b.scrollTop = b.scrollHeight }
}

// ---------- Map und Autos aussuchen ----------
const brands = () => [...new Set(LIB.cars.filter(c => !c.traffic).map(make))].sort((a, b) => a.localeCompare(b))
function pick() {
  const R = $('#host-right'), s = cfg, kind = part === 'track' ? 'track' : part === 'cars' ? 'car' : ''
  if (kind && tabOf(kind) === 'all') {
    paint(R, ['katalog', kind], () => '<div id="host-tabs"></div><div class="scroll"><div id="host-all"></div></div>')
    paint($('#host-tabs'), ['tabs', libN, POOL[kind]?.wait, POOL[kind]?.list.length], () => tabs(kind)) // nur die Zahlen, die Liste bleibt stehen
    return alle($('#host-all'), kind)
  }
  if (part === 'track') {
    paint(R, ['track', ui.trackF, !!s.maps.length, libN], () => tabs('track') + head('Map', find('trackQ', 'Map suchen') + chips('trackF', [['all', 'Alle'], ['spline', 'Mit Bots'], ['own', 'Mods'], ['kunos', 'Original'], ...s.maps.length ? [['vote', 'Zur Wahl']] : []], ui.trackF)) + '<div id="show"></div><div class="scroll"><div class="grid maps" id="maps"></div></div>')
    const t = track(s.track), key = s.track + '|' + s.layout, open = x => s.maps.some(m => m.split('|')[0] === x.id)
    showcase('track', s.track, s.layout, () => t ? `<div class="chips">${t.layouts.length > 1 ? t.layouts.map(l => `<button class="chip" data-layout="${esc(l.id)}" aria-pressed="${l.id === s.layout}">${esc(short(t, l))}${s.mode === 'traffic' && !bots(l) ? ' (ohne Bots)' : ''}</button>`).join('') : ''}<button class="btn small ghost" data-vote="${esc(key)}">${s.maps.includes(key) ? icon('check') + 'Steht zur Wahl' : 'Im Spiel zur Wahl stellen'}</button></div>` : '')
    way(t, layout(s.track, s.layout))
    const has = t => t.layouts.some(bots), f = ui.trackF === 'vote' && !s.maps.length ? 'all' : ui.trackF
    const list = LIB.tracks.filter(t => (f === 'all' || (f === 'spline' ? has(t) : f === 'vote' ? open(t) : f === 'kunos' ? t.kunos : !t.kunos)) && hit(ui.trackQ, t.name, t.id, t.country, t.city, ...t.layouts.map(l => l.name)))
    if (s.mode === 'traffic') list.sort((a, b) => has(b) - has(a))
    paint('#maps', [libN, f, ui.trackQ, s.mode === 'traffic', f === 'vote' && s.maps, S.scanning && !LIB.tracks.length], () => list.map(t => {
      const l = t.layouts.find(l => l.pic) || t.layouts[0], q = '?layout=' + encodeURIComponent(l.id), id = encodeURIComponent(t.id)
      return card('track', t.id, l.pic && `/img/track/${id}${q}&w=520`, l.map && `/img/map/${id}${q}`, t.name, [t.country, t.layouts.length > 1 ? many(t.layouts.length, 'Variante', 'Varianten') : l.length, l.pits && many(l.pits, 'Box', 'Boxen')].filter(Boolean).join(', '),
        has(t) ? '<span class="tag">Mit Bots</span>' : s.mode === 'traffic' ? '<span class="tag warn">Ohne Bots</span>' : '')
    }).join('') || nothing(LIB.tracks.length, 'Map'))
    press('#maps .card', b => b.dataset.track === s.track)
  } else if (part === 'cars') {
    paint(R, ['cars', ui.carF, ui.brand, libN], () => tabs('car') + head('Autos für alle', find('carQ', 'Auto suchen') + chips('carF', [['all', 'Alle'], ['street', 'Straße'], ['race', 'Rennen'], ['own', 'Mods'], ['picked', 'Dabei']], ui.carF) + `<select class="btn" id="brand" aria-label="Marke"><option value="">Alle Marken</option>${brands().map(b => `<option ${b === ui.brand ? 'selected' : ''}>${esc(b)}</option>`).join('')}</select>`) + '<div id="show"></div><div class="scroll"><div class="grid" id="cars"></div></div>')
    const all = garage(s), main = car(ui.car) || car(all[0]); showcase('car', main?.id, '', () => main ? main.id === s.car ? '<span class="soft">Dein Auto, immer dabei</span>' : `<button class="btn small" data-pick="${esc(main.id)}">${all.includes(main.id) ? 'Vom Server nehmen' : 'Auf den Server stellen'}</button>` : '')
    const race = c => /race|gt3|gt2|gte|gt4|dtm|formula|f1|lmp|drift/i.test(c.class + ' ' + c.id)
    const list = LIB.cars.filter(c => (!ui.brand || make(c) === ui.brand) && (ui.carF === 'picked' ? all.includes(c.id) : !c.traffic || ui.carQ) && (ui.carF === 'street' ? !race(c) : ui.carF === 'race' ? race(c) : ui.carF === 'own' ? !c.kunos : true) && hit(ui.carQ, c.name, c.brand, c.id, c.class))
      .sort((a, b) => reiheCar(a) - reiheCar(b) || a.name.localeCompare(b.name))
    paint('#cars', [libN, ui.carF, ui.carQ, ui.brand, cfg.light, ui.carF === 'picked' && all], () => list.map(carCard).join('') || (ui.carF === 'picked' ? '<div class="empty" style="grid-column:1/-1"><p>Noch kein Auto ausgewählt.</p></div>' : nothing(LIB.cars.length, 'Auto')))
    press('#cars .card', b => all.includes(b.dataset.car))
  } else if (part === 'save') profiles(R)
  else settings(R, part, s)
}
const short = (t, l) => { let n = l.name; if (n.toLowerCase().startsWith(t.name.toLowerCase())) n = n.slice(t.name.length).replace(/^[\s\-–:,(_/|]+|\)$/g, ''); return n || l.name || l.id }
const carCard = c => card('car', c.id, c.pic && '/img/car/' + encodeURIComponent(c.id) + '?w=520', '', c.name, specs(c), cfg.light && c.size > 125829120 ? '<span class="tag warn">Schweres Modell</span>' : '')
const specs = c => [c.power, c.nm && c.nm + ' Nm', c.kg && c.kg + ' kg'].filter(Boolean).join(', ') || c.brand || c.id
const nothing = (any, what) => `<div class="empty" style="grid-column:1/-1"><p>${S.scanning && !any ? 'Wird eingelesen …' : any ? `Nichts gefunden. Neue ${what}s gibt es im Bereich Mods.` : `Noch keine ${what}s installiert.`}</p><button class="btn" data-go="mods">Zu den Mods</button></div>`

function way(t, l) { // woher der Verkehr auf dieser Map seine Spuren nimmt
  const o = l?.offer, f = S.fetch, on = f && f.track === t.id && f.layout === l.id, off = f || busy(), src = l?.source
  paint('#way', [t?.id, l, on && f, !!off, t?.orte], () => {
    if (!l) return ''
    const btn = (text, drop) => `<button class="btn small" data-act="line" ${drop ? 'data-drop="1"' : ''} ${off ? 'disabled' : ''}>${text}</button>`
    if (on) return `<span>Spuren für die Bots werden geladen<span class="bar ${f.total > 0 ? '' : 'idle'}"><i style="width:${f.total > 0 ? Math.min(100, f.done / f.total * 100) + '%' : ''}"></i></span></span>`
    const more = t.orte ? `, ${t.orte} Sprungpunkte` : ''
    if (src) return `<span>Spuren von ${esc(src.author)}${src.both ? ', auch Gegenverkehr' : ''}${more}</span>${btn('Entfernen', true)}`
    if (o?.line && !o.skip) return `<span>${l.simple ? 'Mehr Spuren' : 'Spuren'} für die Bots lädt der Server beim Start von selbst (${size(o.kb * 1024)})</span>${btn('Jetzt laden')}`
    if (o?.line) return `<span>${l.spline ? 'Bots nutzen die Linie der Map' : 'Die Bots haben hier keine Spuren'}</span>${btn('Spuren der Community laden')}`
    return l.spline ? '' : '<span>Für diese Map fehlt eine Traffic-Linie</span><button class="btn small" data-act="needspline">Selbst holen</button>'
  })
}
