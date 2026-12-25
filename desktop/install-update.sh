#!/bin/sh
set -eu
parent=$1
app=$2
stage=$3
archive=$4
digest=$5
backup="$stage/previous.app"
next="$stage/EraOfArcane.app"
actual=$(/usr/bin/shasum -a 256 "$archive")
[ "${actual%% *}" = "$digest" ]
/usr/bin/ditto -x -k "$archive" "$stage"
[ -x "$next/Contents/MacOS/EraOfArcane" ]
/usr/bin/codesign --verify --deep --strict "$next"
: > "$stage/ready"
for i in $(seq 1 60); do
  if ! kill -0 "$parent" 2>/dev/null; then break; fi
  sleep 1
done
if kill -0 "$parent" 2>/dev/null; then exit 1; fi
if ! mv "$app" "$backup"; then
  /usr/bin/open "$app"
  exit 1
fi
if ! mv "$next" "$app" || ! /usr/bin/open -n "$app"; then
  if [ -d "$app" ]; then mv "$app" "$stage/failed.app"; fi
  mv "$backup" "$app"
  /usr/bin/open "$app"
  exit 1
fi
rm -rf "$backup"
rm -f "$archive"
