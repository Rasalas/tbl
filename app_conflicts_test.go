package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestGetFileConflictStateDetectsExternalChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.csv")
	if err := os.WriteFile(path, []byte("name,age\nAda,31\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	app := NewApp()
	if err := app.loadCSV(path); err != nil {
		t.Fatalf("loadCSV failed: %v", err)
	}

	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(path, []byte("name,age\nAda,32\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	conflict := app.GetFileConflictState()
	if !conflict.Changed {
		t.Fatalf("expected external change to be detected")
	}
}

func TestSaveCSVDataReturnsConflictAfterExternalChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data.csv")
	if err := os.WriteFile(path, []byte("name,age\nAda,31\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	app := NewApp()
	if err := app.loadCSV(path); err != nil {
		t.Fatalf("loadCSV failed: %v", err)
	}

	time.Sleep(10 * time.Millisecond)
	if err := os.WriteFile(path, []byte("name,age\nGrace,42\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := app.SaveCSVData(SaveData{
		Data: [][]string{
			{"name", "age"},
			{"Ada", "32"},
		},
	})
	if !errors.Is(err, errExternalFileConflict) {
		t.Fatalf("expected external conflict error, got %v", err)
	}
}
