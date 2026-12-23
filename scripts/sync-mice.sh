#!/bin/sh
# copies what the site shows of MICE out of a checkout of it: the documents
# config.toml names, and the manual pages of MICE, of ARUU and of rats
set -eu

tree=$(cd "${1:?usage: scripts/sync-mice.sh MICE_TREE}" && pwd)
site=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "${work:?}"' EXIT

rm -rf "${site:?}/mice"
mkdir -p "$site/mice/docs" "$site/mice/man"

sed -n 's/^files = \[\(.*\)\]$/\1/p' "$site/config.toml" | tr -d '"' | tr ',' '\n' | while read -r file; do
	mkdir -p "$site/mice/docs/$(dirname "$file")"
	cp "$tree/$file" "$site/mice/docs/$file"
done

# the pages of ARUU and of the tools of MICE are written from their sources
aruu=ports/base/aruu/src
(cd "$tree/$aruu/scripts/mkman" && go build -o "$work/mkman" .)

# page SOURCE NAME SECTION
page() {
	(cd "$tree" && "$work/mkman" -fmt mdoc -config result/scripts/mk/config.kv "$1") >"$site/mice/man/$2.$3"
}

(cd "$tree" && grep -rl '?man' "$aruu/cmd" --include='*.c') | while read -r source; do
	case ${source#"$aruu"/cmd/} in
	linux/* | net/*) section=8 ;;
	*) section=1 ;;
	esac
	page "$source" "$(basename "$source" .c)" "$section"
done

for tool in ports/pkgtools/dtr ports/pkgtools/spc cmd/nac cmd/mkiso cmd/mkimg cmd/sysinst; do
	source=$(cd "$tree" && grep -l '?man' "$tool"/*.c)
	page "$source" "${tool##*/}" 1
done

cp "$tree"/ports/init/rats/files/*.8 "$site/mice/man/"
