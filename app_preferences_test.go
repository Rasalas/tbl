package main

import "testing"

func TestPreferencesPersistAcrossInstances(t *testing.T) {
	useTempConfigDir(t)

	app := NewApp()
	err := app.SavePreferences(AppPreferences{
		PreferredDelimiter: ";",
		PreferredEncoding:  "windows-1252",
		LastOpenDirectory:  "/tmp/data",
		WindowWidth:        1440,
		WindowHeight:       900,
		ShowFileInspector:  false,
	})
	if err != nil {
		t.Fatalf("SavePreferences failed: %v", err)
	}

	other := NewApp()
	prefs := other.GetPreferences()
	if prefs.PreferredDelimiter != ";" || prefs.PreferredEncoding != "windows-1252" {
		t.Fatalf("unexpected import defaults: %+v", prefs)
	}
	if prefs.LastOpenDirectory != "/tmp/data" {
		t.Fatalf("unexpected last directory: %+v", prefs)
	}
	if prefs.WindowWidth != 1440 || prefs.WindowHeight != 900 {
		t.Fatalf("unexpected window size: %+v", prefs)
	}
	if prefs.ShowFileInspector {
		t.Fatalf("expected inspector visibility to persist, got %+v", prefs)
	}
}

func TestPreferencesDefaultsAreApplied(t *testing.T) {
	useTempConfigDir(t)

	app := NewApp()
	prefs := app.GetPreferences()
	if prefs.PreferredDelimiter != "auto" {
		t.Fatalf("expected auto delimiter by default, got %+v", prefs)
	}
	if prefs.PreferredEncoding != "utf-8" {
		t.Fatalf("expected utf-8 encoding by default, got %+v", prefs)
	}
	if !prefs.ShowFileInspector {
		t.Fatalf("expected inspector visible by default, got %+v", prefs)
	}
}
