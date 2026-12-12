# Apple Signing And Notarization Setup

Diese Checkliste beschreibt nur den GitHub-Setup-Teil fuer signierte macOS-Releases. Der Release-Workflow erzeugt auch ohne diese Secrets Testpakete. Automatisch veröffentlicht er nur nach erfolgreicher Notarisierung.

## Ziel

Wenn alle unten genannten Secrets in GitHub gesetzt sind, signiert und notarisiert der Release-Workflow die macOS-App automatisch. Wenn sie fehlen, baut derselbe Workflow weiter unsigned.

## Voraussetzungen

- Apple Developer Account
- Developer ID Application Zertifikat
- Zugriff auf den privaten Schluessel im macOS-Schluesselbund
- App-specific password fuer die Apple ID

## 1. Developer ID Zertifikat erzeugen

Im Apple Developer Portal ein `Developer ID Application` Zertifikat anlegen und auf dem Mac importieren, auf dem der private Schluessel verfuegbar ist.

Wichtig:
- Nicht `Apple Development`
- Nicht `Mac App Distribution`
- Fuer direkte Distribution ausserhalb des App Store braucht ihr `Developer ID Application`

## 2. Team-ID notieren

Die `Team ID` findet ihr im Apple Developer Account. Sie wird spaeter als GitHub Secret benoetigt.

## 3. App-specific password erzeugen

Unter [account.apple.com](https://account.apple.com/) ein `app-specific password` fuer die Notarisierung erzeugen.

## 4. Zertifikat als `.p12` exportieren

Auf dem Mac im Schluesselbund:
- Zertifikat `Developer ID Application: ...`
- zusammen mit dem privaten Schluessel exportieren
- als `.p12` speichern
- ein Export-Passwort vergeben

Dann die Datei base64-kodieren:

```bash
base64 -i developer-id.p12 | pbcopy
```

Der Inhalt der Zwischenablage ist spaeter `APPLE_CERT_P12_BASE64`.

## 5. GitHub Secrets setzen

Im Repository unter `Settings -> Secrets and variables -> Actions -> New repository secret` diese Secrets anlegen:

- `APPLE_DEVELOPER_IDENTITY`
  - Beispiel: `Developer ID Application: Max Mustermann (ABCDE12345)`
- `APPLE_CERT_P12_BASE64`
  - base64-Inhalt der exportierten `.p12`
- `APPLE_CERT_PASSWORD`
  - Passwort der `.p12`
- `APPLE_NOTARY_APPLE_ID`
  - Apple-ID-E-Mail
- `APPLE_NOTARY_APP_PASSWORD`
  - app-specific password
- `APPLE_TEAM_ID`
  - Apple Team ID

## 6. Bedeutung der Secrets

- `APPLE_DEVELOPER_IDENTITY`
  - wird fuer `codesign` verwendet
- `APPLE_CERT_P12_BASE64`
  - importiert das Zertifikat im GitHub-macOS-Runner
- `APPLE_CERT_PASSWORD`
  - entsperrt die `.p12`
- `APPLE_NOTARY_APPLE_ID`
  - Login fuer `notarytool`
- `APPLE_NOTARY_APP_PASSWORD`
  - App-Passwort fuer `notarytool`
- `APPLE_TEAM_ID`
  - ordnet die Notarisierung dem richtigen Team zu

## 7. Erwartetes Verhalten im Workflow

Ohne Secrets:
- macOS-Release wird gebaut
- keine Signierung
- keine Notarisierung

Mit allen Secrets:
- Zertifikat wird in einen temporaeren Keychain importiert
- `.app` wird signiert
- ZIP wird notarisiert
- notarisiertes `.app` wird gestapelt und als Release-Artefakt veroeffentlicht

## 8. Lokaler Vorabtest

Vor dem ersten produktiven Release empfiehlt sich ein lokaler Test:

```bash
codesign --force --deep --options runtime --sign "Developer ID Application: DEIN NAME (TEAMID)" build/bin/tbl.app
ditto -c -k --keepParent build/bin/tbl.app build/bin/tbl-macos.zip
xcrun notarytool submit build/bin/tbl-macos.zip \
  --apple-id "DEINE_APPLE_ID" \
  --password "APP_SPECIFIC_PASSWORD" \
  --team-id "DEINE_TEAM_ID" \
  --wait
xcrun stapler staple build/bin/tbl.app
spctl -a -t exec -vv build/bin/tbl.app
```

Alternativ mit einem vorhandenen Schlüsselbundprofil die ZIP an Apple senden und das Ticket prüfen.

```bash
xcrun notarytool submit build/bin/tbl-macos.zip --keychain-profile "$NOTARY_PROFILE" --wait
xcrun stapler staple build/bin/tbl.app
xcrun stapler validate build/bin/tbl.app
codesign --verify --deep --strict build/bin/tbl.app
spctl -a -t exec -vv build/bin/tbl.app
```

Für die manuelle Veröffentlichung nach einem erfolgreichen Tag-Build das signierte App-Bundle mit dem angehefteten Ticket neu verpacken. Die ursprüngliche ZIP enthält noch kein Ticket. Für alle drei finalen Pakete SHA-256-Prüfsummen erzeugen und die Pakete zusammen mit den Prüfsummen am geprüften Tag veröffentlichen.

## 9. Test in GitHub

Unter **Actions → Release → Run workflow** den gewünschten Branch auswählen. Der manuelle Lauf veröffentlicht kein Release. Im macOS-Job das Ergebnis von „Sign and notarize macOS app if configured“ prüfen und die ZIP aus den Artefakten herunterladen.

## 10. Fehlersuche

- Ohne Apple-Secrets erzeugt Wails eine lokal signierte App ohne Developer ID.
- Für eine Developer-ID-Signatur müssen Zertifikat, Passwort und Identität vollständig hinterlegt sein. Ein unvollständiger Satz stoppt den Build.
- Ohne Notarisierungsdaten endet der Schritt nach der Signaturprüfung. Sobald eine Notarisierungsangabe vorhanden ist, sind alle drei Angaben erforderlich.
- Scheitert der Zertifikatsimport, den privaten Schlüssel im P12-Export und das Exportpasswort prüfen.
- Bei abgelehnter Notarisierung Apple-ID, App-Passwort und Team-ID prüfen.
