'use strict'
// ---------- Alle Einstellungen ----------
// Jede steht genau einmal hier. t Reiter, g Überschrift, k Name, a Art, n Titel, d Erklärung, v Werte,
// o gilt nur in diesem Modus, w zeigt die Zeile nur, wenn das stimmt.
const F = { pct: v => v + ' %', kmh: v => v + ' km/h', min: v => v + ' min', sec: v => v + ' s', auto: v => v || 'Auto', dmg: v => v ? v + ' %' : 'aus' }
const MODES = [['traffic', 'Mit Bots', 'KI-Autos fahren als Verkehr mit, wie bei No Hesi'], ['cruise', 'Nur Spieler', 'Freie Fahrt ohne Bots, nur ihr'], ['race', 'Rennen', 'Qualifying und Rennen']]
const AID = [[0, 'Verboten'], [1, 'Ab Werk'], [2, 'Für alle']], RATE = [[-1, 'Nur im Rennen'], [0, 'Aus'], [100, 'Normal'], [200, 'Doppelt'], [300, 'Dreifach']]
const TAB = { live: 'Mein Server', track: 'Map', cars: 'Autos', ride: 'Fahrt', phys: 'Physik', sky: 'Wetter', rules: 'Regeln', net: 'Netz', save: 'Profile' }
const SETS = [
  { t: 'ride', k: 'mode', a: 'opts', n: 'Modus', v: MODES },
  { t: 'ride', k: 'density', a: 'opts', n: 'Wie voll ist es?', o: 'traffic', v: [[1, 'Leer', 'Nachts um drei'], [2, 'Normal', 'Genug Platz zum Laufenlassen'], [3, 'Dicht', 'Ständig jemand im Weg'], [4, 'Feierabend', 'Nur Lücken, keine Spur frei']] },
  { t: 'ride', g: 'Verkehr', k: 'speed', a: 'range', n: 'Tempo des Verkehrs', o: 'traffic', v: [30, 200, 5, F.kmh] },
  { t: 'ride', g: 'Verkehr', k: 'light', a: 'sw', n: 'Sparmodus', d: 'Für schwächere PCs: weniger und leichtere Verkehrsautos, kaum leere Startplätze, ruhiger Launcher', o: 'traffic' },
  { t: 'ride', g: 'Verkehr', k: 'flash', a: 'sw', n: 'Lichthupe räumt die Spur', d: 'Blende auf oder hupe: Das Auto vor dir macht Platz. Gibt es nur eine Spur, fährt es an den Rand.', o: 'traffic' },
  { t: 'ride', g: 'Verkehr', k: 'laneChange', a: 'seg', n: 'Bots wechseln die Spur', d: 'Mit Blinker. Bist du daneben, hupen sie und ziehen zurück.', o: 'traffic', v: [[0, 'Nie'], [1, 'Manchmal'], [2, 'Oft']] },
  { t: 'ride', g: 'Verkehr', k: 'twoWay', a: 'sw', n: 'Gegenverkehr', d: 'Die linken Spuren kommen dir entgegen. Für Landstraßen gedacht.', o: 'traffic' },
  { t: 'ride', g: 'Verkehr', k: 'rushHour', a: 'sw', n: 'Nachts leer, abends voll', d: 'Die Menge richtet sich nach der Uhrzeit im Spiel', o: 'traffic' },
  { t: 'ride', g: 'Spiele und Punkte', k: 'score', a: 'sw', n: 'Punkte fürs Überholen', d: 'Knapp vorbei bringt mehr. Was ein Crash kostet, steht unter „Regeln“.', o: 'traffic' },
  { t: 'ride', g: 'Spiele und Punkte', k: 'drift', a: 'sw', n: 'Punkte fürs Driften', d: 'Je weiter der Winkel und je länger der Drift, desto mehr', o: 'free' },
  { t: 'ride', g: 'Spiele und Punkte', k: 'games', a: 'sw', n: 'Duell und Fangen', d: 'Neben jemandem dreimal Lichthupe fordert zum Duell, Warnblinker nimmt an. Fangen startet im Menü.', o: 'free' },
  { t: 'ride', g: 'Nächste Map', k: 'mapVote', a: 'sw', n: 'Im Spiel abstimmen', d: 'Will mehr als die Hälfte dieselbe Map, wechselt der Server. Alle kommen von selbst mit.' },
  { t: 'ride', g: 'Nächste Map', k: 'mapEvery', a: 'range', n: 'Wechselt von selbst', d: 'Reihum durch die Maps, die zur Wahl stehen', v: [0, 240, 10, v => v ? 'alle ' + v + ' min' : 'nie'] },
  { t: 'ride', g: 'Nächste Map', k: 'maps', a: 'maps', n: 'Diese stehen zur Wahl' },
  { t: 'ride', g: 'Rennen', k: 'raceBy', a: 'seg', n: 'Länge', d: 'Nach Runden oder nach Zeit', o: 'race', v: [['laps', 'Runden'], ['time', 'Zeit']] },
  { t: 'ride', g: 'Rennen', k: 'laps', a: 'num', n: 'Runden', o: 'race', w: s => s.raceBy === 'laps', v: [1, 200, 1] },
  { t: 'ride', g: 'Rennen', k: 'raceMinutes', a: 'num', n: 'Minuten', o: 'race', w: s => s.raceBy === 'time', v: [5, 240, 5] },
  { t: 'ride', g: 'Rennen', k: 'extraLap', a: 'sw', n: 'Eine Runde obendrauf', d: 'Ist die Zeit um, fahrt ihr noch eine ganze Runde', o: 'race', w: s => s.raceBy === 'time' },
  { t: 'ride', g: 'Rennen', k: 'warmup', a: 'num', n: 'Warmfahren in Minuten', d: 'Zeit, bis alle geladen haben. Ohne Warmfahren und Qualifying sind es 5.', o: 'race', v: [0, 60, 5] },
  { t: 'ride', g: 'Rennen', k: 'quali', a: 'num', n: 'Qualifying in Minuten', d: '0 lässt es weg', o: 'race', v: [0, 120, 5] },
  { t: 'ride', g: 'Rennen', k: 'reversed', a: 'num', n: 'Zweites Rennen, gedreht', d: 'So viele Plätze werden für ein zweites Rennen umgedreht. 0 heißt: kein zweites Rennen.', o: 'race', v: [0, 32, 1] },
  { t: 'ride', g: 'Rennleitung', k: 'waitTime', a: 'range', n: 'Pause vor dem Start', o: 'race', v: [10, 300, 10, F.sec] },
  { t: 'ride', g: 'Rennleitung', k: 'overTime', a: 'range', n: 'Zeit nach dem Sieger', d: 'So lange haben die anderen noch bis ins Ziel', o: 'race', v: [30, 600, 30, F.sec] },
  { t: 'ride', g: 'Plätze', k: 'people', a: 'num', n: 'So viele fahrt ihr', d: 'Danach richtet sich, wie oft es jedes Auto gibt', v: [1, 32, 1] },
  { t: 'ride', g: 'Plätze', k: 'overPits', a: 'sw', n: 'Mehr Autos als Boxen', d: 'Mehr Platz auf kleinen Maps. Manche lassen dann einzelne Autos nicht starten.' },
  { t: 'ride', g: 'Verkehr genauer', k: 'trafficCount', a: 'range', n: 'Anzahl der Verkehrsautos', d: 'Auto heißt: passend dazu, wie voll es sein soll', o: 'traffic', v: [0, 200, 5, F.auto] },
  { t: 'ride', g: 'Verkehr genauer', k: 'perPlayer', a: 'range', n: 'Autos um jeden herum', d: 'So viele hält der Server in der Nähe jedes Fahrers', o: 'traffic', v: [0, 60, 1, F.auto] },
  { t: 'ride', g: 'Verkehr genauer', k: 'gap', a: 'range', n: 'Abstand untereinander', d: 'Kleiner heißt engere Lücken', o: 'traffic', v: [40, 300, 10, F.pct] },
  { t: 'ride', g: 'Verkehr genauer', k: 'laneGap', a: 'range', n: 'Langsame Spur', d: 'So viel langsamer geht es dort zu', o: 'traffic', v: [0, 60, 2, F.kmh] },
  { t: 'ride', g: 'Verkehr genauer', k: 'speedSpread', a: 'range', n: 'Unterschiedliches Tempo', d: 'Nicht jeder fährt gleich schnell', o: 'traffic', v: [0, 50, 5, v => v ? '± ' + v + ' %' : 'alle gleich'] },
  { t: 'ride', g: 'Verkehr genauer', k: 'cornerSpeed', a: 'range', n: 'Tempo in Kurven', d: 'Niedriger heißt: Der Verkehr bremst mehr', o: 'traffic', v: [30, 150, 5, F.pct] },
  { t: 'ride', g: 'Verkehr genauer', k: 'crashStop', a: 'range', n: 'Stehen nach einem Crash', d: 'So lange blockiert ein gerammtes Auto die Spur', o: 'traffic', v: [0, 30, 1, F.sec] },
  { t: 'ride', g: 'Verkehr genauer', k: 'botHeight', a: 'range', n: 'Höhe der Bots', d: 'Die Straße der Map wird gemessen. Nur ändern, falls Bots trotzdem im Boden stecken oder schweben.', o: 'traffic', v: [-30, 60, 2, v => v ? (v > 0 ? '+ ' : '− ') + Math.abs(v) + ' cm' : 'automatisch'] },
  { t: 'ride', g: 'Verkehr genauer', k: 'dayLights', a: 'sw', n: 'Verkehr fährt auch tags mit Licht', o: 'traffic' },

  { t: 'phys', g: 'Motor und Fahrwerk', k: 'extPhysics', a: 'sw', n: 'Erweiterte Physik erlauben', d: 'Moderne Mods bringen Motor, Getriebe und Reifen selbst mit. Ohne die Erlaubnis nehmen manche davon kein Gas an.' },
  { t: 'phys', g: 'Motor und Fahrwerk', k: 'autoClutch', a: 'sw', n: 'Automatische Kupplung erlauben', d: 'Ohne sie kommt man ohne Kupplungspedal bei vielen Autos nicht vom Fleck' },
  { t: 'phys', g: 'Fahrhilfen', k: 'abs', a: 'seg', n: 'ABS', d: 'Ab Werk: nur Autos, die es wirklich haben', v: AID },
  { t: 'phys', g: 'Fahrhilfen', k: 'tc', a: 'seg', n: 'Traktionskontrolle', d: 'Nimmt Gas weg, wenn die Räder durchdrehen. Wirkt ein Auto zugeschnürt, nimm „Ab Werk“.', v: AID },
  { t: 'phys', g: 'Fahrhilfen', k: 'stability', a: 'sw', n: 'Stabilitätshilfe erlauben', d: 'Fängt das Auto, bevor es sich dreht' },
  { t: 'phys', g: 'Fahrhilfen', k: 'noAutoBrake', a: 'sw', n: 'Automatisches Bremsen verbieten' },
  { t: 'phys', g: 'Reifen und Straße', k: 'grip', a: 'range', n: 'Grip der Straße', d: '100 % ist eine eingefahrene Rennstrecke, 90 % eher Landstraße', v: [80, 100, 1, F.pct] },
  { t: 'phys', g: 'Reifen und Straße', k: 'tyreWear', a: 'seg', n: 'Reifen nutzen sich ab', v: RATE },
  { t: 'phys', g: 'Reifen und Straße', k: 'blankets', a: 'sw', n: 'Reifen starten warm', d: 'Sonst rutscht ihr die ersten Kilometer auf kaltem Gummi' },
  { t: 'phys', g: 'Reifen und Straße', k: 'rainPhysics', a: 'sw', n: 'Nässe ist glatt', d: 'Regen kostet Grip, in Pfützen schwimmt das Auto auf' },
  { t: 'phys', g: 'Schaden und Sprit', k: 'damage', a: 'range', n: 'Schaden', v: [0, 100, 10, F.dmg] },
  { t: 'phys', g: 'Schaden und Sprit', k: 'fuel', a: 'seg', n: 'Spritverbrauch', d: 'Aus heißt: Niemand bleibt mit leerem Tank liegen', v: RATE },
  { t: 'phys', g: 'Kontakt und Luft', k: 'contact', a: 'seg', n: 'Zusammenstöße', d: 'Weich verzeiht Berührungen bei schlechter Leitung. Aus: Ihr fahrt durcheinander durch, der Verkehr bleibt fest.', v: [['normal', 'Normal'], ['weich', 'Weich'], ['aus', 'Aus']] },
  { t: 'phys', g: 'Kontakt und Luft', k: 'slipstream', a: 'range', n: 'Windschatten', v: [0, 300, 10, F.dmg] },
  { t: 'phys', g: 'Kontakt und Luft', k: 'lagGuard', a: 'sw', n: 'Schutz vor Lag-Crashs', d: 'Springt ein Auto wegen schlechter Leitung, kann es 3 Sekunden lang niemanden rammen', o: 'players' },

  { t: 'sky', k: 'minutes', a: 'day', n: 'Uhrzeit', w: s => !s.realTime },
  { t: 'sky', k: 'weather', a: 'wx', n: 'Wetter' },
  { t: 'sky', g: 'Regen', k: 'rainPct', a: 'range', n: 'Regenstärke', d: 'Ganz links: so stark, wie das Wetter es vorgibt', w: s => RAINY.includes(s.weather), v: [0, 100, 5, v => v ? v + ' %' : 'wie Wetter'] },
  { t: 'sky', k: 'timeSpeed', a: 'opts', n: 'Uhr im Spiel', w: s => !s.realTime, v: [[0, 'Bleibt stehen', 'Immer dieselbe Uhrzeit'], [1, 'Echtzeit', 'Läuft wie deine Uhr'], [10, '10-mal schneller', 'Ein Tag in gut 2 Stunden'], [40, '40-mal schneller', 'Ein Tag in gut 30 Minuten']] },
  { t: 'sky', g: 'Wechsel', k: 'realTime', a: 'sw', n: 'Mit deiner Uhr starten', d: 'Im Spiel ist es dann so spät wie bei dir' },
  { t: 'sky', g: 'Wechsel', k: 'weatherEvery', a: 'range', n: 'Wetter wechselt', d: 'Der Server zieht von selbst zum nächsten Wetter weiter', v: [0, 120, 5, v => v ? 'alle ' + v + ' min' : 'nie'] },
  { t: 'sky', g: 'Wechsel', k: 'weatherWet', a: 'sw', n: 'Dabei darf es auch regnen', w: s => s.weatherEvery > 0 },
  { t: 'sky', g: 'Temperatur und Wind', k: 'tempAuto', a: 'sw', n: 'Temperatur passend zur Uhrzeit', d: '24 Grad am Tag, 15 in der Nacht. Auf kalter Straße haften Reifen schlechter.' },
  { t: 'sky', g: 'Temperatur und Wind', k: 'temp', a: 'range', n: 'Temperatur', w: s => !s.tempAuto, v: [0, 45, 1, v => v + ' °C'] },
  { t: 'sky', g: 'Temperatur und Wind', k: 'wind', a: 'range', n: 'Wind', v: [0, 40, 1, F.kmh] },

  { t: 'rules', g: 'Strafen', k: 'noPenalties', a: 'sw', n: 'Alle Strafen aus', d: 'Falschfahren, Abkürzen und Frühstart bleiben ohne Folgen, Crashes kosten keine Punkte' },
  { t: 'rules', g: 'Strafen', k: 'wrongWay', a: 'sw', n: 'Umdrehen erlaubt', d: 'Aus: Das Spiel bestraft Falschfahren. Es irrt sich dabei manchmal', w: s => !s.noPenalties },
  { t: 'rules', g: 'Strafen', k: 'cuts', a: 'seg', n: 'Abkürzen', d: '„Gas weg“ heißt: Das Spiel nimmt dir danach kurz das Gas', o: 'race', v: [['egal', 'Egal'], ['runde', 'Runde ungültig'], ['gas', 'Gas weg']], w: s => !s.noPenalties },
  { t: 'rules', g: 'Strafen', k: 'jumpStart', a: 'seg', n: 'Frühstart', o: 'race', v: [[0, 'Auto gesperrt'], [1, 'In die Box'], [2, 'Durchfahrt']], w: s => !s.noPenalties },
  { t: 'rules', g: 'Strafen', k: 'crashCost', a: 'seg', n: 'Crash beim Punktesammeln', o: 'traffic', v: [['leben', 'Kostet ein Leben'], ['kombi', 'Kostet die Kombi'], ['egal', 'Nichts']], w: s => s.score && !s.noPenalties },
  { t: 'rules', g: 'Strafen', k: 'lives', a: 'num', n: 'Leben je Lauf', o: 'traffic', v: [1, 5, 1], w: s => s.score && !s.noPenalties && s.crashCost === 'leben' },
  { t: 'rules', g: 'Auf der Straße', k: 'pitLimit', a: 'sw', n: 'Tempolimit in der Box', o: 'free' },
  { t: 'rules', g: 'Auf der Straße', k: 'noTeleport', a: 'sw', n: 'Kein Zurück in die Box', d: 'Wer liegen bleibt, muss selbst heimfahren' },
  { t: 'rules', g: 'Auf der Straße', k: 'rescue', a: 'sw', n: 'Autos retten', d: 'Wer durch die Map fällt oder in einer Wand klemmt, wird zurückgesetzt' },
  { t: 'rules', g: 'Auf der Straße', k: 'radar', a: 'sw', n: 'Radar im Spiel', d: 'Zeigt, wer dicht neben dir ist oder schnell von hinten kommt' },
  { t: 'rules', g: 'Auf der Straße', k: 'kurven', a: 'sw', n: 'Kurven im Spiel', d: 'Kleine Karte der Straße voraus und die nächste Kurve: wie eng und wie weit' },
  { t: 'rules', g: 'Auf der Straße', k: 'headlights', a: 'sw', n: 'Licht ist Pflicht' },
  { t: 'rules', g: 'Auf der Straße', k: 'paint', a: 'sw', n: 'Farbe im Spiel ändern', d: 'Jeder kann sein Auto unterwegs umfärben, zu finden im Chat', o: 'free' },
  { t: 'rules', g: 'Auf der Straße', k: 'mirror', a: 'sw', n: 'Virtueller Spiegel für alle' },
  { t: 'rules', g: 'Mitspieler', k: 'helper', a: 'sw', n: 'Menü im Spiel', d: 'Sagt, warum ein Auto kein Gas annimmt, und bringt dich zu Freunden oder zurück auf die Straße. Zu finden im Chat unter der Glühbirne.' },
  { t: 'rules', g: 'Mitspieler', k: 'votes', a: 'sw', n: 'Abstimmungen', d: 'Alle dürfen über Rauswurf und nächste Session abstimmen' },
  { t: 'rules', g: 'Mitspieler', k: 'afk', a: 'range', n: 'Untätige rauswerfen', v: [0, 60, 1, v => v ? 'nach ' + v + ' min' : 'nie'] },

  { t: 'net', g: 'Server', k: 'name', a: 'text', n: 'Name', v: [60, 'Linke Spur'] },
  { t: 'net', g: 'Server', k: 'password', a: 'text', n: 'Passwort', d: 'Leer heißt: Jeder mit dem Code kommt rein. Nur Buchstaben und Zahlen.', v: [32, 'kein Passwort'] },
  { t: 'net', g: 'Server', k: 'welcome', a: 'text', n: 'Begrüßung', d: 'Steht beim Reinkommen im Chat', v: [300, 'zum Beispiel: Sprit gibt es in der Box'] },
  { t: 'net', g: 'Server', k: 'adminPw', a: 'text', n: 'Admin-Passwort', d: 'Ab 8 Zeichen. Damit steuerst du den Server im Chat mit /admin. Leer: Der Launcher denkt sich eins aus.', v: [32, 'automatisch'] },
  { t: 'net', g: 'Ports', k: 'port', a: 'port', n: 'Spiel', d: 'TCP und UDP' },
  { t: 'net', g: 'Ports', k: 'httpPort', a: 'port', n: 'Infos und Downloads', d: 'Nur TCP' },
  { t: 'net', g: 'Ports', k: 'autoPort', a: 'sw', n: 'Belegtem Port ausweichen', d: 'Sitzt ein anderes Programm drauf, nimmt der Server für diesen Start den nächsten freien' },
  { t: 'net', g: 'Freunde reinlassen', k: 'direct', a: 'sw', n: 'Einladung ohne Portfreigabe', d: 'Freunde kommen mit dem Code, der mit LS- beginnt, direkt zu dir' },
  { t: 'net', g: 'Freunde reinlassen', k: 'upnp', a: 'sw', n: 'Router automatisch freigeben', d: 'Öffnet die Ports, solange der Server läuft' },
  { t: 'net', g: 'Freunde reinlassen', k: 'shareMods', a: 'sw', n: 'Mods an Freunde verteilen', d: 'Wer mitfährt, lädt fehlende Autos und die Map direkt von dir. Beim ersten Start wird dafür gepackt.' },
  { t: 'net', g: 'Freunde reinlassen', k: 'strict', a: 'sw', n: 'Nur genau gleiche Mods', d: 'Wirft jeden raus, dessen Dateien abweichen. Gegen Schummeln, macht aber oft Ärger.' },
  { t: 'net', g: 'Leitung', k: 'sendRate', a: 'range', n: 'Meldungen pro Sekunde', d: 'Mehr macht Mitspieler flüssiger und braucht mehr Upload. 20 reicht meistens.', v: [10, 60, 5, v => v] },
  { t: 'net', g: 'Leitung', k: 'loadMinutes', a: 'range', n: 'Zeit zum Laden', d: 'So lange wartet der Server auf langsame PCs', v: [3, 30, 1, F.min] }
]
const SET = Object.fromEntries(SETS.map(x => [x.k, x]))
const ONLY = { traffic: [s => s.mode === 'traffic', 'Gilt nur im Modus „Mit Bots“.'], race: [s => s.mode === 'race', 'Gilt nur im Rennen.'], free: [s => s.mode !== 'race', 'Gilt nicht im Rennen.'], players: [s => s.mode !== 'traffic', 'Gilt nicht im Modus „Mit Bots“.'] }

