#!/bin/sh
# Builds BlackoutMode-<version>.exe and the portable zip into dist/.
# Needs Go 1.24, LLVM (llvm-rc, llvm-cvtres) and zip.
# The libraries are in third_party, nothing is downloaded.
set -eu
cd "$(dirname "$0")/.."
VERSION=$(sed -n 's/^[[:space:]]*version[[:space:]]*=[[:space:]]*"\(.*\)"$/\1/p' main_windows.go)
test -n "$VERSION"
go test ./...
(cd res && llvm-rc /C 65001 /FO app.res app.rc && llvm-cvtres /MACHINE:X64 /OUT:../rsrc_windows_amd64.syso app.res && rm app.res)
mkdir -p dist
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H=windowsgui -s -w" -o "dist/BlackoutMode-$VERSION.exe" .
rm -f rsrc_windows_amd64.syso
(cd dist && sha256sum "BlackoutMode-$VERSION.exe" > "BlackoutMode-$VERSION.exe.sha256")
# the portable copy: the same program with a "data" folder next to it
rm -rf dist/portable && mkdir -p dist/portable/BlackoutMode/data
cp "dist/BlackoutMode-$VERSION.exe" dist/portable/BlackoutMode/BlackoutMode.exe
printf 'Портативная версия BlackoutMode: настройки, журналы и таблицы лежат в этой папке.\r\nPortable copy of BlackoutMode: settings, logs and tables are kept in this folder.\r\n' > dist/portable/BlackoutMode/data/portable.txt
rm -f "dist/BlackoutMode-$VERSION-portable.zip"
(cd dist/portable && zip -q -r "../BlackoutMode-$VERSION-portable.zip" BlackoutMode)
rm -rf dist/portable
echo "dist/BlackoutMode-$VERSION.exe"
