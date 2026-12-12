package main

import (
	"io"
	"log"
	"strings"
	"testing"
)

func TestBuildDiagnosticsReportIncludesContext(t *testing.T) {
	app := &App{
		filename:      "/tmp/sample.csv",
		currentFormat: FormatCSV,
		diagnostics: &DiagnosticsManager{
			logPath: "/tmp/tbl/app.log",
			logger:  log.New(io.Discard, "", 0),
		},
	}

	report := app.BuildDiagnosticsReport()

	if !strings.Contains(report, "tbl Diagnosebericht") {
		t.Fatalf("expected report header, got %q", report)
	}
	if !strings.Contains(report, "/tmp/sample.csv") {
		t.Fatalf("expected report to include file path, got %q", report)
	}
	if !strings.Contains(report, "/tmp/tbl/app.log") {
		t.Fatalf("expected report to include log path, got %q", report)
	}
	if !strings.Contains(report, "Fehlerprotokolle bleiben lokal") {
		t.Fatalf("expected privacy notice, got %q", report)
	}
}
