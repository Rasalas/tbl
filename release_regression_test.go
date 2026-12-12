package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/xuri/excelize/v2"
	"golang.org/x/text/encoding/charmap"
)

func testDocument(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
func contents(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestImportSaveReloadPreservesEncodingAndSeparator(t *testing.T) {
	for _, encoding := range []string{"windows-1252", "iso-8859-1", "utf-8-bom"} {
		t.Run(encoding, func(t *testing.T) {
			raw := []byte("Name|Ort\r\nJörg|Köln\r\n")
			if encoding == "utf-8-bom" {
				raw = append([]byte{0xef, 0xbb, 0xbf}, raw...)
			} else {
				raw, _ = charmap.Windows1252.NewEncoder().Bytes(raw)
			}
			path := testDocument(t, "data.txt", raw)
			a := NewApp()
			if _, err := a.OpenFileWithOptions(path, ImportOptions{Delimiter: "custom", CustomDelimiter: "|", Encoding: encoding}); err != nil {
				t.Fatal(err)
			}
			if err := a.SaveCSVData(SaveData{Data: a.GetCSVData()}); err != nil {
				t.Fatal(err)
			}
			if err := a.ReloadCSV(); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(contents(t, path), raw) || a.GetCSVData()[1][1] != "Köln" || a.GetFileInspectorInfo().Encoding != encoding {
				t.Fatal("import settings lost")
			}
			if encoding != "utf-8-bom" {
				data := a.GetCSVData()
				data[1][1] = "東京"
				if err := a.SaveCSVData(SaveData{Data: data}); err == nil || !bytes.Equal(contents(t, path), raw) {
					t.Fatal("lossy output accepted")
				}
			}
		})
	}
}

func TestInvalidInputDoesNotReplaceCurrentTable(t *testing.T) {
	a := NewApp()
	path := testDocument(t, "original.csv", []byte("a;b\n1,2;\"lots,of,commas,\"\n"))
	if err := a.loadCSV(path); err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string]string{"wide.json": `{"columns":["a"],"rows":[[1,2]]}`, "extra.json": "[[1]] [[2]]", "invalid.csv": "h\n\xff\n"} {
		if _, err := a.OpenFilePath(testDocument(t, name, []byte(b))); err == nil {
			t.Errorf("%s unexpectedly accepted", name)
		}
	}
	if a.filename != path || a.currentDelim != ';' {
		t.Fatal("wrong file or delimiter")
	}
}

func TestJSONOriginsPreserveTypesAfterReordering(t *testing.T) {
	path := testDocument(t, "types.json", []byte(`[{"a":1,"b":true},{"a":"1","b":{"id":9007199254740993}},{"a":null}]`))
	a := NewApp()
	if err := a.loadCSV(path); err != nil {
		t.Fatal(err)
	}
	data := SaveData{Data: [][]string{{"newB", "newA"}, {`{"id":9007199254740993}`, "1"}, {"", ""}, {"false", "12"}}, RowOrigins: []int{1, 2, 0}, ColumnOrigins: []int{1, 0}}
	if err := a.SaveCSVData(data); err != nil {
		t.Fatal(err)
	}
	var result []map[string]any
	d := json.NewDecoder(bytes.NewReader(contents(t, path)))
	d.UseNumber()
	if err := d.Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result[0]["newA"] != "1" || result[0]["newB"].(map[string]any)["id"] != json.Number("9007199254740993") || len(result[1]) != 1 || result[2]["newB"] != false || result[2]["newA"] != json.Number("12") {
		t.Fatalf("types lost: %+v", result)
	}
	before := contents(t, path)
	data.Data[0] = []string{"dup", "dup"}
	if err := a.SaveCSVData(data); err == nil || !bytes.Equal(before, contents(t, path)) {
		t.Fatal("duplicate keys overwritten")
	}
}

func TestJSONColumnsRowsKeepsMetadataAndShape(t *testing.T) {
	input := `{"columns":["a",2],"rows":[[1],[true,2]],"version":42}`
	path := testDocument(t, "matrix.json", []byte(input))
	a := NewApp()
	if err := a.loadCSV(path); err != nil {
		t.Fatal(err)
	}
	if err := a.SaveCSVData(SaveData{Data: a.GetCSVData()}); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := json.Compact(&out, contents(t, path)); err != nil || out.String() != input {
		t.Fatal(out.String(), err)
	}
}

func TestWorkbookCopyAndSaveRetainFormulasAndSheets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "multi.xlsx")
	createWorkbookWithSheets(t, path)
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.SetCellInt("Notes", "B2", 42); err != nil {
		t.Fatal(err)
	}
	if err := f.SetCellFormula("Notes", "C2", "B2*2"); err != nil {
		t.Fatal(err)
	}
	if err := f.Save(); err != nil {
		t.Fatal(err)
	}
	f.Close()
	before := contents(t, path)
	a := NewApp()
	if err := a.loadCSV(path); err != nil {
		t.Fatal(err)
	}
	if err := a.LoadSheet("Notes"); err != nil {
		t.Fatal(err)
	}
	data := a.GetCSVData()
	data[1][0] = "Changed"
	copyPath := testDocument(t, "copy.xlsx", []byte("old contents"))
	if _, err := a.saveDataAsPath(copyPath, SaveData{Data: data}); err != nil {
		t.Fatal(err)
	}
	if err := a.ReloadCSV(); err != nil {
		t.Fatal(err)
	}
	info := a.GetSheetInfo()
	if info.Current != "Notes" || !reflect.DeepEqual(info.Sheets, []string{"Sheet1", "Notes"}) {
		t.Fatal(info)
	}
	if err := a.SaveCSVData(SaveData{Data: a.GetCSVData()}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, contents(t, path)) {
		t.Fatal("source changed")
	}
	out, err := excelize.OpenFile(copyPath)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if formula, _ := out.GetCellFormula("Notes", "C2"); formula != "B2*2" {
		t.Fatalf("formula lost: %s", formula)
	}
	if typ, _ := out.GetCellType("Notes", "B2"); typ == excelize.CellTypeSharedString {
		t.Fatal("number became text")
	}
	if got, _ := out.GetCellValue("Sheet1", "A2"); got != "Ada" {
		t.Fatal("other sheet lost")
	}
	if got, _ := out.GetCellValue("Notes", "A2"); got != "Changed" {
		t.Fatal("edit lost")
	}
}

