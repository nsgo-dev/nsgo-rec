#!/bin/bash
# Publishes the GitHub release of tag with every file in dir: a draft until every file is there, so installed copies never read a latest release without its appcasts, then marked latest. GITHUB_REPOSITORY names the repository.
#
# Running it again finishes what a failed run left: a release the tag already has, draft or published, is reused with its notes, and every file is uploaded again over the one of its name. Any other failure to look the release up stops it rather than creating a second.
set -euo pipefail

if [ $# -ne 3 ]; then
	echo "usage: tools/publish-release.sh <tag> <notes file> <dir>" >&2
	exit 2
fi
tag=$1
notes=$2
dir=$3
repo=${GITHUB_REPOSITORY:?GITHUB_REPOSITORY names the repository}

shopt -s nullglob
files=("$dir"/*)
if [ "${#files[@]}" -eq 0 ]; then
	echo "$dir holds no files to publish" >&2
	exit 1
fi

if err=$(gh release view "$tag" --repo "$repo" --json tagName 2>&1 >/dev/null); then
	echo "Reusing the release of $tag"
elif [[ $err == *"release not found"* ]]; then
	gh release create "$tag" --repo "$repo" --draft --verify-tag --title "Reel ${tag#v}" --notes-file "$notes" --generate-notes
else
	printf '%s\n' "$err" >&2
	echo "Could not look up the release of $tag" >&2
	exit 1
fi
for file in "${files[@]}"; do
	gh release upload "$tag" "$file" --repo "$repo" --clobber
done
gh release edit "$tag" --repo "$repo" --draft=false --latest
