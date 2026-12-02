#!/bin/bash
# Tests the release tooling: tools/ffmpeg.sh against a natives file of its own, tools/publish-release.sh against a stand-in gh that keeps a release's state in files, tools/publish-chrome-release.sh and tools/assert-latest.sh against one that keeps several releases and which is latest, and the workflows' wiring that keeps a tag whose checks fail from publishing and Chrome tags from the desktop release (yq). CI runs it in its tools job, and so does every release through the checks job.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
failures=0

fail() {
	echo "FAIL: $*" >&2
	failures=$((failures + 1))
}

# ---- tools/ffmpeg.sh ----

sha256() {
	if command -v sha256sum >/dev/null; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi
}

mkdir -p "$work/release"
printf 'avutil' >"$work/release/linux_x64-libavutil.so.61"
printf 'avcodec' >"$work/release/linux_x64-libavcodec.so.63"
avutil_sum=$(sha256 "$work/release/linux_x64-libavutil.so.61")
avcodec_sum=$(sha256 "$work/release/linux_x64-libavcodec.so.63")
# The layout nsgo-media's tools/ffmpeg -natives writes; file:// URLs keep the download offline, with the release's name in the path as in the real ones.
mkdir -p "$work/nsgo-dev/nsgo-media/releases/download"
ln -s "$work/release" "$work/nsgo-dev/nsgo-media/releases/download/ffmpeg-9.0.2-4"
base="file://$work/nsgo-dev/nsgo-media/releases/download/ffmpeg-9.0.2-4"
cat >"$work/natives.yaml" <<EOF
# Written by go run ./tools/ffmpeg -natives
version: 2
libraries:
  macos_arm64:
    - name: libavutil.61.dylib
      url: $base/macos_arm64-libavutil.61.dylib
      sha256: "0000000000000000000000000000000000000000000000000000000000000000"
      licenses: [notices/COPYING.LGPLv2.1]
  windows_arm64: []
  linux_x64:
    - name: libavutil.so.61
      url: $base/linux_x64-libavutil.so.61
      sha256: "$avutil_sum"
      licenses: [notices/COPYING.LGPLv2.1, notices/linux_x64/NOTICE-BUILD.txt]
    - name: libavcodec.so.63
      url: $base/linux_x64-libavcodec.so.63
      sha256: "$avcodec_sum"
      licenses: [notices/COPYING.LGPLv2.1]
linux:
  linux_x64:
    depends:
      deb: [libva2, libva-drm2]
EOF
export NSGO_NATIVES="$work/natives.yaml"

if [ "$("$root/tools/ffmpeg.sh" release)" != ffmpeg-9.0.2-4 ]; then
	fail "ffmpeg.sh release does not print ffmpeg-9.0.2-4"
fi

want=$(printf 'libavutil.so.61\t%s\t%s\nlibavcodec.so.63\t%s\t%s' "$base/linux_x64-libavutil.so.61" "$avutil_sum" "$base/linux_x64-libavcodec.so.63" "$avcodec_sum")
if [ "$("$root/tools/ffmpeg.sh" libraries linux_x64)" != "$want" ]; then
	fail "ffmpeg.sh libraries linux_x64 does not list the two libraries with their URLs and checksums"
fi

for target in windows_arm64 windows_x64; do
	if "$root/tools/ffmpeg.sh" libraries "$target" >/dev/null 2>&1; then
		fail "ffmpeg.sh libraries $target succeeds for a target without libraries"
	fi
done

if ! "$root/tools/ffmpeg.sh" download linux_x64 "$work/ffmpeg" >/dev/null; then
	fail "ffmpeg.sh download linux_x64 fails"
elif [ "$(cat "$work/ffmpeg/libavutil.so.61")" != avutil ] || [ "$(cat "$work/ffmpeg/libavcodec.so.63")" != avcodec ]; then
	fail "ffmpeg.sh download does not save the libraries under their names"
fi