// Was nur dich betrifft, egal auf welchem Server
const MINE = [
  { g: 'Reinfahren', k: 'direct', a: 'sw', n: 'Direkt ins Spiel', d: 'Startet Assetto Corsa sofort mit deinem Auto. Aus: Der Content Manager zeigt erst sein Server-Fenster.' },
  { g: 'Reinfahren', k: 'follow', a: 'sw', n: 'Bei neuer Map mitkommen', d: 'Wechselt der Host die Map oder startet sein Server neu, geht es von selbst weiter. Fehlende Mods lädt der Launcher vorher.' },
  { g: 'Reinfahren', k: 'aids', a: 'sw', n: 'Fahrhilfen beim Start setzen', d: 'Überschreibt jedes Mal deine Fahrhilfen im Content Manager. Der Server kann trotzdem etwas verbieten.', w: s => s.direct },
  { g: 'Deine Fahrhilfen', k: 'auto', a: 'sw', n: 'Automatik', d: 'Schaltet für dich. Klemmt sie bei einem Mod, schalte sie im Spiel mit Strg+G aus.', w: s => s.direct && s.aids },
  { g: 'Deine Fahrhilfen', k: 'clutch', a: 'sw', n: 'Automatische Kupplung', w: s => s.direct && s.aids },
  { g: 'Deine Fahrhilfen', k: 'blip', a: 'sw', n: 'Zwischengas beim Runterschalten', w: s => s.direct && s.aids },
  { g: 'Deine Fahrhilfen', k: 'abs', a: 'seg', n: 'ABS', v: [[0, 'Aus'], [1, 'Ab Werk'], [2, 'Immer']], w: s => s.direct && s.aids },
  { g: 'Deine Fahrhilfen', k: 'tc', a: 'seg', n: 'Traktionskontrolle', v: [[0, 'Aus'], [1, 'Ab Werk'], [2, 'Immer']], w: s => s.direct && s.aids },
  { g: 'Deine Fahrhilfen', k: 'stability', a: 'range', n: 'Stabilitätshilfe', v: [0, 100, 5, F.dmg], w: s => s.direct && s.aids },
  { g: 'Deine Fahrhilfen', k: 'line', a: 'sw', n: 'Ideallinie', w: s => s.direct && s.aids },
  { g: 'Deine Fahrhilfen', k: 'brake', a: 'sw', n: 'Automatisch bremsen', w: s => s.direct && s.aids }
]
const ME = Object.fromEntries(MINE.map(x => [x.k, x]))

