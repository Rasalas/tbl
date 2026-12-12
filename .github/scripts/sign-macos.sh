#!/bin/bash
set -euo pipefail

app=build/bin/tbl.app
if [[ -z "${APPLE_CERT_P12_BASE64}${APPLE_CERT_PASSWORD}${APPLE_DEVELOPER_IDENTITY}${APPLE_NOTARY_APPLE_ID}${APPLE_NOTARY_APP_PASSWORD}${APPLE_TEAM_ID}" ]]; then
  echo "No Apple signing credentials configured. Packaging without Developer ID."
  exit 0
fi
: "${APPLE_CERT_P12_BASE64:?Missing certificate}" "${APPLE_CERT_PASSWORD:?Missing certificate password}" "${APPLE_DEVELOPER_IDENTITY:?Missing signing identity}"

keychain="$RUNNER_TEMP/tbl-signing.keychain-db"
cert="$RUNNER_TEMP/tbl-signing-cert.p12"
password="$(openssl rand -base64 24)"
login="$(security login-keychain | sed -E 's/^[[:space:]]*"([^"]+)"$/\1/')"
cleanup() {
  rm -f "$cert"
  security list-keychains -d user -s "$login"
  security delete-keychain "$keychain" || true
}
trap cleanup EXIT
umask 077
printf '%s' "$APPLE_CERT_P12_BASE64" | base64 -D > "$cert"
security create-keychain -p "$password" "$keychain"
security set-keychain-settings -lut 21600 "$keychain"
security unlock-keychain -p "$password" "$keychain"
security import "$cert" -k "$keychain" -P "$APPLE_CERT_PASSWORD" -T /usr/bin/codesign -T /usr/bin/security
rm -f "$cert"
security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$password" "$keychain"
security list-keychains -d user -s "$keychain" "$login"

codesign --force --deep --options runtime --timestamp --sign "$APPLE_DEVELOPER_IDENTITY" "$app"
codesign --verify --deep --strict "$app"
if [[ -z "${APPLE_NOTARY_APPLE_ID}${APPLE_NOTARY_APP_PASSWORD}${APPLE_TEAM_ID}" ]]; then
  echo "No notarization credentials configured. Packaging the signed app."
  exit 0
fi
: "${APPLE_NOTARY_APPLE_ID:?Missing Apple ID}" "${APPLE_NOTARY_APP_PASSWORD:?Missing app password}" "${APPLE_TEAM_ID:?Missing team ID}"
ditto -c -k --keepParent "$app" "$RUNNER_TEMP/tbl-macos.zip"
xcrun notarytool submit "$RUNNER_TEMP/tbl-macos.zip" \
  --apple-id "$APPLE_NOTARY_APPLE_ID" --password "$APPLE_NOTARY_APP_PASSWORD" \
  --team-id "$APPLE_TEAM_ID" --wait
xcrun stapler staple "$app"
xcrun stapler validate "$app"
spctl -a -t exec -vv "$app"
echo "notarized=true" >> "$GITHUB_OUTPUT"
