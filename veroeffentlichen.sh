#!/bin/bash
# Stellt die Version aus internal/app/version.go auf GitHub. Danach zeigt jeder
# Launcher den gelben Knopf.
#
#   ./veroeffentlichen.sh bauen   nur bauen, Ergebnis in dist/
#   ./veroeffentlichen.sh         bauen und veröffentlichen
#
# Gibt es die Version dort schon, passiert nichts. Von selbst läuft das auf
# GitHub, sobald etwas auf main landet: .github/workflows/raus.yml.
set -euo pipefail
cd "$(dirname "$0")"
v=$(sed -n 's/^var Version = "\(.*\)"$/\1/p' internal/app/version.go)
repo=$(sed -n 's/^\tName *= "\(.*\)".*/\1/p' internal/neu/neu.go)
raus=1
if [ "${1-}" = bauen ]; then raus=; fi
[ -n "$v" ] || { echo "In internal/app/version.go steht keine Version."; exit 1; }
if [ -n "$raus" ]; then
  [ -n "$repo" ] || { echo "In internal/neu/neu.go steht kein Repo."; exit 1; }
  if gh release view "v$v" --repo "$repo" > /dev/null 2>&1; then
    echo "Version $v ist schon draußen."
    exit 0
  fi
fi

./build.sh
cp LIESMICH.txt dist/
rm -f dist/LinkeSpur.zip dist/update.json
(cd dist && zip -q9 LinkeSpur.zip LinkeSpur.exe LIESMICH.txt)

# Der Zettel ist der Ersatzweg, wenn GitHub die eigentliche Auskunft verweigert.
jq -n --arg v "$v" --argjson n "$(wc -c < dist/LinkeSpur.exe)" \
  --arg s "$(sha256sum dist/LinkeSpur.exe | cut -d' ' -f1)" --rawfile t internal/app/neues.txt \
  '{version: $v, size: $n, sha256: $s, text: $t}' > dist/update.json
cat dist/update.json

if [ -n "$raus" ]; then
  # gh legt erst einen Entwurf an und schaltet ihn frei, wenn alles oben ist.
  gh release create "v$v" --repo "$repo" --target "$(git rev-parse HEAD)" --title "Linke Spur $v" \
    --notes-file <(sed 's/^/- /' internal/app/neues.txt) --latest \
    dist/LinkeSpur.exe dist/LinkeSpur.zip dist/update.json
  echo "Version $v ist draußen."
fi