const PHYS = [ // setzt nur, was hier steht
  ['Locker', 'ABS und Traktionskontrolle für alle, kein Schaden, volle Haftung', { abs: 2, tc: 2, stability: true, noAutoBrake: false, grip: 100, tyreWear: -1, blankets: true, damage: 0, fuel: -1, slipstream: 100 }],
  ['Straße', 'Nur Hilfen, die das Auto wirklich hat, etwas weniger Grip, kleine Schäden', { abs: 1, tc: 1, stability: false, noAutoBrake: false, grip: 96, tyreWear: -1, blankets: true, damage: 20, fuel: -1, slipstream: 100 }],
  ['Echt', 'Kalte Reifen, Verschleiß, Sprit und voller Schaden', { abs: 1, tc: 1, stability: false, noAutoBrake: true, grip: 94, tyreWear: 100, blankets: false, damage: 100, fuel: 100, slipstream: 100 }]
]

// ---------- Stimmungen ----------
let laune = [], launeFor = '', day = null // day: Auf- und Untergang auf dieser Map
const mooded = s => laune.find(x => x.weather === s.weather && x.minutes === s.minutes && !s.realTime && !s.timeSpeed)?.id
const moodMap = () => live() ? S.active.track : cfg.track // die Sonne steht überall anders
const moodKey = s => [moodMap(), laune.map(x => x.minutes), mooded(s)]
function moods() { // acht Bilder, jedes stellt Uhrzeit, Wetter und Look
  const t = moodMap(), on = mooded(live() ? S.live : cfg)
  if (launeFor !== t) { launeFor = t; api('/api/laune').then(v => { laune = v.list; day = v.rise > 60 && v.set > v.rise + 120 && v.set < 1380 ? [v.rise, v.set] : null; const css = document.documentElement.style; css.setProperty('--auf', (day ? day[0] / 14.4 : 26) + '%'); css.setProperty('--ab', (day ? day[1] / 14.4 : 79) + '%'); render() }, () => { launeFor = '' }) }
  return `<div class="moods">${laune.map(x => `<button class="card" data-laune="${x.id}" aria-pressed="${x.id === on}"><span class="pic"><img alt="" decoding="async" src="/himmel/${x.id}.jpg"></span><b>${x.name}</b></button>`).join('')}</div>`
}
const sunny = m => !day ? m : m < day[0] ? m / day[0] * 390 : m < day[1] ? 390 + (m - day[0]) / (day[1] - day[0]) * 770 : 1160 + (m - day[1]) / (1440 - day[1]) * 279 // das Bild oben malt einen Tag von 6:30 bis 19:20 Uhr
async function setMood(id) {
  const x = laune.find(x => x.id === id), v = await run('/api/laune', { id }); if (!v) return
  dirty = 0; cfg = S.settings = v.settings; if (v.bild) { gfxN++; B = v.bild }
  toast(`${x.name}, ${clock(x.minutes)} Uhr. ${live() ? 'Dein Server stellt um.' : 'Gilt beim nächsten Start deines Servers.'}${id === 'regen' ? ' Tropfen und nasse Straße zeigt nur die bezahlte Vorschau des Patches.' : ''}`); render()
}

