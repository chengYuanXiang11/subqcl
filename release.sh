#!/bin/sh
set -eu
cd "$(dirname "$0")"
version=$(sed -n 's/^const version = "\([^"]*\)"$/\1/p' main.go)
test -n "$version"
out=release/$version
mkdir -p "$out"
stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/skill"
cp README.md "$stage"
cp skill/SKILL.md "$stage/skill"
cp -R skill/references skill/clients "$stage/skill/"
chmod 755 "$stage/skill" "$stage/skill/references" "$stage/skill/clients"
chmod 644 "$stage"/skill/*/*.md
python3 -I -B npm/prepare-release.py --notices > "$stage/THIRD_PARTY_NOTICES.txt"
chmod 644 "$stage/README.md" "$stage/skill/SKILL.md" "$stage/THIRD_PARTY_NOTICES.txt"
for target in darwin-arm64 darwin-amd64 linux-arm64 linux-amd64 windows-amd64; do
 os=${target%-*}
 arch=${target#*-}
 name=subqcl
 if [ "$os" = windows ]; then name=subqcl.exe; fi
 CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -buildvcs=false -trimpath -ldflags='-s -w' -o "$stage/$name" .
 if [ "$os" = windows ]; then
  dest="$PWD/$out/subqcl-$target.zip"
  (cd "$stage" && zip -q -X -FS "$dest" "$name" README.md skill/SKILL.md skill/clients/*.md skill/references/*.md THIRD_PARTY_NOTICES.txt)
 else
  dest="$PWD/$out/subqcl-$target.tar.gz"
  (cd "$stage" && COPYFILE_DISABLE=1 tar -czf "$dest" "$name" README.md skill/SKILL.md skill/clients/*.md skill/references/*.md THIRD_PARTY_NOTICES.txt)
 fi
done
cd "$out"
shasum -a 256 subqcl-* > SHA256SUMS
python3 -I -B - "$version" <<'PY'
from pathlib import Path
import json, sys
rows=[line.split() for line in Path('SHA256SUMS').read_text().splitlines()]
Path('manifest.json').write_text(json.dumps(dict(version=sys.argv[1],files=[dict(file=f,sha256=h) for h,f in rows]),indent=2)+'\n')
PY
shasum -a 256 -c SHA256SUMS
