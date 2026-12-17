#!/usr/bin/env sh
set -eu

ROOT="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"
MANIFEST="$ROOT/assets/MANIFEST.txt"

if [ ! -f "$MANIFEST" ]; then
	echo "sync-assets: missing manifest: $MANIFEST" >&2
	exit 1
fi

count=0
while IFS= read -r line || [ -n "$line" ]; do
	case "$line" in
		""|\#*) continue ;;
	esac
	src="${line%% -> *}"
	dst="${line#* -> }"
	if [ "$src" = "$line" ] || [ -z "$src" ] || [ -z "$dst" ]; then
		echo "sync-assets: malformed manifest line: $line" >&2
		exit 1
	fi
	src_path="$ROOT/$src"
	dst_path="$ROOT/$dst"
	if [ ! -f "$src_path" ]; then
		echo "sync-assets: missing source file: $src" >&2
		exit 1
	fi
	mkdir -p -- "$(dirname -- "$dst_path")"
	cp -- "$src_path" "$dst_path"
	count=$((count + 1))
done < "$MANIFEST"

echo "sync-assets: copied $count files into assets/"
