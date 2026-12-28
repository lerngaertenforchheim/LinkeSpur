"""Spielt Updates per Klick echt durch, mit nachgemachtem GitHub.

    python3 test/umstieg.py ARBEITSORDNER [FALL ...]

Baut zwei Fassungen, startet die alte, lässt sie umsteigen und schaut, was dabei
herauskommt. Unter Windows läuft der Launcher dabei mit seinem echten Fenster.
Fälle: gut, stirbt, kaputt, zettel, stopp.
"""
import atexit, hashlib, http.cookiejar, http.server, json, os, shutil, socket, subprocess, sys, threading, time, urllib.error, urllib.request

HIER = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
WINDOWS = os.name == 'nt'
EXE = '.exe' if WINDOWS else ''
TEXT = 'Dichterer Verkehr\nNeue Map\nMehr Autos'


def frei():
    with socket.socket() as s:
        s.bind(('127.0.0.1', 0))
        return s.getsockname()[1]


class Hub(http.server.BaseHTTPRequestHandler):
    """GitHub, so weit der Launcher es braucht."""
    datei, status, falsch, tempo, tag = b'', 200, False, 40e6, 'v99.1'

    def log_message(self, *a):
        pass

    def aus(self, code, body=b'', **kopf):
        self.send_response(code)
        for k, v in kopf.items():
            self.send_header(k, v)
        self.send_header('Content-Length', str(len(body)))
        self.end_headers()
        try:
            for i in range(0, len(body), 1 << 18):
                self.wfile.write(body[i:i + (1 << 18)])
                time.sleep((1 << 18) / Hub.tempo if len(body) > 1 << 18 else 0)
        except OSError:
            pass  # abgebrochen

    def do_GET(self):
        hier, sha = 'http://' + self.headers['Host'], hashlib.sha256(Hub.datei).hexdigest()
        if self.path == '/repositories/77/releases/latest':
            exe = dict(name='LinkeSpur.exe', state='uploaded', size=len(Hub.datei), digest='sha256:' + ('0' * 64 if Hub.falsch else sha), browser_download_url=hier + '/exe')
            self.aus(Hub.status, json.dumps(dict(tag_name=Hub.tag, body=TEXT, assets=[exe])).encode())
        elif self.path == '/ich/spur/releases/latest/download/update.json':
            self.aus(302, Location='/speicher/77/abc')
        elif self.path == '/speicher/77/abc':
            self.aus(200, json.dumps(dict(version='99.1', size=len(Hub.datei), sha256=sha, text=TEXT)).encode())
        elif self.path in ('/exe', '/ich/spur/releases/download/v99.1/LinkeSpur.exe'):
            self.aus(200, Hub.datei)
        else:
            self.aus(404)


def bauen(version, ziel, port):
    ort = f'http://127.0.0.1:{port}/'
    neu = 'linkespur/internal/neu.'
    flags = f'-s -w -X linkespur/internal/app.Version={version} -X {neu}Name=ich/spur -X {neu}Nummer=77 -X {neu}API={ort}repositories/ -X {neu}Seite={ort}'
    subprocess.run(['go', 'build', '-trimpath', '-ldflags', flags + (' -H windowsgui' if WINDOWS else ''), '-o', ziel, '.'], cwd=HIER, check=True)


