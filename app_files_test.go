package main

import (
	"os"
	"path/filepath"
	"testing"
)

func useTempConfigDir(t *testing.T) {
	t.Helper()
	tempDir := t.TempDir()
	previous := userConfigDirFunc
	userConfigDirFunc = func() (string, error) {
		return tempDir, nil
	}
	t.Cleanup(func() {
		userConfigDirFunc = previous
	})
}

func TestRecentFilesPersistDeduplicateAndTrim(t *testing.T) {
	useTempConfigDir(t)
	app := NewApp()

	dir := t.TempDir()
	for i := 0; i < 12; i++ {
		path := filepath.Join(dir, "file-"+string(rune('a'+i))+".csv")
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if err := app.addRecentFile(path); err != nil {
			t.Fatalf("addRecentFile failed: %v", err)
		}
	}
	if err := app.addRecentFile(filepath.Join(dir, "file-c.csv")); err != nil {
		t.Fatalf("addRecentFile failed: %v", err)
	}

	recents := app.GetRecentFiles()
	if len(recents) != recentFilesLimit {
		t.Fatalf("expected %d recent files, got %d", recentFilesLimit, len(recents))
	}
	if recents[0].Path != normalizeRecentPath(filepath.Join(dir, "file-c.csv")) {
		t.Fatalf("expected most recent file to be file-c.csv, got %s", recents[0].Path)
	}

	secondApp := NewApp()
	reloaded := secondApp.GetRecentFiles()
	if len(reloaded) != recentFilesLimit {
		t.Fatalf("expected persisted recent files, got %d", len(reloaded))
	}
	if reloaded[0].Path != recents[0].Path {
		t.Fatalf("expected persisted order to match, got %s", reloaded[0].Path)
	}
}

func TestOpenFilePathLoadsCurrentFileAndRecentFiles(t *testing.T) {
	useTempConfigDir(t)
	tempDir := t.TempDir()
	path := filepath.Join(tempDir, "data.csv")
	if err := os.WriteFile(path, []byte("name;age\nAda;31\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	app := NewApp()
	openedPath, err := app.OpenFilePath(path)
	if err != nil {
		t.Fatalf("OpenFilePath failed: %v", err)
	}
	if openedPath != normalizeRecentPath(path) {
		t.Fatalf("unexpected opened path: %s", openedPath)
	}

	info := app.GetCurrentFileInfo()
	if !info.Loaded {
		t.Fatalf("expected current file to be loaded")
	}
	if info.Path != normalizeRecentPath(path) {
		t.Fatalf("unexpected current file path: %s", info.Path)
	}

	recents := app.GetRecentFiles()
	if len(recents) != 1 || recents[0].Path != normalizeRecentPath(path) {
		t.Fatalf("expected current file in recents, got %+v", recents)
	}

	inspector := app.GetFileInspectorInfo()
	if inspector.Format != "csv" {
		t.Fatalf("expected csv format, got %+v", inspector)
	}
	if inspector.Delimiter != ";" {
		t.Fatalf("expected delimiter ';', got %+v", inspector)
	}
	if inspector.RowCount != 1 || inspector.ColumnCount != 2 {
		t.Fatalf("unexpected row/column info: %+v", inspector)
	}
}

func TestSaveDataAsPathWritesFileAndUpdatesAppState(t *testing.T) {
	useTempConfigDir(t)
	tempDir := t.TempDir()
	targetPath := filepath.Join(tempDir, "saved.csv")

	app := NewApp()
	savedPath, err := app.saveDataAsPath(targetPath, SaveData{
		Data: [][]string{
			{"name", "age"},
			{"Ada", "31"},
		},
	})
	if err != nil {
		t.Fatalf("saveDataAsPath failed: %v", err)
	}
	if savedPath != normalizeRecentPath(targetPath) {
		t.Fatalf("unexpected saved path: %s", savedPath)
	}

	content, err := os.ReadFile(targetPath)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}
	if string(content) != "name,age\nAda,31\n" {
		t.Fatalf("unexpected saved content: %q", string(content))
	}

	info := app.GetCurrentFileInfo()
	if !info.Loaded || info.Path != normalizeRecentPath(targetPath) {
		t.Fatalf("unexpected current file info: %+v", info)
	}
}

func TestOpenFilePathMarksReadOnlyFiles(t *testing.T) {
	useTempConfigDir(t)
	tempDir := t.TempDir()
	path := filepath.Join(tempDir, "readonly.csv")
	if err := os.WriteFile(path, []byte("name,age\nAda,31\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(path, 0o644)
	})

	app := NewApp()
	if _, err := app.OpenFilePath(path); err != nil {
		t.Fatalf("OpenFilePath failed: %v", err)
	}

	info := app.GetCurrentFileInfo()
	if !info.ReadOnly {
		t.Fatalf("expected read-only file info, got %+v", info)
	}
}