printf 'tampered' >"$work/release/linux_x64-libavcodec.so.63"
if "$root/tools/ffmpeg.sh" download linux_x64 "$work/ffmpeg-tampered" >/dev/null 2>&1; then
	fail "ffmpeg.sh download accepts a library whose checksum does not match"
fi

sed 's|ffmpeg-9.0.2-4/macos_arm64|ffmpeg-9.0.2-5/macos_arm64|' "$work/natives.yaml" >"$work/two-releases.yaml"
if NSGO_NATIVES="$work/two-releases.yaml" "$root/tools/ffmpeg.sh" release >/dev/null 2>&1; then
	fail "ffmpeg.sh release succeeds for a natives file naming two releases"
fi
unset NSGO_NATIVES

# ---- tools/publish-release.sh ----

# A stand-in for gh's release commands: $GH_STATE/release holds "draft" or "published" once the release exists, $GH_STATE/assets/ its files, and $GH_STATE/log every call. GH_FAIL_UPLOAD names a file whose upload fails; as with gh, --clobber has deleted the asset of that name by then.
mkdir -p "$work/bin"
cat >"$work/bin/gh" <<'EOF'
#!/bin/bash
set -euo pipefail
echo "$*" >>"$GH_STATE/log"
[ "$1" = release ] || { echo "unexpected gh $*" >&2; exit 2; }
command=$2
tag=$3
shift 3
case $command in
	view)
		[ -f "$GH_STATE/release" ] || { echo "release not found" >&2; exit 1; }
		[[ " $* " == *" --json isDraft,assets --jq .isDraft, .assets[].name "* ]] || { echo "unexpected gh release view $*" >&2; exit 2; }
		if [ "$(cat "$GH_STATE/release")" = draft ]; then echo true; else echo false; fi
		ls "$GH_STATE/assets"
		;;
	create)
		[ ! -f "$GH_STATE/release" ] || { echo "a release with the same tag name already exists: $tag" >&2; exit 1; }
		[[ " $* " == *" --draft "* ]] || { echo "created without --draft" >&2; exit 2; }
		echo draft >"$GH_STATE/release"
		mkdir -p "$GH_STATE/assets"
		;;
	upload)
		[ -f "$GH_STATE/release" ] || { echo "release not found" >&2; exit 1; }
		file=$1
		name=$(basename "$file")
		if [ -f "$GH_STATE/assets/$name" ]; then
			if [[ " $* " != *" --clobber "* ]]; then
				echo "asset under the same name already exists: [$name]" >&2
				exit 1
			fi
			# gh deletes the existing asset before it uploads the new one.
			rm "$GH_STATE/assets/$name"
		fi
		[ "$name" != "${GH_FAIL_UPLOAD:-}" ] || { echo "upload of $name failed" >&2; exit 1; }
		cp "$file" "$GH_STATE/assets/$name"
		;;
	edit)
		[ -f "$GH_STATE/release" ] || { echo "release not found" >&2; exit 1; }
		[[ " $* " != *" --draft=false "* ]] || echo published >"$GH_STATE/release"
		;;
	*)
		echo "unexpected gh release $command" >&2
		exit 2
		;;
esac
EOF
chmod +x "$work/bin/gh"

mkdir -p "$work/packages"
for file in reel-0.2.0-macos-arm64.dmg reel-0.2.0-linux-x64.deb appcast-linux_x64.xml; do
	printf '%s' "$file" >"$work/packages/$file"
done
printf 'notes' >"$work/notes.md"

publish() {
	PATH="$work/bin:$PATH" GITHUB_REPOSITORY=nsgo-dev/reel-app "$root/tools/publish-release.sh" v0.2.0 "$work/notes.md" "$work/packages" >/dev/null 2>&1
}

new_state() {
	rm -rf "$work/state"
	mkdir -p "$work/state"
	export GH_STATE="$work/state"
}