// ---------- Bedienelemente ----------
const slider = (k, v, [lo, hi, by, f], label, cls = '') => `<div class="range"><input type="range" class="${cls}" min="${lo}" max="${hi}" step="${by}" value="${v}" data-range="${k}" aria-label="${label}"><output data-out="${k}">${f(v)}</output></div>`
const sw = (key, t, d, on, act = 'data-toggle') => `<div class="field sw"><span>${t}${d ? `<small>${d}</small>` : ''}</span><button class="switch" role="switch" ${act}="${key}" aria-checked="${!!on}" aria-label="${t}"></button></div>`
const stepper = (key, val, [lo, hi]) => `<div class="step"><button class="btn icon" data-step="${key}" data-d="-1" aria-label="weniger">${icon('minus')}</button><input type="number" id="f-${key}" data-text="${key}" min="${lo}" max="${hi}" value="${val}"><button class="btn icon" data-step="${key}" data-d="1" aria-label="mehr">${icon('plus')}</button></div>`
const opts = (key, list, val) => `<div class="opts">${list.map(([v, t, d]) => `<button class="opt" data-set="${key}" data-v="${v}" aria-pressed="${v === val}"><b>${t}</b>${d ? `<small>${d}</small>` : ''}</button>`).join('')}</div>`
const wide = x => ['opts', 'day', 'wx'].includes(x.a)
function row(x, s, note = '') { // eine Zeile
  const v = s[x.k], text = [x.d, note].filter(Boolean).join(' '), field = (ctl, cls = '', tag = 'span', at = '') => `<div class="field ${cls}"><${tag}${at}>${x.n}${text ? `<small>${text}</small>` : ''}</${tag}>${ctl}</div>`
  if (x.a === 'sw') return sw(x.k, x.n, text, v)
  if (x.a === 'seg') return field(seg(x.n, x.v, v, `data-set="${x.k}"`), 'fit')
  if (x.a === 'range') return field(slider(x.k, v, x.v, x.n))
  if (x.a === 'num') return field(stepper(x.k, v, x.v), 'fit', 'label', ` for="f-${x.k}"`)
  if (x.a === 'text') return field(`<input type="text" id="f-${x.k}" data-text="${x.k}" value="${esc(v)}" maxlength="${x.v[0]}" placeholder="${x.v[1]}" autocomplete="off" spellcheck="false">`, '', 'label', ` for="f-${x.k}"`)
  if (x.a === 'maps') return field(`<button class="btn small" data-part="track" data-to="vote">Aussuchen</button>`, 'fit').replace('</span>', `<small>${esc(s.maps.map(m => { const [t, l] = m.split('|'); return layout(t, l)?.name || track(t)?.name || t }).join(', ') || 'Alle Maps, die zum Modus passen')}</small></span>`)
  if (x.a === 'port') return field(`<input type="number" id="f-${x.k}" data-text="${x.k}" min="1024" max="65535" value="${v}">`, '', 'label', ` for="f-${x.k}"`) + `<div class="port" data-port="${x.k}"></div>`
  return `<div class="block"><h3>${x.n}</h3>${x.a === 'opts' ? opts(x.k, x.v, v) : x.a === 'wx' ? `<div class="sky">${WX.map(w => `<button class="opt" data-set="weather" data-v="${w[0]}" aria-pressed="${w[0] === wxOf(v)}">${icon(w[2])}${w[1]}</button>`).join('')}</div>` : `<div class="form">${slider(x.k, v, [0, 1435, 5, clock], x.n, 'day')}</div>`}</div>`
}
function groups(list, s, name = x => x.g, note) { // Zeilen unter ihren Überschriften, die großen Auswahlfelder zuerst
  const by = new Map(); for (const x of list) if (!wide(x)) by.set(name(x), [...by.get(name(x)) || [], x])
  return list.filter(wide).map(x => row(x, s)).join('') + `<div class="sets">${[...by].map(([g, l]) => `<section class="block"><h3>${g}</h3><div class="form">${l.map(x => row(x, s, note?.(x))).join('')}</div></section>`).join('')}</div>`
}
function sync(r, s, all) { // Werte nachziehen, ohne neu zu bauen: Scrollstand und Fokus bleiben
  if (typeof r === 'string') r = $(r)
  if (!r) return
  const put = (i, v) => { if (i !== document.activeElement && i.value !== String(v)) i.value = v }
  $$('[data-set]', r).forEach(b => b.setAttribute('aria-pressed', String(b.dataset.set === 'weather' ? wxOf(s.weather) : s[b.dataset.set]) === b.dataset.v))
  $$('[data-toggle]', r).forEach(b => b.setAttribute('aria-checked', !!s[b.dataset.toggle]))
  $$('[data-text]', r).forEach(i => put(i, s[i.dataset.text]))
  $$('[data-range]', r).forEach(i => { const k = i.dataset.range, f = k === 'minutes' ? clock : all[k].v[3]; if (+i.value !== s[k]) i.value = s[k]; fill(i); i.nextElementSibling.textContent = f(s[k]) })
  $$('[data-step]', r).forEach(b => { const [lo, hi] = all[b.dataset.step].v; b.disabled = b.dataset.d < 0 ? s[b.dataset.step] <= lo : s[b.dataset.step] >= hi })
}
const step = (x, now, d) => { const [lo, hi, by] = x.v; return Math.max(lo, Math.min(hi, (d > 0 ? Math.floor(now / by) : Math.ceil(now / by)) * by + d * by)) }

