#!/bin/bash
# Publishes the GitHub release of a Reel for Chrome tag (chrome-v<version>) with the given files, the extension's zip. It is never marked latest: installed copies of the desktop app read the appcasts of the repository's latest release, which has to stay the newest desktop (v*) release; tools/assert-latest.sh checks that after it. GITHUB_REPOSITORY names the repository.
#
# Running it again finishes what a failed run left: a release the tag already has keeps its files, and only the files it lacks are uploaded. Any other failure to look the release up stops it rather than creating a second.
set -euo pipefail

if [ $# -lt 3 ]; then
	echo "usage: tools/publish-chrome-release.sh <tag> <notes file> <file>..." >&2
	exit 2
fi
tag=$1
notes=$2
shift 2
repo=${GITHUB_REPOSITORY:?GITHUB_REPOSITORY names the repository}
case $tag in
chrome-v*) ;;
*)
	echo "$tag is not a Reel for Chrome tag (chrome-v<version>)" >&2
	exit 2
	;;
esac
[ -s "$notes" ] || {
	echo "The notes file $notes is missing or empty; a release never goes out without notes" >&2
	exit 1
}
for file in "$@"; do
	[ -f "$file" ] || {
		echo "$file is missing" >&2
		exit 1
	}
done

errors=$(mktemp)
trap 'rm -f "$errors"' EXIT
if assets=$(gh release view "$tag" --repo "$repo" --json assets --jq '.assets[].name' 2>"$errors"); then
	echo "The release of $tag exists; uploading only the files it lacks"
	for file in "$@"; do
		if ! grep -Fxq "$(basename "$file")" <<<"$assets"; then
			gh release upload "$tag" "$file" --repo "$repo"
		fi
	done
elif grep -q "release not found" "$errors"; then
	gh release create "$tag" "$@" --repo "$repo" --verify-tag --latest=false --title "Reel for Chrome ${tag#chrome-v}" --notes-file "$notes"
else
	cat "$errors" >&2
	echo "Could not look up the release of $tag" >&2
	exit 1
fi
