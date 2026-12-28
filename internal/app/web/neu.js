// Updates: der Knopf links unten, die Zeilen unter Allgemein und das Fenster nach dem Umstieg
'use strict'
const lines = t => (t || '').split('\n').map(x => x.replace(/^[\s*#-]+/, '').trim()).filter(Boolean).slice(0, 12)
const older = v => { // hat jemand noch eine ältere Version als du?
  const a = (v || '0').split('.'), b = S.version.split('.')
  for (let i = 0; i < 3; i++) if ((a[i] | 0) !== (b[i] | 0)) return (a[i] | 0) < (b[i] | 0)
  return false
}
const pct = n => n.size ? Math.min(100, Math.round(n.done / n.size * 100)) : 0

function fresh() { // steht nur da, wenn es etwas zu tun gibt
  const n = S.neu, b = $('#fresh'), on = ['laedt', 'startet', 'bereit'].includes(n.stand) || n.version && !n.weg
  b.hidden = !on
  if (n.fehler && fresh.said !== n.fehler) toast(n.fehler, true)
  fresh.said = n.fehler
  if (!on) return
  const [cls, t, d] = n.stand === 'laedt' ? ['load', 'Update lädt', pct(n) < 100 ? `${pct(n)} % von ${size(n.size)}` : 'Wird geprüft'] : n.stand === 'startet' ? ['load', 'Startet neu', 'Einen Moment']
    : n.stand === 'bereit' ? ['', 'Update liegt bereit', 'Klick startet neu'] : n.fehler ? ['bad', 'Update klemmt', 'Klick zeigt, woran es liegt'] : ['', `Version ${n.version} ist da`, 'Klick lädt sie und startet neu']
  b.className = cls
  b.style.setProperty('--p', (n.stand === 'startet' ? 100 : pct(n)) + '%')
  paint(b, [t, d], () => `<b>${esc(t)}</b><small>${esc(d)}</small>`)
}

function updates() { // Einstellungen, Allgemein
  const n = S.neu, box = $('#upd')
  box.hidden = !n.da
  if (!n.da) return
  const seen = n.zuletzt ? 'Zuletzt nachgesehen ' + new Date(n.zuletzt * 1000).toLocaleString('de-DE', { weekday: 'short', hour: '2-digit', minute: '2-digit' }) : 'Noch nicht nachgesehen'
  paint(box, [{ ...n, done: pct(n) }, S.version], () => `<h3>Updates</h3><div class="form">
    ${n.version ? `<div class="field sw"><span>Version ${esc(n.version)} ist da<small>${n.stand === 'laedt' ? `${pct(n)} % von ${size(n.size)} geladen` : n.stand === 'startet' ? 'Der Launcher startet gleich neu' : n.weg ? 'Von der bist du zurückgegangen' : `${size(n.size)}, deine Einstellungen bleiben`}</small></span>${n.stand === 'laedt' ? '<button class="btn small ghost" data-act="newstop">Abbrechen</button>' : n.stand === 'startet' ? '' : `<button class="btn small hot" data-act="newgo">${n.stand === 'bereit' ? 'Neu starten' : 'Updaten'}</button>`}</div>
      ${n.fehler ? `<div class="field one"><p class="bad">${esc(n.fehler)}</p></div>` : ''}${lines(n.text).length ? `<div class="field one more"><ul class="new">${lines(n.text).map(x => `<li>${esc(x)}</li>`).join('')}</ul></div>` : ''}` : ''}
    <div class="field sw"><span>Du hast Version ${esc(S.version)}<small>${n.version ? '' : n.zuletzt ? 'Das ist die neueste. ' : ''}${seen}</small></span><div class="chips"><button class="btn small ghost" data-act="newshow">Was ist neu?</button><button class="btn small" data-act="newlook" ${n.stand ? 'disabled' : ''}>Nachsehen</button></div></div>
    ${sw('auto', 'Von selbst nachsehen', 'Beim Start und alle sechs Stunden. Geladen wird erst, wenn du klickst.', n.an, 'data-newauto')}
    ${n.alt ? `<div class="field sw"><span>Zurück auf ${esc(n.alt)}<small>Falls dir diese Version Ärger macht</small></span><button class="btn small ghost" data-act="newback" ${n.stand && n.stand !== 'bereit' ? 'disabled' : ''}>Zurück</button></div>` : ''}</div>`)
}

function news() { // einmal nach dem Umstieg, oder wenn man danach fragt
  const n = S.neu, d = $('#news'), on = n.klemmt || n.von || ui.news
  if (!on) { if (d.open) d.close(); return }
  paint(d, [n.klemmt, n.von, n.neues, ui.news], () => ui.news === 'lic' ? `<h2>Lizenzen</h2><pre tabindex="0">${esc(ui.lic)}</pre><button class="btn hot" data-act="newok">Zu</button>` : n.klemmt ? `<h2>Update klemmt</h2><p>${esc(n.klemmt)}</p><button class="btn hot" data-act="newok">Verstanden</button>`
    : `<h2>Version ${esc(S.version)}</h2>${n.von ? `<p>Umstieg von ${esc(n.von)} hat geklappt. Das ist neu:</p>` : '<p>Das ist neu:</p>'}<ul class="new">${lines(n.neues).map(x => `<li>${esc(x)}</li>`).join('')}</ul><button class="btn hot" data-act="newok">Alles klar</button>`)
  if (!d.open) { d.showModal(); document.activeElement.blur(); d.oncancel = ev => { ev.preventDefault(); neuActs.newok() } }
}

const neuActs = {
  fresh() { const n = S.neu; if (n.stand !== 'laedt' && n.stand !== 'startet' && !n.fehler) return neuActs.newgo(); go('set'); $('#upd').scrollIntoView({ block: 'center' }) },
  newgo: () => run('/api/neu/los', {}), newstop: () => run('/api/neu/stopp', {}),
  async newlook() { if (await run('/api/neu/suchen', {})) { await tick(); if (!S.neu.version) toast('Du hast die neueste Version') } },
  newback() { if (sure('newback', `Der Launcher startet dann mit ${S.neu.alt} neu. Dafür noch einmal klicken.`)) run('/api/neu/zurueck', {}) },
  newshow() { ui.news = 'neu'; render() },
  async newlic() { ui.lic ||= await (await fetch('/lizenzen.txt')).text(); ui.news = 'lic'; render() },
  newok() { const lic = ui.news === 'lic'; ui.news = ''; if (!lic && (S.neu.von || S.neu.klemmt)) { S.neu.von = S.neu.klemmt = ''; run('/api/neu/gelesen', {}) } render() }
}