// ---------- Reiter unter „Hosten“ ----------
function settings(R, tab, s, title) { // mit Titel ist es ein Schritt beim Fahren, ohne Suche
  paint(R, ['set', tab, title], () => (title ? head(title) : head(TAB[tab], find('setQ', 'Einstellung suchen, zum Beispiel Kupplung', 'long'))) + '<div class="scroll"><div id="setlist"></div></div>')
  const q = ui.setQ.trim(), fits = x => !x.o || ONLY[x.o][0](s)
  const list = SETS.filter(x => (!x.w || x.w(s)) && (q ? hit(q, x.n, x.d || '', x.g || '', TAB[x.t]) : x.t === tab && fits(x)))
  const own = garage(s).filter(car)
  paint('#setlist', [tab, q, list.map(x => x.k), q && s.mode, tab === 'phys' && own, libN, s.maps], () => q
    ? list.length ? groups(list, s, x => TAB[x.t] + (x.g && x.g !== TAB[x.t] ? ', ' + x.g : ''), x => fits(x) ? '' : ONLY[x.o][1]) : '<div class="empty"><p>Dazu gibt es keine Einstellung.</p></div>'
    : (tab === 'phys' ? `<div class="block"><h3>Voreinstellung</h3><div class="opts">${PHYS.map(([n, d], i) => `<button class="opt" data-preset="${i}"><b>${n}</b><small>${d}</small></button>`).join('')}</div></div>` : '')
      + (tab === 'sky' ? '<div class="block"><h3>Stimmung</h3><div id="s-laune"></div></div>' : '') + groups(list, s) + (tab === 'phys' ? tuneList(own) : tab === 'ride' && s.mode === 'traffic' ? trafficPick() : ''))
  if (tab === 'sky' && !q) paint('#s-laune', moodKey(s), moods)
  sync('#setlist', s, SET)
  if (tab === 'phys' && !q) {
    $$('[data-preset]').forEach(b => b.setAttribute('aria-pressed', Object.entries(PHYS[b.dataset.preset][2]).every(([k, v]) => s[k] === v)))
    $$('[data-tune]').forEach(i => { const v = s.tune[i.dataset.tune]?.[i.dataset.k] || 0; if (+i.value !== v) i.value = v; fill(i); i.nextElementSibling.textContent = tuned(i.dataset.k, v) })
  }
  if (tab === 'ride' && !q && s.mode === 'traffic') trafficCars(s)
  if (list.some(x => x.a === 'port')) ports()
}
const tuned = (k, v) => v ? k === 'ballast' ? '+' + v + ' kg' : '−' + v + ' %' : 'aus'
const tuneList = own => own.length ? `<section class="block"><h3>Autos angleichen</h3><p class="soft" style="margin:-6px 0 12px">Mehr Gewicht oder weniger Leistung für die Schnellen, damit alle mithalten.</p><div class="form">${own.map(id => `<div class="field tune"><span>${esc(car(id).name)}<small>${esc(specs(car(id)))}</small></span>${[['ballast', 'Ballast', 300, 10], ['restrictor', 'Drossel', 100, 5]].map(([k, n, hi, by]) => `<div class="range"><small>${n}</small><input type="range" min="0" max="${hi}" step="${by}" value="0" data-tune="${esc(id)}" data-k="${k}" aria-label="${n} für ${esc(car(id).name)}"><output></output></div>`).join('')}</div>`).join('')}</div></section>` : ''
const trafficPick = () => `<div class="block form"><details ${ui.trafOpen ? 'open' : ''} id="traf"><summary>Verkehrsautos selbst aussuchen</summary><p class="soft" id="trafnote" style="margin-bottom:12px"></p><div class="head">${find('trafQ', 'Auto suchen')}<button class="btn small ghost" data-act="trafauto">Automatisch wählen</button></div><div class="grid" id="trafgrid"></div></details></div>`
function trafficCars(s) {
  const n = s.trafficCars.length, auto = S.plan.autoCars.map(id => car(id)?.name).filter(Boolean)
  paint('#trafnote', [n, auto], () => n ? many(n, 'Auto ausgewählt.', 'Autos ausgewählt.') : auto.length ? `Der Launcher nimmt: ${esc(auto.slice(0, 5).join(', '))}${auto.length > 5 ? ` und ${auto.length - 5} weitere` : ''}.` : 'Noch keine Verkehrsautos da.')
  if (!$('#traf')?.open) return
  const list = LIB.cars.filter(c => hit(ui.trafQ, c.name, c.brand, c.id, c.traffic ? 'traffic verkehr' : '')).sort((a, b) => b.traffic - a.traffic)
  paint('#trafgrid', [libN, ui.trafQ], () => list.map(carCard).join(''))
  press('#trafgrid .card', b => s.trafficCars.includes(b.dataset.car))
}