class Spiel:
    def __init__(self, ordner, fall, alt):
        self.base = os.path.join(ordner, f'{fall} ü (1)')
        self.exe, self.data = os.path.join(self.base, 'Programm', 'Linke Spur' + EXE), os.path.join(self.base, 'Daten')
        self.adresse, self.seen = os.path.join(self.base, 'adresse.txt'), None
        os.makedirs(os.path.dirname(self.exe))
        shutil.copy(alt, self.exe)
        self.env = dict(os.environ, LINKESPUR_ADRESSE=self.adresse, LINKESPUR_CM='1', LINKESPUR_DOWNLOADS=os.path.join(self.base, 'dl'), LINKESPUR_DOKUMENTE=os.path.join(self.base, 'docs'))
        self.args = ([] if WINDOWS else ['-headless']) + ['-data', self.data, '-ac', os.path.join(ordner, 'ac')]
        self.p = subprocess.Popen([self.exe] + self.args, env=self.env, stdout=subprocess.DEVNULL)
        self.verbinden()

    def verbinden(self, frist=90):
        """Wartet auf den nächsten Launcher."""
        ende = time.time() + frist
        while time.time() < ende:
            try:
                url = open(self.adresse).read()
                if url and url != self.seen:
                    self.base_url = url.split('/?')[0]
                    self.o = urllib.request.build_opener(urllib.request.ProxyHandler({}), urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()))
                    self.o.open(url, timeout=5).read()
                    self.seen = url
                    return self.stand()
            except (OSError, urllib.error.URLError):
                pass
            time.sleep(.1)
        raise SystemExit('FEHLER: kein Launcher da')

    def fenster(self, frist=120):
        """Wartet, bis das neue Fenster selbst da ist. Erst danach fragt dieser Test."""
        lebt, ende = os.path.join(self.data, 'update', 'lebt.txt'), time.time() + frist
        while WINDOWS and not os.path.exists(lebt):
            soll(time.time() < ende, 'das neue Fenster meldet sich nicht')
            time.sleep(.2)

    def stand(self):
        s = json.load(self.o.open(self.base_url + '/api/state', timeout=10))
        return dict(s['neu'], ist=s['version'], name=s['settings']['name'])

    def sagen(self, pfad, was=None):
        r = urllib.request.Request(self.base_url + pfad, data=json.dumps(was or {}).encode(), headers={'Content-Type': 'application/json'})
        try:
            return json.load(self.o.open(r, timeout=60))
        except urllib.error.HTTPError as e:
            return json.load(e)

    def bis(self, was, f, frist=40):
        ende = time.time() + frist
        while time.time() < ende:
            s = self.stand()
            if f(s):
                return s
            time.sleep(.05)
        raise SystemExit(f'FEHLER: {was} dauert zu lange: {s}')

    def bis_zu(self):
        """Wartet, bis der laufende Launcher weg ist, und sagt, was er vorher anzeigte."""
        seen = set()
        for _ in range(4000):
            try:
                seen.add(self.stand()['stand'])
            except (OSError, ValueError, urllib.error.URLError):
                return seen
            time.sleep(.03)
        raise SystemExit('FEHLER: der alte Launcher geht nicht zu')

    def ist(self, version):
        return subprocess.run([self.exe, '-probe', version]).returncode == 0

    def schluss(self):
        if WINDOWS:
            subprocess.run(['taskkill', '/F', '/IM', os.path.basename(self.exe)], capture_output=True)
        else:
            subprocess.run(['pkill', '-f', self.exe.replace('(', r'\(').replace(')', r'\)')])


def soll(ok, was):
    if not ok:
        raise SystemExit(f'FEHLER: {was}')


def bild(ordner, name):
    """Nimmt unter Windows den Bildschirm auf."""
    if WINDOWS:
        ziel = os.path.join(ordner, name + '.png')
        subprocess.run(['powershell', '-NoProfile', '-Command', 'Add-Type -AssemblyName System.Windows.Forms,System.Drawing; $b=[System.Windows.Forms.SystemInformation]::VirtualScreen; '
                        '$i=New-Object System.Drawing.Bitmap $b.Width,$b.Height; [System.Drawing.Graphics]::FromImage($i).CopyFromScreen($b.Location,[System.Drawing.Point]::Empty,$b.Size); $i.Save("' + ziel + '")'])


