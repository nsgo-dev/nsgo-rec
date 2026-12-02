#!/bin/bash
# Checks that the repository's latest release is a desktop release (v<version>), whose appcasts installed copies of the desktop app read to update themselves. When it is not, as after a Reel for Chrome release was marked latest by mistake, it marks the newest published desktop release latest again and fails, so the run that caused it shows red. GITHUB_REPOSITORY names the repository.
set -euo pipefail

repo=${GITHUB_REPOSITORY:?GITHUB_REPOSITORY names the repository}
latest=$(gh api "repos/$repo/releases/latest" --jq .tag_name)
if [[ $latest =~ ^v[0-9] ]]; then
	echo "The latest release is $latest"
	exit 0
fi

echo "The latest release is $latest, not a desktop release (v*)" >&2
desktop=$(gh release list --repo "$repo" --exclude-drafts --exclude-pre-releases --limit 100 --json tagName --jq '.[].tagName' | grep -m1 '^v[0-9]' || true)
if [ -z "$desktop" ]; then
	echo "There is no published desktop release to mark latest" >&2
	exit 1
fi
gh release edit "$desktop" --repo "$repo" --latest
echo "Marked $desktop latest again" >&2
exit 1