// ---------- Ports ----------
let PORTS = [], portAt = 0
const portWhy = p => { const o = p.owners[0]; return !o && p.held ? 'hält Windows für Hyper-V, WSL oder Docker zurück. Dort startet kein Server.' : `ist belegt${o ? `, und zwar durch ${esc(o.name || 'ein unbekanntes Programm')}` : ''}.${o?.system ? ' Das gehört zu Windows und lässt sich nicht beenden.' : ''}` }
const portLine = p => {
  const o = p.owners[0], who = o && (o.name || 'ein unbekanntes Programm')
  const at = page === 'check' && p.label ? `<b>${p.label}:</b> Port ${p.port}` : `Port ${p.port}`
  if (p.mine) return `<span class="lamp ok"></span><p>${at} gehört gerade deinem Server.</p>`
  if (p.free) return `<span class="lamp ok"></span><p>${at} ist frei.</p>`
  return `<span class="lamp bad"></span><p>${at} ${portWhy(p)}</p>${o && !o.system && !o.self ? `<button class="btn small" data-kill="${o.pid}" data-v="${p.port}" data-name="${esc(who)}">${esc(who.length > 22 ? 'Programm' : who)} beenden</button>` : ''}${p.which ? `<button class="btn small ghost" data-nextport="${p.which}">Anderen Port nehmen</button>` : ''}`
}
function ports() { // solange man hinsieht, alle zwei Sekunden nachsehen
  const age = Date.now() - portAt, key = cfg.port + ' ' + cfg.httpPort + ' ' + (ui.extraPort || '') + ' ' + S.status
  if (age > 2000 || ports.key !== key && age > 250) { portAt = Date.now(); ports.key = key; api('/api/ports' + (ui.extraPort ? '?extra=' + ui.extraPort : '')).then(v => { PORTS = v; showPorts() }, () => {}) }
  showPorts()
}
const showPorts = () => $$('[data-port]').forEach(el => { const p = PORTS.find(p => el.dataset.port ? p.which === el.dataset.port : !p.which); paint(el, p || 0, () => p ? portLine(p) : '') })

