#!/bin/sh
# Baut dist/LinkeSpur.exe. Braucht Go und go-winres (go install github.com/tc-hib/go-winres@latest).
set -e
cd "$(dirname "$0")"
PATH="$PATH:$(go env GOPATH)/bin"
go-winres make --in winres/winres.json --arch amd64
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -buildvcs=false -ldflags "-s -w -H windowsgui" -o dist/LinkeSpur.exe .
rm -f rsrc_windows_*.syso
ls -l dist/LinkeSpur.exe
