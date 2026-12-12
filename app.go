package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	goruntime "runtime"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// App struct
type App struct {
	mu                sync.RWMutex
	revision          int
	workbook          []byte
	crlf              bool
	columnCount       int
	ctx               context.Context
	diagnostics       *DiagnosticsManager
	tableData         [][]string
	columnWidths      []int
	filename          string
	currentFormat     TableFormat
	currentDelim      rune
	loadedSheetRef    string
	loadedSheetNames  []string
	loadedFileState   FileState
	readOnly          bool
	currentEncoding   string
	currentJSONMeta   *JSONMetadata
	hasUnsavedChanges bool
	preferences       AppPreferences
}

// NewApp creates a new App application struct
func NewApp() *App {
	app := &App{
		diagnostics: newDiagnosticsManager(),
		preferences: defaultPreferences(),
	}
	_ = app.loadPreferences()
	return app
}

// startup is called when the app starts. The context is saved
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	// Preferred file input for dev mode.
	if filePath := os.Getenv("TBL_FILE"); filePath != "" {
		a.loadStartupFile(filePath)
		return
	}

	// Backward-compatible fallback for older setup.
	assetDir := os.Getenv("assetdir")
	if assetDir != "" {
		a.loadStartupFile(assetDir)
		return
	}

	// Fallback to command line arguments
	if len(os.Args) > 1 {
		a.loadStartupFile(os.Args[1])
	}
}

func (a *App) loadStartupFile(filePath string) {
	if err := a.loadCSV(filePath); err != nil {
		a.logError("startup.load_file", err, "path="+filePath)
		fmt.Printf("Error loading file '%s': %v\n", filePath, err)
		if a.ctx != nil {
			_, _ = runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{
				Type:          runtime.ErrorDialog,
				Title:         "Datei konnte nicht geladen werden",
				Message:       err.Error(),
				Buttons:       []string{"OK"},
				DefaultButton: "OK",
				CancelButton:  "OK",
			})
		}
	}
}

// LoadCSV loads and processes the table file.
// Name kept for Wails API compatibility.
func (a *App) loadCSV(filePath string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	filePath = normalizeRecentPath(filePath)
	doc, err := readTableFile(filePath)
	if err != nil {
		return err
	}
	a.setLoadedDocument(filePath, doc)
	a.rememberFile(filePath)
	return nil
}

// GetCSVData returns the loaded table data.
func (a *App) GetCSVData() [][]string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if len(a.tableData) == 0 {
		return [][]string{}
	}

	result := make([][]string, len(a.tableData))
	for i, row := range a.tableData {
		result[i] = make([]string, len(row))
		copy(result[i], row)
	}

	return result
}

func (a *App) GetCSVDataColumnWidths() []int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	widths := make([]int, len(a.columnWidths))
	copy(widths, a.columnWidths)
	return widths
}

// Neue Struktur für die Pagination
type PageData struct {
	Revision    int        `json:"revision"`
	Start       int        `json:"start"`
	Headers     []string   `json:"headers"`
	Data        [][]string `json:"data"`
	TotalRows   int        `json:"totalRows"`
	ColumnCount int        `json:"columnCount"`
}

// GetCSVDataPage gibt eine bestimmte "Seite" der CSV-Daten zurück
func (a *App) GetCSVDataPage(start int, length int) PageData {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if len(a.tableData) == 0 {
		return PageData{
			Revision:    a.revision,
			Start:       0,
			Headers:     []string{},
			Data:        [][]string{},
			TotalRows:   0,
			ColumnCount: 0,
		}
	}

	headers := append([]string{}, a.tableData[0]...)
	bodyRows := len(a.tableData) - 1

	// Validiere start Index
	if start < 0 {
		start = 0
	}
	if start >= bodyRows {
		return PageData{
			Revision:    a.revision,
			Start:       start,
			Headers:     headers,
			Data:        [][]string{},
			TotalRows:   bodyRows,
			ColumnCount: a.columnCount,
		}
	}

	// Berechne end Index
	end := start + min(max(length, 0), bodyRows-start)

	// Erstelle deep copy nur wenn die Länge positiv ist
	pageData := [][]string{}
	if end > start {
		pageData = make([][]string, end-start)
		for i, row := range a.tableData[start+1 : end+1] {
			rowCopy := make([]string, len(row))
			copy(rowCopy, row)
			pageData[i] = rowCopy
		}
	}

	return PageData{
		Revision:    a.revision,
		Start:       start,
		Headers:     headers,
		Data:        pageData,
		TotalRows:   bodyRows,
		ColumnCount: a.columnCount,
	}
}

