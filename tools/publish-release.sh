#!/bin/bash
# Publishes the GitHub release of tag with every file in dir: a draft until every file is there, so installed copies never read a latest release without its appcasts, then marked latest. GITHUB_REPOSITORY names the repository.
#
# Running it again finishes what a failed run left. A draft the tag already has is reused with its notes: every file is uploaded again over the one of its name, then the draft is published and marked latest. A release that is already published keeps the files it has, since gh's --clobber deletes an asset before uploading its replacement and installed copies would meet a missing appcast in between; only files it lacks are uploaded, and it is not marked latest again, which would take latest from a newer release. Any other failure to look the release up stops it rather than creating a second.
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

errors=$(mktemp)
trap 'rm -f "$errors"' EXIT
# The first line is whether the release is a draft, the rest the names of its assets.
if release=$(gh release view "$tag" --repo "$repo" --json isDraft,assets --jq '.isDraft, .assets[].name' 2>"$errors"); then
	echo "Reusing the release of $tag"
elif grep -q "release not found" "$errors"; then
	gh release create "$tag" --repo "$repo" --draft --verify-tag --title "Reel ${tag#v}" --notes-file "$notes" --generate-notes
	release=true
else
	cat "$errors" >&2
	echo "Could not look up the release of $tag" >&2
	exit 1
fi
draft=${release%%$'\n'*}
assets=${release#"$draft"}

if [ "$draft" = true ]; then
	for file in "${files[@]}"; do
		gh release upload "$tag" "$file" --repo "$repo" --clobber
	done
	gh release edit "$tag" --repo "$repo" --draft=false --latest
	exit 0
fi

echo "The release of $tag is already published; uploading only the files it lacks"
for file in "${files[@]}"; do
	if ! grep -Fxq "$(basename "$file")" <<<"$assets"; then
		gh release upload "$tag" "$file" --repo "$repo"
	fi
done
