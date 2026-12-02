#!/bin/bash
# Prints the section of CHANGELOG.md for version, such as 0.1.0, without its heading: the release's notes. The section's heading is "## <version>", optionally followed by " - <date>". Fails when the section is missing or empty, so a release never goes out without notes.
set -euo pipefail

version=${1:?usage: tools/release-notes.sh <version>}
root=$(cd "$(dirname "$0")/.." && pwd)
notes=$(awk -v heading="## $version" '
	$0 == heading || index($0, heading " ") == 1 { found = 1; next }
	found && /^## / { exit }
	found { print }
' "$root/CHANGELOG.md" | sed -e '/./,$!d')
if ! grep -q '[^[:space:]]' <<<"$notes"; then
	echo "CHANGELOG.md has no notes for $version under \"## $version\"" >&2
	exit 1
fi
printf '%s\n' "$notes"
