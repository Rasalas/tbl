package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/charmap"
)

func TestDetectDelimiter(t *testing.T) {
	if got := detectDelimiter([]byte("a;b\n1;2\n")); got != ';' {
		t.Fatalf("expected ';', got %q", got)
	}
	if got := detectDelimiter([]byte("a\tb\n1\t2\n")); got != '\t' {
		t.Fatalf("expected tab, got %q", got)
	}
	if got := detectDelimiter([]byte("a,b\n1,2\n")); got != ',' {
		t.Fatalf("expected ',', got %q", got)
	}
}

func TestSaveCSVDataPreservesInsertDeleteAndDelimiter(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "data.csv")
	input := "col1;col2\n1;2\n3;4\n"
	if err := os.WriteFile(path, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}

	app := NewApp()
	if err := app.loadCSV(path); err != nil {
		t.Fatalf("loadCSV failed: %v", err)
	}

	err := app.SaveCSVData(SaveData{
		Data: [][]string{
			{"col1", "col2"},
			{"1", "2"},
			{"NEW", "ROW"},
			{"3", "4"},
		},
		DeletedRows: []int{0},
	})
	if err != nil {
		t.Fatalf("SaveCSVData failed: %v", err)
	}

	doc, err := readTableFile(path)
	if err != nil {
		t.Fatalf("readTableFile failed: %v", err)
	}

	want := [][]string{
		{"col1", "col2"},
		{"NEW", "ROW"},
		{"3", "4"},
	}
	if !reflect.DeepEqual(doc.Data, want) {
		t.Fatalf("unexpected saved data:\nwant=%v\ngot=%v", want, doc.Data)
	}
	if doc.Delimiter != ';' {
		t.Fatalf("expected delimiter ';', got %q", doc.Delimiter)
	}
}

func TestJSONRoundTripArrayObjects(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "data.json")
	jsonInput := `[
  {"name":"Ada","age":31},
  {"name":"Linus","age":55}
]`
	if err := os.WriteFile(path, []byte(jsonInput), 0o644); err != nil {
		t.Fatal(err)
	}

	doc, err := readTableFile(path)
	if err != nil {
		t.Fatalf("readTableFile failed: %v", err)
	}
	if len(doc.Data) != 3 {
		t.Fatalf("expected 3 rows incl header, got %d", len(doc.Data))
	}

	doc.Data = append(doc.Data, []string{"Grace", "45"})
	if err := writeTableFileAtomic(path, doc); err != nil {
		t.Fatalf("writeTableFileAtomic failed: %v", err)
	}

	reloaded, err := readTableFile(path)
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if len(reloaded.Data) != 4 {
		t.Fatalf("expected 4 rows after append, got %d", len(reloaded.Data))
	}
}

func TestJSONRoundTripPreservesTypesAndMissingKeys(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "typed.json")
	jsonInput := `[
  {"name":"Ada","age":31,"active":true,"meta":{"x":1}},
  {"name":"Linus"}
]`
	if err := os.WriteFile(path, []byte(jsonInput), 0o644); err != nil {
		t.Fatal(err)
	}

	doc, err := readTableFile(path)
	if err != nil {
		t.Fatalf("readTableFile failed: %v", err)
	}

	headers := doc.Data[0]
	firstRow := doc.Data[1]
	for i, header := range headers {
		switch header {
		case "age":
			firstRow[i] = "32"
		case "active":
			firstRow[i] = "false"
		case "meta":
			firstRow[i] = `{"x":2}`
		}
	}
	doc.Data[1] = firstRow

	if err := writeTableFileAtomic(path, doc); err != nil {
		t.Fatalf("writeTableFileAtomic failed: %v", err)
	}

	content, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile failed: %v", err)
	}

	var payload []map[string]any
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil {
		t.Fatalf("Decode failed: %v", err)
	}

	if got := payload[0]["age"]; got != json.Number("32") {
		t.Fatalf("expected age to stay numeric, got %#v", got)
	}
	if got := payload[0]["active"]; got != false {
		t.Fatalf("expected active to stay bool, got %#v", got)
	}
	meta, ok := payload[0]["meta"].(map[string]any)
	if !ok {
		t.Fatalf("expected meta object, got %#v", payload[0]["meta"])
	}
	if got := meta["x"]; got != json.Number("2") {
		t.Fatalf("expected nested value to stay numeric, got %#v", got)
	}
	if _, exists := payload[1]["age"]; exists {
		t.Fatalf("expected missing key to stay omitted after roundtrip")
	}
}

func TestColumnWidthsHandlesVariableColumns(t *testing.T) {
	data := [][]string{
		{"a", "bb"},
		{"111", "2", "3333"},
	}
	widths := calculateColumnWidths(data, 50)
	want := []int{3, 2, 4}
	if !reflect.DeepEqual(widths, want) {
		t.Fatalf("unexpected widths: want=%v got=%v", want, widths)
	}
}

