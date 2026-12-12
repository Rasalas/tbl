# Windows-Testen Von macOS

Diese Notiz ist fuer lokale Windows-Tests von `tbl`, wenn du hauptsaechlich auf macOS arbeitest.

## Kurzempfehlung

- Apple-Silicon-Mac:
  - fuer schnelle lokale Smoke-Tests: `Parallels Desktop` mit `Windows 11 on Arm`
  - fuer guenstige Gelegenheitsnutzung: `UTM`
  - fuer den finalen Installer-Test: zusaetzlich einmal auf einem echten Windows-Rechner pruefen
- Intel-Mac:
  - wenn du wirklich native Windows-Hardware-nahe Tests willst: `Boot Camp`
  - fuer bequemes Testen ohne Reboot: `Parallels Desktop`

## Welche Option ist fuer dich am besten?

### 1. Beste Alltagsloesung auf Apple Silicon

`Parallels Desktop` ist die praktikabelste Loesung fuer lokale Tests auf M1/M2/M3/M4-Macs:

- Windows 11 laesst sich direkt aus Parallels heraus installieren
- kein Reboot noetig
- gut fuer Tests der portablen Ausgabe, UI-Checks und Datei-Workflows
- schnell genug fuer regelmaessige Release-Kontrollen

Einschraenkung:
- auf Apple Silicon laeuft `Windows 11 on Arm`, nicht klassisches x86-Windows
- viele Windows-Apps laufen, aber es ist nicht 100 Prozent identisch zu einem normalen Intel/AMD-Windows-PC

Fuer `tbl` ist das trotzdem sehr brauchbar, weil dein Produkt kein Treiber-, Kernel- oder Low-Level-Tool ist.

### 2. Beste kostenfreie Loesung auf Apple Silicon

`UTM` ist gut, wenn du nur gelegentlich testen willst und keine zusaetzliche kommerzielle Software kaufen moechtest:

- kostenlos bzw. Open Source
- Windows 11 on Arm laesst sich installieren
- gut fuer einfache App-Starts und grobe Smoke-Tests

Nachteile:
- langsamer und rauer als Parallels
- mehr Handarbeit
- fuer haeufige Release-Checks weniger angenehm

### 3. Beste native Loesung auf Intel-Macs

`Boot Camp` ist nur fuer Intel-Macs relevant:

- echtes natives Windows
- keine Virtualisierungsabstraktion
- gut fuer den realistischsten Installer- und Laufzeittest auf Intel-Hardware

Nachteile:
- Reboot fuer jeden Wechsel
- deutlich unpraktischer fuer haeufige Kurztests

### 4. Beste Release-Sicherheit

Auch wenn lokale Tests auf dem Mac gut funktionieren, ist fuer den letzten Check am besten:

- einmal auf einem echten Windows-Rechner testen
- oder einen kleinen dedizierten Windows-Testrechner behalten

Der Grund:
- echter Windows-Installer
- echte Dateiverknuepfungen, Explorer-Verhalten, Startmenue, Deinstallation
- keine Arm-/Virtualisierungs-Sonderfaelle

## Konkrete Empfehlung fuer dieses Projekt

Fuer `tbl` wuerde ich es so machen:

1. Lokal auf dem Mac mit Parallels testen
2. Vor Releases kurz den echten Windows-Installer pruefen
3. Fuer jeden offiziellen Release einmal auf echter Windows-Hardware installieren und deinstallieren

Wenn du keine zusaetzliche Software kaufen willst:

1. zuerst UTM nutzen
2. spaeter entweder Parallels kaufen oder einen kleinen Windows-Testrechner verwenden

## Sinnvolle Minimal-Checks unter Windows

Unter Windows on Arm die portable `tbl-vX.Y.Z-windows-amd64-portable.exe` in der x64-Emulation testen. Der AMD64-Installer prüft die native Architektur und lehnt ARM ab.

Auf einem x64-Windows-Rechner oder einer x64-VM die folgenden Schritte prüfen.

1. `tbl-vX.Y.Z-windows-amd64-installer.exe` starten
2. App nach Installation oeffnen
3. CSV oder XLSX laden
4. Zellen editieren und speichern
5. `Save As` testen
6. App schliessen und neu oeffnen
7. Eine eigene Testdatei im Installationsordner ablegen und nach der Deinstallation prüfen, dass nur die Programmdateien entfernt wurden

## Offizielle Referenzen

- Apple Boot Camp: nur fuer Intel-Macs
- Parallels Apple Silicon: Windows 11 on Arm
- Parallels Intel: Windows 11 VM auf Intel-Macs
- UTM Windows-Guide

Links:

- Apple: https://support.apple.com/en-us/HT201258
- Parallels Apple Silicon: https://kb.parallels.com/125375
- Parallels Intel: https://kb.parallels.com/4729
- Parallels Einschränkungen auf Apple Silicon: https://kb.parallels.com/129497
- UTM: https://docs.getutm.app/guides/windows/