def spielen(ordner, fall, alt, neu, tot):
    Hub.datei = open(tot if fall == 'stirbt' else neu, 'rb').read()
    Hub.status, Hub.falsch, Hub.tempo, Hub.tag = 403 if fall == 'zettel' else 200, fall == 'kaputt', 4e6 if fall == 'stopp' else 40e6, 'v99.1'
    s = Spiel(ordner, fall, alt)
    atexit.register(s.schluss)
    n = s.stand()
    soll(n['ist'] == '99.0' and n['da'] and n['an'], n)
    e = json.load(s.o.open(s.base_url + '/api/state'))['settings']
    s.sagen('/api/settings', dict(e, name='Testrunde'))
    n = s.bis('das Update zu sehen', lambda n: n['version'])
    soll(n['version'] == '99.1' and n['text'] == TEXT and not n['fehler'], n)
    bild(ordner, fall + '-1')
    if fall == 'kaputt':
        s.sagen('/api/neu/los')
        n = s.bis('der Fehler', lambda n: n['fehler'])
        soll('beschädigt' in n['fehler'] and s.ist('99.0') and not os.path.exists(os.path.join(s.data, 'update', 'neu.exe')), n)
        Hub.falsch = False
        s.sagen('/api/neu/suchen')
    if fall == 'stopp':
        s.sagen('/api/neu/los')
        s.bis('das Laden', lambda n: n['done'] > 1e6)
        s.sagen('/api/neu/stopp')
        n = s.bis('das Abbrechen', lambda n: n['stand'] == '', 5)
        soll(not n['fehler'] and s.ist('99.0'), n)
        Hub.tempo = 40e6
    r = s.sagen('/api/neu/los')
    soll(r == {'ok': True}, r)
    seen = s.bis_zu()
    soll('startet' in seen, seen)
    if fall != 'stirbt':
        s.fenster()
    n = s.verbinden()
    soll(n['name'] == 'Testrunde', 'die Einstellungen sind weg')
    if fall == 'stirbt':
        soll(n['ist'] == '99.0' and n['klemmt'] and s.ist('99.0'), n)
        soll(s.bis('das Update noch zu sehen', lambda n: n['version'])['weg'], 'bietet die kaputte Version gleich wieder an')
    else:
        soll(n['ist'] == '99.1' and n['von'] == '99.0' and n['alt'] == '99.0' and not n['klemmt'] and s.ist('99.1'), n)
        time.sleep(3)
        bild(ordner, fall + '-2')
    if fall == 'gut':
        s.sagen('/api/neu/gelesen')
        r = s.sagen('/api/neu/zurueck')
        soll(r == {'ok': True}, r)
        s.bis_zu()
        s.fenster()
        n = s.verbinden()
        soll(n['ist'] == '99.0' and not n['alt'] and not n['klemmt'] and s.ist('99.0'), n)
    da = os.listdir(os.path.dirname(s.exe))
    soll(da == [os.path.basename(s.exe)], da)
    s.schluss()
    print('gut:', fall, flush=True)
    time.sleep(1)


def main():
    ordner, faelle = os.path.abspath(sys.argv[1]), sys.argv[2:] or ['gut', 'stirbt', 'kaputt', 'zettel', 'stopp']
    os.makedirs(ordner, exist_ok=True)
    subprocess.run([sys.executable, os.path.join(HIER, 'test', 'fakeac.py'), os.path.join(ordner, 'ac')], check=True, stdout=subprocess.DEVNULL)
    port = frei()
    alt, neu, tot = (os.path.join(ordner, x + EXE) for x in ('alt', 'neu', 'tot'))
    bauen('99.0', alt, port)
    bauen('99.1', neu, port)
    # Eine Fassung, die den Probelauf besteht und danach sofort stirbt
    os.makedirs(os.path.join(ordner, 'tot-quelle'), exist_ok=True)
    with open(os.path.join(ordner, 'tot-quelle', 'main.go'), 'w') as f:
        f.write('package main\n\nimport "os"\n\nfunc main() {\n\tif len(os.Args) > 1 && os.Args[1] == "-probe" {\n\t\treturn\n\t}\n\tos.Exit(1)\n}\n')
    subprocess.run(['go', 'build', '-o', tot, os.path.join(ordner, 'tot-quelle', 'main.go')], check=True)
    hub = http.server.ThreadingHTTPServer(('127.0.0.1', port), Hub)
    threading.Thread(target=hub.serve_forever, daemon=True).start()
    for fall in faelle:
        spielen(ordner, fall, alt, neu, tot)


if __name__ == '__main__':
    main()
