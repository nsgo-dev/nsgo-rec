#!/bin/bash
# The one source of the FFmpeg libraries Reel's Windows and Linux builds carry, for CI and the release workflow alike: nsgo-natives.yaml of the nsgo-media version apps/reel/go.mod pins, which nsgo build downloads them by, so bumping nsgo-media moves both workflows with no edit to either.
#
#   tools/ffmpeg.sh release                 the nsgo-media release the libraries come from, such as ffmpeg-9.0.2-5
#   tools/ffmpeg.sh libraries <target>      each library of a target such as linux_x64: its name, URL and SHA-256, tab-separated
#   tools/ffmpeg.sh download <target> <dir> downloads a target's libraries into dir under their names, checking each SHA-256, for NSGO_MEDIA_FFMPEG
#
# NSGO_NATIVES names another nsgo-natives.yaml, for tests; without it the pinned module is downloaded with go.
set -euo pipefail

usage() {
	echo "usage: tools/ffmpeg.sh release | libraries <target> | download <target> <dir>" >&2
	exit 2
}

natives() {
	if [ -n "${NSGO_NATIVES:-}" ]; then
		printf '%s\n' "$NSGO_NATIVES"
		return
	fi
	local root dir
	root=$(cd "$(dirname "$0")/.." && pwd)
	dir=$(cd "$root/apps/reel" && go mod download github.com/nsgo-dev/nsgo-media && go list -m -f '{{.Dir}}' github.com/nsgo-dev/nsgo-media)
	if command -v cygpath >/dev/null; then
		dir=$(cygpath -u "$dir")
	fi
	printf '%s\n' "$dir/internal/ffmpeg/library/nsgo-natives.yaml"
}

# The file's layout is the one nsgo-media's tools/ffmpeg -natives writes: under "libraries:", a two-space indented target, then for each library "- name:", "url:" and "sha256:".
libraries() {
	local file=$1 target=$2 list
	list=$(awk -v target="$target" '
		{ sub(/\r$/, "") }
		/^libraries:/ { inside = 1; next }
		inside && /^[^ ]/ { inside = 0 }
		!inside { next }
		/^  [^ ]/ { current = $1; sub(/:.*/, "", current); next }
		current != target { next }
		$1 == "-" && $2 == "name:" { name = $3; url = ""; next }
		$1 == "url:" { url = $2; next }
		$1 == "sha256:" { sum = $2; gsub(/"/, "", sum); if (name != "" && url != "") print name "\t" url "\t" sum; name = "" }
	' "$file")
	if [ -z "$list" ]; then
		echo "$file lists no FFmpeg libraries for $target" >&2
		return 1
	fi
	printf '%s\n' "$list"
}

sha256() {
	if command -v sha256sum >/dev/null; then
		sha256sum <"$1" | cut -d' ' -f1
	else
		shasum -a 256 <"$1" | cut -d' ' -f1
	fi
}

command=${1:-}
case $command in
	release)
		[ $# -eq 1 ] || usage
		file=$(natives)
		releases=$(grep -oE 'nsgo-dev/nsgo-media/releases/download/[^/]+/' "$file" | sort -u | cut -d/ -f5)
		count=$(grep -c . <<<"$releases" || true)
		if [ "$count" -ne 1 ]; then
			echo "$file names $count releases, not one: ${releases//$'\n'/ }" >&2
			exit 1
		fi
		printf '%s\n' "$releases"
		;;
	libraries)
		[ $# -eq 2 ] || usage
		libraries "$(natives)" "$2"
		;;
	download)
		[ $# -eq 3 ] || usage
		target=$2
		dir=$3
		list=$(libraries "$(natives)" "$target")
		mkdir -p "$dir"
		while IFS=$'\t' read -r name url sum; do
			curl -fsSL --retry 3 -o "$dir/$name" "$url"
			actual=$(sha256 "$dir/$name")
			if [ "$actual" != "$sum" ]; then
				echo "$name from $url has SHA-256 $actual, not $sum" >&2
				rm -f "$dir/$name"
				exit 1
			fi
			echo "$dir/$name"
		done <<<"$list"
		;;
	*)
		usage
		;;
esac