// SaveCSVData speichert die übergebenen Änderungen in die CSV-Datei
type SaveData struct {
	Revision      int        `json:"revision"`
	RowOrigins    []int      `json:"rowOrigins"`
	ColumnOrigins []int      `json:"columnOrigins"`
	Data          [][]string `json:"data"`        // Die geänderten Daten
	DeletedRows   []int      `json:"deletedRows"` // Indizes der gelöschten Zeilen
}

func (a *App) SaveCSVData(saveData SaveData) error {
	return a.saveCSVData(saveData, false)
}

func (a *App) ForceSaveCSVData(saveData SaveData) error {
	return a.saveCSVData(saveData, true)
}

func (a *App) saveCSVData(saveData SaveData, force bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.filename == "" {
		return errors.New("no file loaded")
	}
	return a.persistDocument(a.filename, saveData, true, force)
}

func (a *App) ReloadCSV() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.filename == "" {
		return errors.New("no file loaded")
	}
	var doc TableDocument
	var err error
	switch a.currentFormat {
	case FormatXLSX:
		doc, err = readXLSXSheet(a.filename, a.loadedSheetRef)
	case FormatCSV, FormatTSV:
		doc, err = readTableFileWithOptions(a.filename, ImportOptions{Delimiter: "custom", CustomDelimiter: string(a.currentDelim), Encoding: a.currentEncoding})
	default:
		doc, err = readTableFile(a.filename)
	}
	if err != nil {
		return err
	}
	a.setLoadedDocument(a.filename, doc)
	return nil
}

func (a *App) SetUnsavedChanges(hasUnsavedChanges bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.hasUnsavedChanges = hasUnsavedChanges
}

func (a *App) HasUnsavedChanges() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.hasUnsavedChanges
}

func (a *App) ConfirmDiscardChanges() bool {
	if a.ctx == nil {
		return true
	}

	return confirmDiscard(a.ctx, "Änderungen verwerfen?", "Verwerfen")
}

func confirmDiscard(ctx context.Context, question, accept string) bool {
	cancel := "Abbrechen"
	// Wails uses the native Yes/No question dialog on Windows.
	if goruntime.GOOS == "windows" {
		cancel, accept = "No", "Yes"
	}
	selection, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
		Type: runtime.QuestionDialog, Title: "Ungespeicherte Änderungen",
		Message: "Es gibt ungespeicherte Änderungen. " + question,
		Buttons: []string{cancel, accept}, DefaultButton: cancel, CancelButton: cancel,
	})
	return err == nil && selection == accept
}

func (a *App) beforeClose(ctx context.Context) bool {
	return a.HasUnsavedChanges() && !confirmDiscard(ctx, "Anwendung wirklich schließen?", "Schließen")
}

func maxColumns(data [][]string) int {
	maxCols := 0
	for _, row := range data {
		if len(row) > maxCols {
			maxCols = len(row)
		}
	}
	return maxCols
}

func calculateColumnWidths(data [][]string, maxRows int) []int {
	if len(data) == 0 {
		return []int{}
	}

	rowLimit := maxRows
	if len(data) < rowLimit {
		rowLimit = len(data)
	}

	maxCols := maxColumns(data[:rowLimit])
	if maxCols == 0 {
		return []int{}
	}

	widths := make([]int, maxCols)
	for i := 0; i < rowLimit; i++ {
		for j, cell := range data[i] {
			if len(cell) > widths[j] {
				widths[j] = len(cell)
			}
		}
	}

	for i := range widths {
		if widths[i] == 0 {
			widths[i] = 1
		}
	}

	return widths
}