func TestXLSXRoundTrip(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "data.xlsx")

	doc := TableDocument{
		Format: FormatXLSX,
		Data: [][]string{
			{"c1", "c2"},
			{"x", "y"},
		},
	}
	if err := writeTableFileAtomic(path, doc); err != nil {
		t.Fatalf("writeTableFileAtomic failed: %v", err)
	}

	reloaded, err := readTableFile(path)
	if err != nil {
		t.Fatalf("readTableFile failed: %v", err)
	}

	if !reflect.DeepEqual(reloaded.Data, doc.Data) {
		t.Fatalf("xlsx roundtrip mismatch: want=%v got=%v", doc.Data, reloaded.Data)
	}
}

func TestXLSXSavePreservesOtherSheets(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "multi.xlsx")

	f := excelize.NewFile()
	defer f.Close()
	if err := f.SetCellStr("Sheet1", "A1", "c1"); err != nil {
		t.Fatal(err)
	}
	if err := f.SetCellStr("Sheet1", "B1", "c2"); err != nil {
		t.Fatal(err)
	}
	if err := f.SetCellStr("Sheet1", "A2", "x"); err != nil {
		t.Fatal(err)
	}
	if err := f.SetCellStr("Sheet1", "B2", "y"); err != nil {
		t.Fatal(err)
	}
	notesIdx, err := f.NewSheet("Notes")
	if err != nil {
		t.Fatal(err)
	}
	f.SetActiveSheet(notesIdx)
	if err := f.SetCellStr("Notes", "A1", "keep me"); err != nil {
		t.Fatal(err)
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}

	doc, err := readTableFile(path)
	if err != nil {
		t.Fatalf("readTableFile failed: %v", err)
	}
	doc.Data[1][1] = "z"

	if err := writeTableFileAtomic(path, doc); err != nil {
		t.Fatalf("writeTableFileAtomic failed: %v", err)
	}

	reopened, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatalf("OpenFile failed: %v", err)
	}
	defer reopened.Close()

	sheets := reopened.GetSheetList()
	if !reflect.DeepEqual(sheets, []string{"Sheet1", "Notes"}) {
		t.Fatalf("unexpected sheets after save: %v", sheets)
	}
	cell, err := reopened.GetCellValue("Notes", "A1")
	if err != nil {
		t.Fatalf("GetCellValue failed: %v", err)
	}
	if cell != "keep me" {
		t.Fatalf("expected untouched sheet to remain intact, got %q", cell)
	}
}

func TestPreviewDelimitedFileUsesSelectedDelimiter(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "sample.txt")
	if err := os.WriteFile(path, []byte("name;city\nAda;Berlin\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	preview, err := previewTableFile(path, ImportOptions{
		Delimiter: ";",
		Encoding:  "utf-8",
	})
	if err != nil {
		t.Fatalf("previewTableFile failed: %v", err)
	}

	want := [][]string{
		{"name", "city"},
		{"Ada", "Berlin"},
	}
	if !reflect.DeepEqual(preview.Rows, want) {
		t.Fatalf("unexpected preview rows: want=%v got=%v", want, preview.Rows)
	}
}

func TestReadTableFileWithWindows1252(t *testing.T) {
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "latin1.csv")

	encoded, err := charmap.Windows1252.NewEncoder().Bytes([]byte("name;city\nJörg;Köln\n"))
	if err != nil {
		t.Fatalf("encoding failed: %v", err)
	}
	if err := os.WriteFile(path, encoded, 0o644); err != nil {
		t.Fatal(err)
	}

	doc, err := readTableFileWithOptions(path, ImportOptions{
		Delimiter: ";",
		Encoding:  "windows-1252",
	})
	if err != nil {
		t.Fatalf("readTableFileWithOptions failed: %v", err)
	}

	if got := doc.Data[1][0]; got != "Jörg" {
		t.Fatalf("expected decoded umlaut, got %q", got)
	}
	if got := doc.Data[1][1]; got != "Köln" {
		t.Fatalf("expected decoded city, got %q", got)
	}
}

func TestGetCSVDataPageExcludesHeaderAndReturnsHeaders(t *testing.T) {
	app := NewApp()
	app.tableData = [][]string{
		{"h1", "h2"},
		{"a", "b"},
		{"c", "d"},
	}

	page := app.GetCSVDataPage(0, 1)

	if !reflect.DeepEqual(page.Headers, []string{"h1", "h2"}) {
		t.Fatalf("unexpected headers: %v", page.Headers)
	}
	if page.Start != 0 {
		t.Fatalf("unexpected start: %d", page.Start)
	}
	if page.TotalRows != 2 {
		t.Fatalf("unexpected total rows: %d", page.TotalRows)
	}
	want := [][]string{{"a", "b"}}
	if !reflect.DeepEqual(page.Data, want) {
		t.Fatalf("unexpected page data: want=%v got=%v", want, page.Data)
	}
}
