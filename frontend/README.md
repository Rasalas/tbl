# tbl-Oberfläche

Die Desktop-App kombiniert Svelte und Vite mit Wails. Für den Start mit echter Dateiverarbeitung im Projektverzeichnis `make dev` ausführen. Die Go-Bindings unter `wailsjs/` werden von Wails erzeugt.

## Tests

Im Verzeichnis `frontend/` mit Node.js 24 ausführen.

```bash
npm ci
npm test
npm run build
npx playwright install chromium
npm run test:e2e
```

Vitest prüft Zwischenablage und Bearbeitungsverlauf. Playwright startet den Produktionsbuild mit simulierten Wails-Aufrufen aus `e2e/support/mockWails.js`. Die Tests für echte Dateien, Kodierungen und Arbeitsmappen laufen im Projektverzeichnis mit `go test ./...`.

Die App lädt Outfit und IBM Plex Mono aus dem lokalen Build. Bei Schriftupdates die Lizenztexte unter `public/licenses/` mit den jeweiligen Paketen abgleichen.