func TestSaveAsChecksDestinationAndDocumentRevision(t *testing.T) {
	useTempConfigDir(t)
	a := NewApp()
	recent, _ := a.recentFilesConfigPath()
	if err := os.WriteFile(recent, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	path := testDocument(t, "sample.csv", []byte("a\nb\n"))
	if opened, err := a.OpenFilePath(path); err != nil || opened != path {
		t.Fatal("broken recents blocked open", err)
	}
	data := SaveData{Data: a.GetCSVData(), Revision: a.GetCSVDataPage(0, 1).Revision}
	if err := os.WriteFile(path, []byte("changed externally"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := a.saveDataAsPath(path, data); !errors.Is(err, errExternalFileConflict) {
		t.Fatal("same path bypassed conflict check", err)
	}
	other := testDocument(t, "other.csv", []byte("other\nfile\n"))
	if err := a.loadCSV(other); err != nil {
		t.Fatal(err)
	}
	if err := a.ForceSaveCSVData(data); err == nil || string(contents(t, other)) != "other\nfile\n" {
		t.Fatal("stale edit applied")
	}
	if _, err := a.saveDataAsPath(other+".unsupported", SaveData{Data: a.GetCSVData()}); err == nil {
		t.Fatal("unsupported target accepted")
	}
}

func TestConcurrentCalls(t *testing.T) {
	path := testDocument(t, "data.csv", []byte("name\n"+strings.Repeat("data\n", 300)))
	a := NewApp()
	if err := a.loadCSV(path); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				a.GetCSVDataPage(0, 250)
				a.GetFileConflictState()
				a.GetFileInspectorInfo()
				a.GetSheetInfo()
				a.GetPreferences()
				a.SetUnsavedChanges(true)
				if err := a.ReloadCSV(); err != nil {
					t.Error(err)
				}
			}
		}()
	}
	wg.Wait()
}