assets_complete() {
	for file in "$work"/packages/*; do
		cmp -s "$file" "$GH_STATE/assets/$(basename "$file")" || return 1
	done
}

# A first run makes a draft, uploads every file and then publishes it.
new_state
if ! publish; then
	fail "publish-release.sh fails on a tag without a release"
elif [ "$(cat "$GH_STATE/release")" != published ] || ! assets_complete; then
	fail "publish-release.sh does not publish the release with every file"
fi

# A run that failed halfway leaves a draft with some files; running it again reuses the draft, replaces what is there and publishes it.
new_state
if GH_FAIL_UPLOAD=reel-0.2.0-linux-x64.deb publish; then
	fail "publish-release.sh succeeds when an upload fails"
fi
if [ "$(cat "$GH_STATE/release" 2>/dev/null)" != draft ]; then
	fail "publish-release.sh publishes a release whose upload failed"
fi
if ! publish; then
	fail "running publish-release.sh again after a failed upload fails"
elif [ "$(cat "$GH_STATE/release")" != published ] || ! assets_complete; then
	fail "running publish-release.sh again does not publish the draft with every file"
fi
if [ "$(grep -c '^release create' "$GH_STATE/log" || true)" -ne 1 ]; then
	fail "running publish-release.sh again creates the release a second time"
fi

# A run that failed after publishing, as on rebuilding the website, succeeds again on the published release without touching the files it has or marking it latest again. The re-run's build differs from the published one, and an upload over a published file that failed would leave the release without it.
cp -R "$work/packages" "$work/published"
for file in "$work"/packages/*; do
	printf 'rebuilt' >>"$file"
done
: >"$GH_STATE/log"
if ! GH_FAIL_UPLOAD=appcast-linux_x64.xml publish; then
	fail "running publish-release.sh on a published release fails"
elif [ "$(cat "$GH_STATE/release")" != published ]; then
	fail "running publish-release.sh on a published release unpublishes it"
fi
for file in "$work"/published/*; do
	cmp -s "$file" "$GH_STATE/assets/$(basename "$file")" || fail "running publish-release.sh on a published release replaces or loses $(basename "$file")"
done
if grep -q '^release upload\|^release edit' "$GH_STATE/log"; then
	fail "running publish-release.sh on a published release with every file uploads or edits: $(grep '^release upload\|^release edit' "$GH_STATE/log" | tr '\n' ';')"
fi

# A published release that lacks a file gets only that file, without --clobber.
rm -f "$GH_STATE/assets/reel-0.2.0-linux-x64.deb"
: >"$GH_STATE/log"
if ! publish; then
	fail "running publish-release.sh on a published release that lacks a file fails"
elif ! cmp -s "$work/packages/reel-0.2.0-linux-x64.deb" "$GH_STATE/assets/reel-0.2.0-linux-x64.deb"; then
	fail "running publish-release.sh on a published release does not upload the file it lacks"
elif [ "$(grep -c '^release upload' "$GH_STATE/log" || true)" -ne 1 ] || grep -q -- '--clobber\|^release edit' "$GH_STATE/log"; then
	fail "running publish-release.sh on a published release that lacks a file does more than upload it: $(tr '\n' ';' <"$GH_STATE/log")"
fi
rm -rf "$work/published"
for file in reel-0.2.0-macos-arm64.dmg reel-0.2.0-linux-x64.deb appcast-linux_x64.xml; do
	printf '%s' "$file" >"$work/packages/$file"
done

# A failure to look the release up other than its absence is not taken for a missing release.
new_state
cat >"$work/bin/gh-broken" <<'EOF'
#!/bin/bash
echo "$*" >>"$GH_STATE/log"
echo "HTTP 502: Bad Gateway" >&2
exit 1
EOF
chmod +x "$work/bin/gh-broken"
mkdir -p "$work/broken-bin"
cp "$work/bin/gh-broken" "$work/broken-bin/gh"
if PATH="$work/broken-bin:$PATH" GITHUB_REPOSITORY=nsgo-dev/reel-app "$root/tools/publish-release.sh" v0.2.0 "$work/notes.md" "$work/packages" >/dev/null 2>&1; then
	fail "publish-release.sh succeeds when GitHub cannot be reached"
fi
if grep -q '^release create' "$GH_STATE/log"; then
	fail "publish-release.sh creates a release when looking it up failed for another reason"
fi

# ---- tools/publish-chrome-release.sh and tools/assert-latest.sh ----

# A stand-in for gh with several releases, as GitHub keeps them: $GH_STATE/releases/<tag>/ holds a release's files, $GH_STATE/order the tags as created, $GH_STATE/latest the tag of the latest release, and $GH_STATE/log every call. As on GitHub, a release created without --latest=false becomes latest. GH_FAIL_API makes the API call fail.
mkdir -p "$work/chrome-bin"
cat >"$work/chrome-bin/gh" <<'EOF'
#!/bin/bash
set -euo pipefail
echo "$*" >>"$GH_STATE/log"
case "$1 $2" in
"api repos/nsgo-dev/reel-app/releases/latest")
	[ -z "${GH_FAIL_API:-}" ] || { echo "HTTP 502: Bad Gateway" >&2; exit 1; }
	[ -s "$GH_STATE/latest" ] || { echo "HTTP 404: Not Found" >&2; exit 1; }
	[[ " $* " == *" --jq .tag_name "* ]] || { echo "unexpected gh $*" >&2; exit 2; }
	cat "$GH_STATE/latest"
	;;
"release view")
	[ -d "$GH_STATE/releases/$3" ] || { echo "release not found" >&2; exit 1; }
	ls "$GH_STATE/releases/$3"
	;;
"release create")
	tag=$3
	shift 3
	[ ! -d "$GH_STATE/releases/$tag" ] || { echo "a release with the same tag name already exists: $tag" >&2; exit 1; }
	mkdir -p "$GH_STATE/releases/$tag"
	echo "$tag" >>"$GH_STATE/order"
	latest=true
	for arg in "$@"; do
		case $arg in
		--latest=false) latest=false ;;
		--*) ;;
		*) [ ! -f "$arg" ] || cp "$arg" "$GH_STATE/releases/$tag/" ;;
		esac
	done
	[ "$latest" = false ] || echo "$tag" >"$GH_STATE/latest"
	;;
"release upload")
	[ -d "$GH_STATE/releases/$3" ] || { echo "release not found" >&2; exit 1; }
	[ ! -f "$GH_STATE/releases/$3/$(basename "$4")" ] || [[ " $* " == *" --clobber "* ]] || { echo "asset under the same name already exists" >&2; exit 1; }
	cp "$4" "$GH_STATE/releases/$3/"
	;;
"release list")
	tail -r "$GH_STATE/order" 2>/dev/null || tac "$GH_STATE/order"
	;;
"release edit")
	[ -d "$GH_STATE/releases/$3" ] || { echo "release not found" >&2; exit 1; }
	[[ " $* " != *" --latest "* ]] || echo "$3" >"$GH_STATE/latest"
	;;
*)
	echo "unexpected gh $*" >&2
	exit 2
	;;
esac
EOF
chmod +x "$work/chrome-bin/gh"

chrome_state() {
	rm -rf "$work/chrome-state"
	mkdir -p "$work/chrome-state/releases"
	export GH_STATE="$work/chrome-state"
	for tag in "$@"; do
		mkdir -p "$GH_STATE/releases/$tag"
		echo "$tag" >>"$GH_STATE/order"
		echo "$tag" >"$GH_STATE/latest"
	done
}
in_chrome_env() {
	PATH="$work/chrome-bin:$PATH" GITHUB_REPOSITORY=nsgo-dev/reel-app "$@" >/dev/null 2>&1
}
printf 'zip' >"$work/reel-chrome-0.1.0.zip"

# A Chrome release is published with its zip and leaves the desktop release latest, which tools/assert-latest.sh confirms.
chrome_state v0.1.0 v0.1.1
if ! in_chrome_env "$root/tools/publish-chrome-release.sh" chrome-v0.1.0 "$work/notes.md" "$work/reel-chrome-0.1.0.zip"; then
	fail "publish-chrome-release.sh fails on a tag without a release"
elif ! cmp -s "$work/reel-chrome-0.1.0.zip" "$GH_STATE/releases/chrome-v0.1.0/reel-chrome-0.1.0.zip"; then
	fail "publish-chrome-release.sh does not publish the zip"
elif [ "$(cat "$GH_STATE/latest")" != v0.1.1 ]; then
	fail "publish-chrome-release.sh makes the Chrome release latest instead of v0.1.1"
elif ! grep -q -- '--latest=false' "$GH_STATE/log"; then
	fail "publish-chrome-release.sh creates the release without --latest=false"
fi
if ! in_chrome_env "$root/tools/assert-latest.sh"; then
	fail "assert-latest.sh fails while a desktop release is latest"
fi

# Running it again leaves the published release as it is and does not create a second.
: >"$GH_STATE/log"
if ! in_chrome_env "$root/tools/publish-chrome-release.sh" chrome-v0.1.0 "$work/notes.md" "$work/reel-chrome-0.1.0.zip"; then
	fail "running publish-chrome-release.sh again fails"
elif grep -q '^release create\|^release upload\|^release edit' "$GH_STATE/log"; then
	fail "running publish-chrome-release.sh again does more than look the release up: $(tr '\n' ';' <"$GH_STATE/log")"
fi

# A release never goes out without notes: an empty notes file stops it before anything is created.
chrome_state v0.1.1
: >"$work/empty-notes.md"
if in_chrome_env "$root/tools/publish-chrome-release.sh" chrome-v0.1.0 "$work/empty-notes.md" "$work/reel-chrome-0.1.0.zip"; then
	fail "publish-chrome-release.sh publishes with an empty notes file"
elif grep -q '^release create' "$GH_STATE/log" 2>/dev/null; then
	fail "publish-chrome-release.sh creates a release before checking its notes"
fi

# A desktop tag is not taken for a Chrome one.
chrome_state v0.1.1
if in_chrome_env "$root/tools/publish-chrome-release.sh" v0.1.2 "$work/notes.md" "$work/reel-chrome-0.1.0.zip"; then
	fail "publish-chrome-release.sh publishes a desktop tag"
fi

# A Chrome release that took latest is caught: assert-latest.sh fails and gives latest back to the newest desktop release.
chrome_state v0.1.0 v0.1.1 chrome-v0.1.0
if in_chrome_env "$root/tools/assert-latest.sh"; then
	fail "assert-latest.sh passes while a Chrome release is latest"
elif [ "$(cat "$GH_STATE/latest")" != v0.1.1 ]; then
	fail "assert-latest.sh does not mark the newest desktop release, v0.1.1, latest again"
fi

# Neither a failed lookup nor a repository without a desktop release passes.
chrome_state v0.1.1
if GH_FAIL_API=1 in_chrome_env "$root/tools/assert-latest.sh"; then
	fail "assert-latest.sh passes when GitHub cannot be reached"
fi
chrome_state chrome-v0.1.0
if in_chrome_env "$root/tools/assert-latest.sh"; then
	fail "assert-latest.sh passes when there is no desktop release"
fi
unset GH_STATE

# ---- the workflows ----

ci=$root/.github/workflows/ci.yml
release=$root/.github/workflows/release.yml
if [ "$(yq '.on | has("workflow_call")' "$ci")" != true ]; then
	fail "ci.yml cannot be called by the release workflow (no workflow_call)"
fi
if [ "$(yq '.jobs.checks.uses' "$release")" != ./.github/workflows/ci.yml ]; then
	fail "release.yml has no checks job running ci.yml"
fi
if [ "$(yq '.jobs.publish.needs | contains(["checks", "build", "sources"])' "$release")" != true ]; then
	fail "release.yml's publish job does not need checks, build and sources"
fi
if ! grep -q 'tools/publish-release.sh' <<<"$(yq '.jobs.publish.steps[].run' "$release")"; then
	fail "release.yml's publish job does not publish with tools/publish-release.sh"
fi
# Publish merges every artifact of its prefix, so the packages CI's integration job keeps in the same run must not share it.
prefix=$(yq '.jobs.publish.steps[] | select(.uses == "actions/download-artifact*") | .with.pattern' "$release")
while IFS= read -r name; do
	# shellcheck disable=SC2053 # the pattern is a glob on purpose
	if [[ $name == $prefix ]]; then
		fail "release.yml's publish would take CI's artifact $name ($prefix)"
	fi
done < <(yq '.jobs.*.steps[] | select(.uses == "actions/upload-artifact*") | .with.name' "$ci")
# Reel for Chrome releases from its own tags in chrome.yml, never through release.yml's desktop release, and only after the extension job's tests; its release job publishes with publish-chrome-release.sh, then checks the latest release, and only for a tag (a run by hand is a dry run).
chrome=$root/.github/workflows/chrome.yml
if [ "$(yq '.on.push.tags | contains(["chrome-v*"])' "$chrome")" != true ]; then
	fail "chrome.yml does not run for chrome-v* tags"
fi
# shellcheck disable=SC2053 # the pattern is a glob on purpose
for pattern in $(yq '.on.push.tags[]' "$release"); do
	if [[ chrome-v0.1.0 == $pattern ]]; then
		fail "release.yml's tag pattern $pattern takes Chrome tags"
	fi
done
if [ "$(yq '.jobs.release.needs' "$chrome")" != extension ]; then
	fail "chrome.yml's release job does not need the extension job"
fi
publish_step=$(yq '.jobs.release.steps[] | select(has("run")) | select(.run | test("tools/publish-chrome-release.sh")) | .if' "$chrome")
assert_step=$(yq '.jobs.release.steps[] | select(has("run")) | select(.run | test("tools/assert-latest.sh")) | .if' "$chrome")
if [ "$publish_step" != "github.ref_type == 'tag'" ] || [ "$assert_step" != "github.ref_type == 'tag'" ]; then
	fail "chrome.yml's release job does not publish with publish-chrome-release.sh and check with assert-latest.sh for tags only ($publish_step, $assert_step)"
fi
if [ "$(yq '[.jobs.release.steps[] | select(has("run")) | .run] | to_entries | map(select(.value | test("publish-chrome-release|assert-latest"))) | .[0].value | test("publish-chrome-release")' "$chrome")" != true ]; then
	fail "chrome.yml checks the latest release before publishing"
fi
if ! grep -q 'tools/release-notes.sh "Chrome' <<<"$(yq '.jobs.release.steps[].run' "$chrome")"; then
	fail "chrome.yml's release job does not take its notes from CHANGELOG.md's Chrome section"
fi
# Without a shell set, GitHub runs a step with bash -e and no pipefail, so piping release-notes.sh into another command would hide its failure and publish empty notes.
if grep -qE 'tools/release-notes\.sh[^|]*\|' <<<"$(yq '.jobs.release.steps[] | select(has("run")) | select(.shell != "bash") | .run' "$chrome")"; then
	fail "chrome.yml's release job pipes release-notes.sh without pipefail, which hides a missing Chrome section"
fi
if grep -qE 'ffmpeg-[0-9]+\.[0-9]+' <<<"$(yq '.. | select(tag == "!!str")' "$ci" "$release")"; then
	fail "a workflow names an FFmpeg release instead of reading it with tools/ffmpeg.sh"
fi

if [ "$failures" -ne 0 ]; then
	echo "$failures failed" >&2
	exit 1
fi
echo "ok"
