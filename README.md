# Linke Spur

![Autobahn, selbst gerechnet](internal/app/beispiel.jpg)

Launcher für eigene Assetto-Corsa-Server unter Windows: Map und Auto wählen, auf Fahren drücken, Freunde kommen mit einem Code dazu, ohne Portfreigabe. Mit KI-Verkehr, Punkten, Lobby und eigener Grafik.

**[LinkeSpur.exe laden](https://github.com/lerngaertenforchheim/LinkeSpur/releases/latest/download/LinkeSpur.exe)** und starten. Auf dem PC muss Assetto Corsa sein. Windows warnt beim ersten Mal, weil das Programm nicht signiert ist: Weitere Informationen, Trotzdem ausführen. Neue Versionen kommen danach per Klick. Die Anleitung steht in [LIESMICH.txt](LIESMICH.txt).

Privates Projekt, nicht verbunden mit Kunos Simulazioni oder No Hesi.

## Aufbau

Go-Programm mit eingebetteter Weboberfläche, der Server darunter ist [AssettoServer](https://github.com/compujuckel/AssettoServer).

| Ordner | Inhalt |
|---|---|
| `internal/game` | Spiel finden, Autos und Maps einlesen |
| `internal/server` | Einstellungen, Profile, Konfiguration, Prozess, RCON, Skripte im Spiel (`punkte.lua`, `helfer.lua`) |
| `internal/spiel` | Liest den Stand des laufenden Spiels und sagt, warum ein Auto kein Gas annimmt |
| `internal/ports` | Findet das Programm auf einem Port und beendet es |
| `internal/mods` | Archive erkennen und installieren, Downloads-Ordner beobachten, Mods für Freunde packen |
| `internal/netz` | Router-Freigabe, Einladungscodes |
| `internal/tunnel` | Direkte Verbindung ohne Portfreigabe |
| `internal/neu` | Updates: nachsehen, laden, prüfen, Programm tauschen und zurück, wenn es klemmt |
| `internal/grafik` | Grafik im Spiel: Einstellungen, eigener Himmel, Filmkamera, Filter |
| `internal/app` | HTTP-Schnittstelle, Katalog (`katalog.go`, `arcmite.go`), Bilder (`bilder.go`), Spielstart (`fahren.go`), Import (`import.go`) und Oberfläche (`web/`, alle Einstellungen in `sets.js`) |
| `third_party/rardecode` | rardecode 2.4.6 mit einem Fix für RAR4-Filter, siehe `AENDERUNG.md` |

Bauen: `./build.sh`, Ergebnis in `dist/`. Testen: `go test ./...`.

## Neue Version

1. Zahl in `internal/app/version.go` erhöhen, dazu in `winres/winres.json`, `internal/grafik/filter/manifest.ini` und oben in `LIESMICH.txt`.
2. In `internal/app/neues.txt` schreiben, was neu ist: eine Zeile je Punkt, höchstens 170 Zeichen.
3. Auf `main` schieben.

Den Rest macht GitHub (`.github/workflows/raus.yml`): Tests, Umstieg auf echtem Windows durchspielen, bauen, veröffentlichen. Danach zeigt jeder Launcher den gelben Knopf. Von Hand geht es mit `./veroeffentlichen.sh`.

Der Launcher lädt nur aus dem Repo, dessen feste Nummer in `internal/neu/neu.go` steht. Vor dem Tausch prüft er Größe, SHA-256 und mit `-probe VERSION`, ob das neue Programm startet und die versprochene Version ist. Dieser Schalter muss in jeder Version bleiben. Meldet sich die Oberfläche der neuen Version nicht, kommt die alte zurück.

## Entwickeln

Zum Entwickeln ohne Windows: `python3 test/fakeac.py /tmp/ac` baut ein nachgemachtes Spielverzeichnis, dann `go run . -headless -ac /tmp/ac -data /tmp/daten` und die ausgegebene Adresse im Browser öffnen.

`internal/app/direkt.json` listet die Mods von assettocorsa.club, deren Datei direkt dort liegt (Knopf „Laden“). Alle anderen öffnen mit `-seite URL` ein Fenster mit der Seite des Erstellers.

Eine neue Version von AssettoServer trägt man in `internal/server/files.go` ein (Version und Prüfsummen).

`python3 test/umstieg.py ORDNER` spielt Updates mit nachgemachtem GitHub durch.

## Lizenzen

Der Verkehrszusatz unter `internal/server/verkehr` steht wie AssettoServer unter der AGPL 3. `third_party/rardecode`, die Schrift und alle Pakete haben ihre eigenen Lizenzen, gesammelt in [lizenzen.txt](internal/app/web/lizenzen.txt). Neue Pakete: `LINKESPUR_SCHREIBEN=1 go test ./internal/app -run Lizenzen`.