func TestWorkbookStructuralChangesPreserveTypes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "edit.xlsx")
	f := excelize.NewFile()
	for i, values := range [][]any{{"name", "amount", "active"}, {"A", 42, true}, {"B", "42", "true"}, {"C", 5, false}} {
		if err := f.SetSheetRow("Sheet1", fmt.Sprintf("A%d", i+1), &values); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	f.Close()
	a := NewApp()
	if err := a.loadCSV(path); err != nil {
		t.Fatal(err)
	}
	rows := a.GetCSVData()
	data := SaveData{Data: [][]string{rows[0], rows[2], {"new", "", ""}, rows[1]}, RowOrigins: []int{1, -1, 0}, ColumnOrigins: []int{0, 1, 2}}
	if err := a.SaveCSVData(data); err != nil {
		t.Fatal(err)
	}
	out, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if typ, _ := out.GetCellType("Sheet1", "B2"); typ != excelize.CellTypeSharedString {
		t.Errorf("string lost: %v", typ)
	}
	if typ, _ := out.GetCellType("Sheet1", "B4"); typ == excelize.CellTypeSharedString {
		t.Error("number lost")
	}
	if typ, _ := out.GetCellType("Sheet1", "C4"); typ != excelize.CellTypeBool {
		t.Error("boolean lost")
	}
}

func TestWorkbookFormulaMovesAndUnsafeSortStops(t *testing.T) {
	path := filepath.Join(t.TempDir(), "formula.xlsx")
	f := excelize.NewFile()
	if err := f.SetCellStr("Sheet1", "A1", "number"); err != nil {
		t.Fatal(err)
	}
	if err := f.SetCellInt("Sheet1", "A2", 5); err != nil {
		t.Fatal(err)
	}
	if err := f.SetCellFormula("Sheet1", "B2", "A2*2"); err != nil {
		t.Fatal(err)
	}
	if err := f.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	f.Close()
	a := NewApp()
	if err := a.loadCSV(path); err != nil {
		t.Fatal(err)
	}
	data := SaveData{Data: [][]string{{"number", "result"}, {"new", ""}, {"5", ""}}, RowOrigins: []int{-1, 0}, ColumnOrigins: []int{0, 1}}
	if err := a.SaveCSVData(data); err != nil {
		t.Fatal(err)
	}
	out, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	formula, err := out.GetCellFormula("Sheet1", "B3")
	out.Close()
	if formula != "A3*2" || err != nil {
		t.Fatal(formula, err)
	}
	before := contents(t, path)
	data.RowOrigins = []int{1, 0}
	if err := a.SaveCSVData(data); err == nil || !bytes.Equal(before, contents(t, path)) {
		t.Fatal("unsafe sort replaced workbook")
	}
}

func TestLongPreviewStopsAtCompleteRecord(t *testing.T) {
	path := testDocument(t, "long.csv", []byte("name,notes\nAda,\"first line\n"+strings.Repeat("ü", previewSampleBytes)+"\"\n"))
	preview, err := previewTableFile(path, ImportOptions{})
	if err != nil || len(preview.Rows) != 1 {
		t.Fatal(err, len(preview.Rows))
	}
	doc, err := readTableFile(path)
	if err != nil || len(doc.Data) != 2 {
		t.Fatal(err)
	}
}

func TestReadOnlyCanOnlyBeSavedAsCopy(t *testing.T) {
	path := testDocument(t, "source.csv", []byte("key\nvalue\n"))
	if err := os.Chmod(path, 0444); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(path, 0600)
	app := NewApp()
	if err := app.loadCSV(path); err != nil {
		t.Fatal(err)
	}
	data := SaveData{Data: app.GetCSVData()}
	if _, err := app.saveDataAsPath(path, data); err == nil {
		t.Fatal("overwrote read-only file")
	}
	if _, err := app.saveDataAsPath(path+".csv", data); err != nil || app.GetCurrentFileInfo().ReadOnly {
		t.Fatal("could not save writable copy", err)
	}
}
