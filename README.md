# tbl - Table Editor

Mit tbl kannst du CSV-, TSV-, TXT-, JSON- und Excel-Dateien auf dem Desktop bearbeiten.

[Aktuelle Version herunterladen](https://github.com/Rasalas/tbl/releases/latest) für macOS ab 13 auf Apple Silicon und Windows ab 10 auf x64. Für Windows gibt es einen Installer und eine portable Ausgabe.

Hinweise zu den verwendeten [Bibliotheken und Schriftarten](frontend/public/licenses) liegen dem Programm bei.

## Unterstützte Dateitypen

- `.csv` (Delimiter-Erkennung: `,`, `;`, `\t`)
- `.tsv`
- `.txt` (Delimiter-Erkennung)
- `.json` (Array aus Objekten, Array aus Arrays, `{columns,rows}`)
- `.xlsx`

## Features

- Datei öffnen direkt aus der App
- Save As / Speichern unter
- Recent Files / zuletzt geöffnete Dateien
- Datei-Öffnen per Drag-and-Drop auf das Fenster
- Zeilenweise Bearbeitung im Grid
- Zellbereichsauswahl sowie Copy/Paste mit System-Clipboard
- Kombinierbare Spaltenfilter mit Text-, Leer- und Zahlenvergleichen
- CSV/TXT-Importvorschau mit Delimiter- und Encoding-Auswahl
- Erkennung externer Dateiänderungen mit Konfliktdialog vor dem Überschreiben
- Fortschrittsanzeige und Abbrechen für vollständiges Nachladen vor großen Operationen
- Automatischer Nur-Lese-Modus für nicht schreibbare Dateien
- Kompakter Datei-Inspector mit Pfad, Format, Delimiter, Encoding, Sheet, Größe und Tabellenmaßen
- Persistente Preferences für Import-Defaults, letztes Verzeichnis, Fenstergröße und Inspector-Sichtbarkeit
- Spalten-UX mit Rename, Resize, Freeze links, Ausblenden und Wiedereinblenden
- App-Version im Statusbereich und optionaler Updatecheck über GitHub Releases
- Lokale Diagnose-Logs, Fehlerbericht-Export und direkter Zugriff auf den Log-Ordner
- Zeilen hinzufügen/löschen
- Lazy page loading im Renderer für große Dateien
- Robustes Speichern via temporärer Datei + Replace
- CSV, TSV und TXT behalten Trennzeichen, Zeichenkodierung und LF- oder CRLF-Zeilenenden
- JSON speichert ursprüngliche Typen weiter (z.B. Zahlen, Booleans, Objekte)
- XLSX-Speichern erhält weitere Sheets im Workbook
- XLSX-Dateien zeigen alle Sheets und erlauben Sheet-Wechsel im UI

## Verhalten beim Speichern

- „Speichern unter“ legt auch von einer schreibgeschützten Datei eine bearbeitbare Kopie an. Bei XLSX enthält die Kopie die ganze Arbeitsmappe.
- Wenn ein Zeichen in der gewählten Kodierung nicht darstellbar ist, bleibt die Originaldatei unverändert. UTF-8, UTF-8 mit BOM, Windows-1252 und ISO-8859-1 stehen beim Import zur Wahl.
- Bei JSON-Objekten müssen die Spaltennamen eindeutig sein. Reine JSON-Arrays besitzen keine gespeicherten Spaltennamen. Die angezeigten Namen werden automatisch erzeugt.
- Bei XLSX bleiben unveränderte Zellen einschließlich Formeln erhalten. Das Bearbeiten einer Formelzelle ersetzt die Formel durch den eingegebenen Wert. Müsste eine Sortierung eine Formel verschieben, bricht das Speichern ab. In diesem Fall die Sortierung rückgängig machen. Bei komplexen Arbeitsmappen mit Diagrammen, Verknüpfungen oder Zellverbünden sollten Strukturänderungen an einer Kopie geprüft werden.
- Die Oberfläche lädt große Tabellen seitenweise. Das Backend hält die Tabelle im Speicher. Für Sortieren, Filtern und Speichern lädt auch die Oberfläche alle Zeilen.

## Datei öffnen

Dateien lassen sich im Fenster über „Datei öffnen“, per Drag-and-drop oder über „Zuletzt geöffnet“ laden. Alternativ kann beim Start ein Dateipfad übergeben werden.

```bash
make build
# macOS
./build/bin/tbl.app/Contents/MacOS/tbl /absoluter/pfad/datei.csv
# Windows
./build/bin/tbl.exe C:/Tabellen/datei.csv
```

## Make-Shortcuts

```bash
# Größte Beispieldatei in doc/res/mock im Dev-Modus öffnen
make dev

# Optional für make dev-Fallback (wenn keine Datei existiert)
make dev DEV_FALLBACK_SIZE_MB=100 PROFILE=de

# Konkrete Datei öffnen
make dev-file TBL_FILE=doc/res/mock/mock-1000.csv

# Datei mit exakter Zeilenanzahl erzeugen
make generate-count COUNT=200000 PROFILE=de

# Datei in gewünschter Größe erzeugen (MB)
make generate-size SIZE_MB=50 PROFILE=de

# Count-Datei erzeugen und direkt öffnen
make dev-count COUNT=200000 PROFILE=de

# Datei erzeugen und direkt öffnen
make dev-size SIZE_MB=50 PROFILE=de
```

Der Generator läuft jetzt als ein Go-CLI mit Subcommands:

- `go run ./cmd/mockgen count ...` (count-basiert)
- `go run ./cmd/mockgen size ...` (größenbasiert)
- Datenerzeugung basiert auf [`gofakeit`](https://github.com/brianvoe/gofakeit)
- Profile: `de` (deutsche Datensätze mit Umlauten in den Tabellenfeldern) oder `faker`/`en`

## Entwicklung

### Voraussetzungen

- Go ab 1.26 mit automatischer Toolchain-Wahl oder direkt Go 1.27.5
- Node.js 24 für CI und lokale Entwicklung
- Wails CLI `v2.17.1`

```bash
go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1
```

### Setup

```bash
cd frontend
npm ci
cd ..
```

### Dev-Start mit Datei

```bash
TBL_FILE=/absolute/path/to/file.csv wails dev
```

## Tests und CI

Die Go-Tests funktionieren direkt nach dem Klonen. Sie verwenden ein temporäres Profil und verändern keine persönlichen Einstellungen oder zuletzt geöffneten Dateien.

```bash
go vet ./...
go test ./...
go test -race ./...

cd frontend
npm ci
npm test
npm run build
npx playwright install chromium
npm run test:e2e
```

[CI](.github/workflows/ci.yml) führt diese Prüfungen bei Branch-Pushes und Pull Requests aus und baut die macOS-App. Die Chromium-Tests verwenden simulierte Wails-Aufrufe. Die Tests für echte Dateien und deren Formate laufen in Go.

## Release

Ein manueller Lauf von [Release](.github/workflows/release.yml) unter **Actions → Release → Run workflow** baut beide Plattformen ohne Veröffentlichung. Ein Tag-Push wie `vX.Y.Z` veröffentlicht nach bestandenen Prüfungen ein GitHub-Release, wenn der macOS-Job die Notarisierung bestätigt hat. Ohne Apple-Secrets bleiben die Pakete als Actions-Artefakte für die lokale Signierung verfügbar. Tags mit einem Zusatz wie `-rc.1` ergeben eine Vorabversion. Die numerische Version steht auch im App-Bundle, im Windows-Programm und im Installer.

- `tbl-vX.Y.Z-macos-arm64.zip` für Apple Silicon ab macOS 13. ZIP entpacken und `tbl.app` nach „Programme“ verschieben. Ohne Apple-Zugangsdaten ist die App nur lokal signiert. Für die Verteilung mit Developer ID siehe [Signierung und Notarisierung](docs/signing-secrets.md).
- `tbl-vX.Y.Z-windows-amd64-installer.exe` für Windows 10 oder neuer auf x64. Der Windows-Runner prüft Installation, Programmdatei und Deinstallation samt Erhalt einer fremden Datei.
- `tbl-vX.Y.Z-windows-amd64-portable.exe` für den Start ohne Installation. Siehe [Windows-Tests auf dem Mac](docs/windows-testing-from-macos.md).
- `SHA256SUMS` mit den Prüfsummen der drei Dateien wird beim Veröffentlichen erstellt.

### Verteilung und Updates

GitHub-Releases übernehmen die Sichtbarkeit des Repositorys. In einem privaten Repository können nur berechtigte Personen die Dateien herunterladen. Die App enthält keine GitHub-Zugangsdaten.

Bei öffentlichen Repositorys prüft der Release-Build beim Start die letzte stabile GitHub-Version. Private und lokale Builds überspringen diese Anfrage standardmäßig. Für eine gesonderte öffentliche Quelle die Actions-Variable `TBL_UPDATE_REPOSITORY` auf `Eigentümer/Repository` setzen. Die Variable bestimmt nur die Quelle der Versionsprüfung. Die Releases müssen dort separat bereitgestellt werden. Die App zeigt verfügbare Updates an und öffnet die Release-Hinweise. Sie installiert keine Updates selbst.

## Diagnose & Datenschutz

Die Schriftarten sind im Programm enthalten. Zum Anzeigen einer Tabelle ist keine Verbindung zu Google Fonts erforderlich.

- Unerwartete Frontend- und Backend-Fehler werden lokal in eine Log-Datei geschrieben.
- Die App bietet in den Einstellungen einen Button zum Öffnen des Log-Ordners sowie zum Kopieren eines Diagnoseberichts.
- Aktuell gibt es kein externes Crash-Reporting und keine automatische Übertragung von Fehlerdaten.
- Ein späteres externes Reporting darf nur als explizites Opt-in ergänzt werden.

Standardpfade:

- macOS: `~/Library/Logs/tbl/app.log`
- Windows: `%AppData%/tbl/logs/app.log`
- Linux: `$XDG_STATE_HOME/tbl/app.log` oder `~/.local/state/tbl/app.log`
