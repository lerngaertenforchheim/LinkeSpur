#!/bin/bash
# Baut LinkeSpurVerkehr.dll aus Verkehr.cs.
#   bauen.sh <AssettoServer>
# <AssettoServer> ist das Serverprogramm (Linux oder Windows) in genau der
# Version, die der Launcher lädt. Gebraucht werden python3 und das .NET-SDK.
set -e
hier=$(cd "$(dirname "$0")" && pwd)
teile=$(mktemp -d)
trap 'rm -rf "$teile"' EXIT
python3 "$hier/auspacken.py" "$1" "$teile"
refs=()
for f in "$teile"/*.dll; do
  case $f in *.resources.dll) ;; *) refs+=("-r:$f") ;; esac
done
sdk=$(dotnet --list-sdks | tail -1 | sed -E 's/^([^ ]+) \[(.*)\]$/\2\/\1/')
dotnet "$sdk/Roslyn/bincore/csc.dll" -nologo -noconfig -nostdlib -target:library -optimize+ -deterministic+ -debug- \
  -langversion:latest -nullable:enable -unsafe -pathmap:"$hier"=verkehr -out:"$hier/LinkeSpurVerkehr.dll" "${refs[@]}" "$hier/Verkehr.cs"
