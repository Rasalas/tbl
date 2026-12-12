package main

import (
	"path/filepath"
	"reflect"
	"testing"

	"github.com/xuri/excelize/v2"
)

func createWorkbookWithSheets(t *testing.T, path string) {
	t.Helper()

	f := excelize.NewFile()
	defer f.Close()

	if err := f.SetCellStr("Sheet1", "A1", "name"); err != nil {
		t.Fatal(err)
	}
	if err := f.SetCellStr("Sheet1", "A2", "Ada"); err != nil {
		t.Fatal(err)
	}

	sheetIdx, err := f.NewSheet("Notes")
	if err != nil {
		t.Fatal(err)
	}
	f.SetActiveSheet(sheetIdx)
	if err := f.SetCellStr("Notes", "A1", "note"); err != nil {
		t.Fatal(err)
	}
	if err := f.SetCellStr("Notes", "A2", "hello"); err != nil {
		t.Fatal(err)
	}

	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
}

func TestReadXLSXFileReturnsSheetNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "multi.xlsx")
	createWorkbookWithSheets(t, path)

	doc, err := readXLSXFile(path)
	if err != nil {
		t.Fatalf("readXLSXFile failed: %v", err)
	}

	if !reflect.DeepEqual(doc.Sheets, []string{"Sheet1", "Notes"}) {
		t.Fatalf("unexpected sheet list: %v", doc.Sheets)
	}
	if doc.Sheet != "Sheet1" {
		t.Fatalf("expected first active sheet to be Sheet1, got %s", doc.Sheet)
	}
}

func TestLoadSheetSwitchesActiveSheet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "multi.xlsx")
	createWorkbookWithSheets(t, path)

	app := NewApp()
	if err := app.loadCSV(path); err != nil {
		t.Fatalf("loadCSV failed: %v", err)
	}

	info := app.GetSheetInfo()
	if !info.Enabled {
		t.Fatalf("expected sheet info to be enabled")
	}
	if !reflect.DeepEqual(info.Sheets, []string{"Sheet1", "Notes"}) {
		t.Fatalf("unexpected sheets: %v", info.Sheets)
	}

	if err := app.LoadSheet("Notes"); err != nil {
		t.Fatalf("LoadSheet failed: %v", err)
	}

	info = app.GetSheetInfo()
	if info.Current != "Notes" {
		t.Fatalf("expected active sheet to be Notes, got %s", info.Current)
	}
	if len(app.tableData) < 2 || app.tableData[1][0] != "hello" {
		t.Fatalf("unexpected loaded sheet data: %v", app.tableData)
	}
}

func TestSaveCSVDataUpdatesOnlySelectedSheet(t *testing.T) {
	path := filepath.Join(t.TempDir(), "multi.xlsx")
	createWorkbookWithSheets(t, path)

	app := NewApp()
	if err := app.loadCSV(path); err != nil {
		t.Fatalf("loadCSV failed: %v", err)
	}
	if err := app.LoadSheet("Notes"); err != nil {
		t.Fatalf("LoadSheet failed: %v", err)
	}

	if err := app.SaveCSVData(SaveData{
		Data: [][]string{
			{"note"},
			{"updated"},
		},
		DeletedRows: []int{},
	}); err != nil {
		t.Fatalf("SaveCSVData failed: %v", err)
	}

	reopened, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatalf("OpenFile failed: %v", err)
	}
	defer reopened.Close()

	sheet1Value, err := reopened.GetCellValue("Sheet1", "A2")
	if err != nil {
		t.Fatalf("GetCellValue Sheet1 failed: %v", err)
	}
	if sheet1Value != "Ada" {
		t.Fatalf("expected Sheet1 to stay untouched, got %q", sheet1Value)
	}

	notesValue, err := reopened.GetCellValue("Notes", "A2")
	if err != nil {
		t.Fatalf("GetCellValue Notes failed: %v", err)
	}
	if notesValue != "updated" {
		t.Fatalf("expected Notes to be updated, got %q", notesValue)
	}
}
