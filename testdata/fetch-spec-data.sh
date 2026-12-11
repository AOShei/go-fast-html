#!/usr/bin/env bash
# Downloads the conformance test data that testdata/spec-data.tsv lists
# (the CommonMark and GFM specs, the html5lib tree-construction tests)
# into a directory outside the repository, and checks each file's SHA-256.
# Nothing fetched here is committed.
#
#   testdata/fetch-spec-data.sh [dir]
#
# dir: $GOFASTHTML_SPECDATA, else ../.testdata/spec-data beside the
# repository, where the tests look for it. A file already there with
# the listed hash is not downloaded again. Needs curl and sha256sum.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
manifest=$root/testdata/spec-data.tsv
dir=${1:-${GOFASTHTML_SPECDATA:-$root/../.testdata/spec-data}}
mkdir -p "$dir"
dir=$(cd "$dir" && pwd)

# A partial download goes to a work directory beside the data, removed
# however the script ends.
work=$(mktemp -d "$dir/.work.XXXXXX")
trap 'rm -rf -- "${work:?}"' EXIT

sum() { sha256sum "$1" | cut -d' ' -f1; }

n=0
while IFS=$'\t' read -r path hash url _; do
	case $path in '' | '#'*) continue ;; esac
	case $path in /* | *..*)
		echo "refusing path '$path'" >&2
		exit 1
		;;
	esac
	n=$((n + 1))
	dest=$dir/$path
	if [ -f "$dest" ] && [ "$(sum "$dest")" = "$hash" ]; then
		continue
	fi
	tmp=$work/file
	curl -fsSL --retry 3 --max-time 120 --max-filesize $((16 * 1024 * 1024)) -o "$tmp" "$url"
	got=$(sum "$tmp")
	if [ "$got" != "$hash" ]; then
		echo "$path: SHA-256 $got, the manifest lists $hash ($url)" >&2
		exit 1
	fi
	mkdir -p "$(dirname "$dest")"
	mv -f "$tmp" "$dest"
done <"$manifest"
echo "$n files in $dir"