// ---------- Profile ----------
function profiles(R) {
  if (!ui.found) { ui.found = []; api('/api/presets').then(v => { ui.found = v; render() }, () => {}) }
  paint(R, 'save', () => head('Profile') + '<div class="scroll"><div class="sets"><section class="block"><h3>Gespeichert</h3><div class="form" id="p-list"></div></section><section class="block"><h3>Einstellungen übernehmen</h3><div class="form" id="p-in"></div></section></div></div>')
  paint('#p-list', S.profiles, () => S.profiles.map(p => `<div class="field sw"><span>${esc(p)}</span><div class="chips"><button class="btn small hot" data-profile="load" data-name="${esc(p)}">Laden</button><button class="btn small" data-profile="share" data-name="${esc(p)}">${icon('copy')}Verschicken</button><button class="btn small icon ghost" data-profile="drop" data-name="${esc(p)}" aria-label="${esc(p)} löschen">${icon('trash')}</button></div></div>`).join('')
    + `<div class="field one"><form class="inline" data-form="profile"><input type="text" name="name" maxlength="60" placeholder="Name, zum Beispiel Freitagsrunde" aria-label="Name des Profils"><button class="btn">Jetzige speichern</button></form><small>Merkt sich Map, Autos, Verkehr, Physik, Wetter, Regeln und Ports. Beim Verschicken bleiben Passwörter draußen.</small></div>
      <div class="field sw"><span>Alles auf Standard<small>Map, Autos, Modus, Name und Ports bleiben</small></span><button class="btn small ghost" data-profile="reset">Zurücksetzen</button></div>`)
  const p = ui.pre
  paint('#p-in', [p && [p.path, [...p.on]], ui.found], () => p ? `<div class="field one"><b>${esc(p.name || 'Einstellungen')}</b><small>Kreuz an, was du übernehmen willst.</small></div>
      ${p.parts.map(x => `<button class="tick" role="checkbox" data-part2="${x.id}" aria-checked="${p.on.has(x.id)}"><span><b>${esc(x.title)}</b><small>${esc(x.text)}</small></span></button>`).join('')}
      <div class="field one"><div class="chips"><button class="btn hot" data-profile="apply" ${p.on.size ? '' : 'disabled'}>Übernehmen</button><button class="btn ghost" data-profile="cancel">Abbrechen</button></div></div>`
    : `<div class="field sw"><span>Aus einer Datei<small>server_cfg.ini von einem anderen Server</small></span><button class="btn small" data-profile="file">${icon('folder')}Auswählen</button></div>
      <div class="field one"><form class="inline" data-form="preset"><input type="text" name="text" placeholder="Text von einem Freund, beginnt mit LSP-" aria-label="Verschicktes Profil einfügen" autocomplete="off"><button class="btn">Ansehen</button></form></div>
      ${ui.found.map(x => `<div class="field sw"><span>${esc(x.name)}<small>Server aus dem Content Manager, ${esc(x.text)}</small></span><button class="btn small" data-profile="read" data-name="${esc(x.path)}">Ansehen</button></div>`).join('')}`)
}
const readPreset = async body => { const v = await run('/api/presets/read', body); if (v?.path) { ui.pre = { ...v, on: new Set(v.parts.map(x => x.id)) }; render() } return v }
const profile = {
  load: async n => { if (await run('/api/profiles/load', { name: n }, `„${n}“ ist geladen`)) dirty = 0 },
  share: async n => { const v = await run('/api/profiles/share', { name: n }); if (v) copy(v.text, 'Kopiert. Deine Freunde fügen den Text unter „Hosten“, „Profile“ ein.') },
  drop: n => { if (sure('p' + n, 'Zum Löschen noch einmal klicken.')) run('/api/profiles/drop', { name: n }) },
  reset: async () => { if (sure('reset', 'Alle Regler gehen zurück auf Standard. Dafür noch einmal klicken.') && await run('/api/profiles/reset', {}, 'Alles steht wieder auf Standard')) dirty = 0 },
  file: () => readPreset({}), read: n => readPreset({ path: n }), cancel: () => { ui.pre = null; render() },
  apply: async () => { const p = ui.pre; if (await run('/api/presets/apply', { path: p.path, parts: [...p.on] }, 'Übernommen')) { ui.pre = null; dirty = 0; render() } }
}

