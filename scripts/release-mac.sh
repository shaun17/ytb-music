#!/bin/sh
# Builds the macOS app on this Mac, one for Apple silicon and Intel, signed
# with the Developer ID of mygo.json, has Apple notarize its disk image and
# staples the ticket to it. With -upload, it adds the disk image, and the
# files that installed apps update from, to the GitHub release of
# mygo.json's version, a draft made if there is none, beside the Windows and
# Linux apps the release workflow builds.
#
# Notarization goes through notarytool, with the credentials the keychain
# keeps under the profile NOTARY_KEYCHAIN_PROFILE names (xcrun notarytool
# store-credentials).
#
# Updates are signed with the key MYGO_UPDATER_PRIVATE_KEY holds, by default
# the one go tool mygo keygen wrote. Installed apps take no update signed with
# another, so without it nothing is built.
set -eu
cd "$(dirname "$0")/.."
: "${NOTARY_KEYCHAIN_PROFILE:?names the notarytool profile to notarize with}"
key="$HOME/Library/Application Support/mygo/update-keys/mygo-update.key"
if [ -z "${MYGO_UPDATER_PRIVATE_KEY:-}" ]; then
	[ -f "$key" ] || { echo "no key to sign updates with: restore $key" >&2; exit 1; }
	MYGO_UPDATER_PRIVATE_KEY=$(cat "$key")
fi
export MYGO_UPDATER_PRIVATE_KEY
# The build looks for earlier versions through GitHub's API, to make updates
# of only what changed from them, and is soon refused without an account.
export GH_TOKEN="${GH_TOKEN:-$(gh auth token)}"

version=$(python3 -c 'import json; print(json.load(open("mygo.json"))["version"])')
tag="v$version"

go tool mygo build -platform darwin/universal -skip-notarize
unset MYGO_UPDATER_PRIVATE_KEY
out=build/darwin-universal
dmg=$(ls "$out"/*.dmg)
app=$(ls -d "$out"/*.app)
# What installed apps update from: the app's archive, what changed since
# earlier versions where there are any, and the manifest naming them.
manifest=$out/update-darwin-universal.json
set -- "${1:-}" "$out"/*-"$version"-darwin-universal.tar.gz "$manifest"
for delta in "$out"/*-to-"$version"-darwin-universal.delta; do
	[ ! -f "$delta" ] || set -- "$@" "$delta"
done
for file in "$2" "$manifest"; do
	[ -f "$file" ] || { echo "$file was not built" >&2; exit 1; }
done

# Signed with Developer ID, the hardened runtime and a timestamp, as
# notarization asks.
codesign --verify --deep --strict "$app"
codesign --display --verbose=2 "$app" 2>&1 | grep -q "Authority=Developer ID Application" ||
	{ echo "$app is not signed with a Developer ID" >&2; exit 1; }

result=$(xcrun notarytool submit "$dmg" --keychain-profile "$NOTARY_KEYCHAIN_PROFILE" --wait --timeout 1h --output-format json)
echo "$result"
echo "$result" | python3 -c 'import json, sys; sys.exit(json.load(sys.stdin)["status"] != "Accepted")' ||
	{ echo "Apple did not accept $dmg" >&2; exit 1; }
xcrun stapler staple "$dmg"
xcrun stapler validate "$dmg"
spctl --assess --type open --context context:primary-signature --verbose "$dmg"
(cd "$(dirname "$dmg")" && shasum -a 256 "$(basename "$dmg")" > "$(basename "$dmg").sha256")

upload=$1
shift
if [ "$upload" = "-upload" ]; then
	# Named, as gh takes a fork's upstream for its repository.
	repo=$(git remote get-url origin | sed -E 's#^.*github\.com[:/]##; s#\.git$##')
	gh release view "$tag" --repo "$repo" > /dev/null 2>&1 ||
		gh release create "$tag" --repo "$repo" --draft --verify-tag --title "$tag" --notes ""
	gh release upload "$tag" "$dmg" "$dmg.sha256" "$@" --repo "$repo" --clobber
fi
echo "$dmg"
