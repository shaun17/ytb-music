#!/bin/sh
# Builds the macOS app on this Mac, one for Apple silicon and Intel, signed
# with the Developer ID of mygo.json, has Apple notarize its disk image and
# staples the ticket to it. With -upload, it adds the disk image to the
# GitHub release of mygo.json's version, a draft made if there is none,
# beside the Windows and Linux apps the release workflow builds.
#
# Notarization goes through notarytool, with the credentials the keychain
# keeps under the profile NOTARY_KEYCHAIN_PROFILE names (xcrun notarytool
# store-credentials).
set -eu
cd "$(dirname "$0")/.."
: "${NOTARY_KEYCHAIN_PROFILE:?names the notarytool profile to notarize with}"

version=$(python3 -c 'import json; print(json.load(open("mygo.json"))["version"])')
tag="v$version"

go tool mygo build -platform darwin/universal -skip-notarize
dmg=$(ls build/darwin-universal/*.dmg)
app=$(ls -d build/darwin-universal/*.app)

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

if [ "${1:-}" = "-upload" ]; then
	# Named, as gh takes a fork's upstream for its repository.
	repo=$(git remote get-url origin | sed -E 's#^.*github\.com[:/]##; s#\.git$##')
	gh release view "$tag" --repo "$repo" > /dev/null 2>&1 ||
		gh release create "$tag" --repo "$repo" --draft --verify-tag --title "$tag" --notes ""
	gh release upload "$tag" "$dmg" "$dmg.sha256" --repo "$repo" --clobber
fi
echo "$dmg"