// ---------- Eigene Einstellungen ----------
const ASK = [['immer', 'Immer'], ['mehrere', 'Ab zwei Mods'], ['nie', 'Nie']]
function setup() {
  const d = S.driver, list = MINE.filter(x => !x.w || x.w(d))
  paint('#page-set', [list.map(x => x.k), S.discord], () => `<div class="page"><div class="scroll"><div class="head"><h2>Allgemein</h2></div><div data-scope="me" id="mine">${groups(list, d)}</div>
    <div class="sets" id="mine2"><section class="block"><h3>Mods installieren</h3><div class="form">${sw('auto', 'Downloads automatisch installieren', 'Nur neue Archive mit Autos oder Maps. Alles andere bleibt unberührt.', S.autoInstall, 'data-auto')}
      <div class="field fit"><span>Vorher auswählen lassen<small>Zeigt, was in einem Archiv steckt, und du kreuzt an, was du willst</small></span>${seg('Vorher auswählen lassen', ASK, S.ask, 'data-ask="1"')}</div>
      <div class="field fit"><span>Detailgrad<small>Kleinere Texturen sparen Platz und bringen Bilder pro Sekunde</small></span>${seg('Detailgrad', GRADE, cfg.detail, 'data-set="detail"')}</div>
      ${sw('ownBrowser', 'Mod-Seiten im normalen Browser öffnen', 'Nötig, wenn du dich dort mit Google anmeldest. Google sperrt das in Fenstern von Programmen.', cfg.ownBrowser)}</div></section>
    <section class="block"><h3>Discord</h3><div class="form">${S.discord
      ? '<div class="field sw"><span>Verbunden<small>Dein Kanal erfährt, wann der Server läuft, wer kommt und wer einen Rekord fährt. Wer mitliest, kann beitreten.</small></span><button class="btn small ghost" data-act="discordoff">Trennen</button></div>'
      : '<div class="field one"><form class="inline" data-form="discord"><input type="password" name="url" placeholder="Webhook-Adresse" aria-label="Webhook-Adresse" autocomplete="off"><button class="btn">Verbinden</button></form><small>Dein Kanal erfährt, wann der Server läuft, wer kommt und wer einen Rekord fährt. Wer mitliest, kann beitreten. In Discord: Kanal bearbeiten, „Integrationen“, „Webhooks“, Adresse kopieren.</small></div>'}</div></section>
    <section class="block"><h3>Launcher</h3><div class="form">${ECO()}${sw('open2', 'Freunde sehen, wenn ich da bin', 'Alle, die deinen Code haben, sehen dich in der Lobby, auch ohne Server', S.open, 'data-open2')}<div class="field sw"><span>Ordner von Assetto Corsa<small>${esc(S.setup.root || 'nicht gefunden')}</small></span><button class="btn small" data-act="folder">${icon('folder')}Ändern</button></div></div></section><section class="block" id="upd" hidden></section></div>
    <p class="soft">Alles zu deinem Server, auch Physik, Wetter und Ports, steht unter <button class="link" data-go="host" data-to="live">Hosten</button>. Womit der Launcher gebaut ist, steht unter <button class="link" data-act="newlic">Lizenzen</button>.</p></div></div>`)
  sync('#mine', d, ME)
  sync('#mine2', cfg, SET)
  $('[data-auto]', $('#mine2')).setAttribute('aria-checked', S.autoInstall)
  $('[data-open2]', $('#mine2')).setAttribute('aria-checked', S.open)
  $$('[data-ask]').forEach(b => b.setAttribute('aria-pressed', b.dataset.v === S.ask))
  updates()
}
function changeMe(v) { // sofort zeigen, kurz danach speichern
  Object.assign(S.driver, v); const n = changeMe.open = (changeMe.open || 0) + 1
  clearTimeout(changeMe.t)
  changeMe.t = setTimeout(async () => { await run('/api/driver', S.driver); if (n === changeMe.open) changeMe.open = 0 }, 150)
  render()
}
