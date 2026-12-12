package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const recentFilesLimit = 10

var userConfigDirFunc = os.UserConfigDir

type RecentFile struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

type CurrentFileInfo struct {
	Path             string `json:"path"`
	Name             string `json:"name"`
	Loaded           bool   `json:"loaded"`
	ReadOnly         bool   `json:"readOnly"`
	GeneratedHeaders bool   `json:"generatedHeaders"`
}

type FileInspectorInfo struct {
	Path        string `json:"path"`
	Name        string `json:"name"`
	Format      string `json:"format"`
	Delimiter   string `json:"delimiter"`
	Encoding    string `json:"encoding"`
	ActiveSheet string `json:"activeSheet"`
	RowCount    int    `json:"rowCount"`
	ColumnCount int    `json:"columnCount"`
	ReadOnly    bool   `json:"readOnly"`
	SizeBytes   int64  `json:"sizeBytes"`
}

func (a *App) setLoadedDocument(filePath string, doc TableDocument) {
	a.revision++
	a.workbook = doc.Workbook
	a.crlf = doc.CRLF
	a.columnCount = maxColumns(doc.Data)
	a.filename = filePath
	a.currentFormat = doc.Format
	a.currentDelim = doc.Delimiter
	a.currentEncoding = doc.Encoding
	a.loadedSheetRef = doc.Sheet
	a.loadedSheetNames = append([]string(nil), doc.Sheets...)
	a.currentJSONMeta = doc.JSONMeta
	a.tableData = doc.Data
	a.columnWidths = calculateColumnWidths(doc.Data, 50)
	a.readOnly = fileIsReadOnly(filePath)
	a.hasUnsavedChanges = false
	a.refreshLoadedFileState()

	if a.ctx != nil {
		runtime.WindowSetTitle(a.ctx, "tbl - "+filepath.Base(filePath))
	}
}

func (a *App) recentFilesConfigPath() (string, error) {
	appDir, err := appConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(appDir, "recent_files.json"), nil
}

func (a *App) readRecentFilePaths() ([]string, error) {
	configPath, err := a.recentFilesConfigPath()
	if err != nil {
		return nil, err
	}

	content, err := os.ReadFile(configPath)
	if errors.Is(err, os.ErrNotExist) {
		return []string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read recent files: %w", err)
	}

	var paths []string
	if err := json.Unmarshal(content, &paths); err != nil {
		return nil, fmt.Errorf("parse recent files: %w", err)
	}

	return paths, nil
}

func (a *App) writeRecentFilePaths(paths []string) error {
	configPath, err := a.recentFilesConfigPath()
	if err != nil {
		return err
	}

	content, err := json.MarshalIndent(paths, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal recent files: %w", err)
	}
	content = append(content, '\n')

	if err := os.WriteFile(configPath, content, 0o600); err != nil {
		return fmt.Errorf("write recent files: %w", err)
	}

	return nil
}

func normalizeRecentPath(path string) string {
	if path == "" {
		return ""
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return filepath.Clean(path)
	}
	return filepath.Clean(absPath)
}

func trimRecentFiles(paths []string) []string {
	result := make([]string, 0, len(paths))
	seen := make(map[string]struct{}, len(paths))
	for _, path := range paths {
		normalized := normalizeRecentPath(path)
		if normalized == "" {
			continue
		}
		if _, ok := seen[normalized]; ok {
			continue
		}
		seen[normalized] = struct{}{}
		result = append(result, normalized)
		if len(result) == recentFilesLimit {
			break
		}
	}
	return result
}

func (a *App) addRecentFile(path string) error {
	normalized := normalizeRecentPath(path)
	if normalized == "" {
		return nil
	}

	paths, err := a.readRecentFilePaths()
	if err != nil {
		return err
	}

	nextPaths := make([]string, 0, len(paths)+1)
	nextPaths = append(nextPaths, normalized)
	for _, existing := range paths {
		if normalizeRecentPath(existing) == normalized {
			continue
		}
		nextPaths = append(nextPaths, existing)
	}

	return a.writeRecentFilePaths(trimRecentFiles(nextPaths))
}

func (a *App) removeRecentFile(path string) error {
	normalized := normalizeRecentPath(path)
	paths, err := a.readRecentFilePaths()
	if err != nil {
		return err
	}

	nextPaths := make([]string, 0, len(paths))
	for _, existing := range paths {
		if normalizeRecentPath(existing) == normalized {
			continue
		}
		nextPaths = append(nextPaths, existing)
	}

	return a.writeRecentFilePaths(trimRecentFiles(nextPaths))
}

func (a *App) GetRecentFiles() []RecentFile {
	a.mu.RLock()
	defer a.mu.RUnlock()
	paths, err := a.readRecentFilePaths()
	if err != nil {
		return []RecentFile{}
	}

	result := make([]RecentFile, 0, len(paths))
	for _, path := range trimRecentFiles(paths) {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			continue
		}
		result = append(result, RecentFile{
			Path: path,
			Name: filepath.Base(path),
		})
	}

	return result
}

func (a *App) GetCurrentFileInfo() CurrentFileInfo {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.filename == "" {
		return CurrentFileInfo{Loaded: false}
	}

	return CurrentFileInfo{
		Path:             a.filename,
		Name:             filepath.Base(a.filename),
		Loaded:           true,
		ReadOnly:         a.readOnly,
		GeneratedHeaders: a.currentJSONMeta != nil && a.currentJSONMeta.Container == JSONContainerArrayRows,
	}
}

func (a *App) GetFileInspectorInfo() FileInspectorInfo {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.filename == "" {
		return FileInspectorInfo{}
	}

	rowCount := 0
	if len(a.tableData) > 1 {
		rowCount = len(a.tableData) - 1
	}

	return FileInspectorInfo{
		Path:        a.filename,
		Name:        filepath.Base(a.filename),
		Format:      string(a.currentFormat),
		Delimiter:   delimiterLabel(a.currentDelim),
		Encoding:    a.currentEncoding,
		ActiveSheet: a.loadedSheetRef,
		RowCount:    rowCount,
		ColumnCount: a.columnCount,
		ReadOnly:    a.readOnly,
		SizeBytes:   a.loadedFileState.Size,
	}
}

func fileIsReadOnly(path string) bool {
	if path == "" {
		return false
	}

	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0222 == 0 {
		return true
	}
	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return true
	}
	_ = file.Close()
	return false
}

func supportedOpenFilters() []runtime.FileFilter {
	return []runtime.FileFilter{
		{DisplayName: "Tabellen", Pattern: "*.csv;*.tsv;*.txt;*.json;*.xlsx"},
		{DisplayName: "CSV", Pattern: "*.csv"},
		{DisplayName: "TSV", Pattern: "*.tsv"},
		{DisplayName: "Text", Pattern: "*.txt"},
		{DisplayName: "JSON", Pattern: "*.json"},
		{DisplayName: "Excel", Pattern: "*.xlsx"},
	}
}

func saveFiltersForPath(path string) []runtime.FileFilter {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".csv":
		return []runtime.FileFilter{{DisplayName: "CSV", Pattern: "*.csv"}}
	case ".tsv":
		return []runtime.FileFilter{{DisplayName: "TSV", Pattern: "*.tsv"}}
	case ".txt":
		return []runtime.FileFilter{{DisplayName: "Text", Pattern: "*.txt"}}
	case ".json":
		return []runtime.FileFilter{{DisplayName: "JSON", Pattern: "*.json"}}
	case ".xlsx":
		return []runtime.FileFilter{{DisplayName: "Excel", Pattern: "*.xlsx"}}
	default:
		return supportedOpenFilters()
	}
}

// Failure to track a recent file must never leave the renderer on the old
// document while the backend already targets a different file.
func (a *App) rememberFile(path string) {
	if err := a.addRecentFile(path); err != nil {
		a.logError("recent.save", err, "")
	}
	if err := a.updateLastOpenDirectory(path); err != nil {
		a.logError("preferences.directory", err, "")
	}
}

func (a *App) openLoadedPath(filePath string) (string, error) {
	return a.openLoadedPathWithOptions(filePath, ImportOptions{})
}

func (a *App) openLoadedPathWithOptions(filePath string, options ImportOptions) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	normalized := normalizeRecentPath(filePath)
	if normalized == "" {
		return "", nil
	}

	if a.hasUnsavedChanges && !a.ConfirmDiscardChanges() {
		return "", nil
	}

	doc, err := readTableFileWithOptions(normalized, options)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			_ = a.removeRecentFile(normalized)
		}
		return "", err
	}

	a.setLoadedDocument(normalized, doc)
	a.rememberFile(normalized)

	return normalized, nil
}

func (a *App) SelectOpenFile() (string, error) {
	if a.ctx == nil {
		return "", errors.New("application context unavailable")
	}

	a.mu.RLock()
	defaultDirectory := ""
	if a.filename != "" {
		defaultDirectory = filepath.Dir(a.filename)
	} else if a.preferences.LastOpenDirectory != "" {
		defaultDirectory = a.preferences.LastOpenDirectory
	}
	a.mu.RUnlock()
	if info, err := os.Stat(defaultDirectory); err != nil || !info.IsDir() {
		defaultDirectory = ""
	}
	selectedPath, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Tabelle öffnen",
		DefaultDirectory: defaultDirectory,
		Filters:          supportedOpenFilters(),
	})
	if err != nil {
		return "", err
	}
	if selectedPath == "" {
		return "", nil
	}

	return normalizeRecentPath(selectedPath), nil
}

func (a *App) OpenFileDialog() (string, error) {
	selectedPath, err := a.SelectOpenFile()
	if err != nil || selectedPath == "" {
		return selectedPath, err
	}
	return a.openLoadedPath(selectedPath)
}

func (a *App) OpenFilePath(filePath string) (string, error) {
	return a.openLoadedPath(filePath)
}

func (a *App) OpenFileWithOptions(filePath string, options ImportOptions) (string, error) {
	return a.openLoadedPathWithOptions(filePath, options)
}

func (a *App) GetImportPreview(filePath string, options ImportOptions) (ImportPreview, error) {
	normalized := normalizeRecentPath(filePath)
	if normalized == "" {
		return ImportPreview{}, errors.New("file path is required")
	}
	return previewTableFile(normalized, options)
}

func (a *App) OpenRecentFile(filePath string) (string, error) {
	return a.openLoadedPath(filePath)
}

func (a *App) SaveCSVDataAs(saveData SaveData) (string, error) {
	if a.ctx == nil {
		return "", errors.New("application context unavailable")
	}
	if len(saveData.Data) == 0 {
		return "", errors.New("no data to save")
	}

	a.mu.RLock()
	defaultDirectory := ""
	defaultFilename := "untitled.csv"
	if a.filename != "" {
		defaultDirectory = filepath.Dir(a.filename)
		defaultFilename = filepath.Base(a.filename)
	} else if a.preferences.LastOpenDirectory != "" {
		defaultDirectory = a.preferences.LastOpenDirectory
	}

	a.mu.RUnlock()
	targetPath, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:            "Speichern unter",
		DefaultDirectory: defaultDirectory,
		DefaultFilename:  defaultFilename,
		Filters:          saveFiltersForPath(defaultFilename),
	})
	if err != nil {
		return "", err
	}
	if targetPath == "" {
		return "", nil
	}

	return a.saveDataAsPath(targetPath, saveData)
}

func (a *App) saveDataAsPath(targetPath string, saveData SaveData) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	normalized := normalizeRecentPath(targetPath)
	if normalized == "" {
		return "", errors.New("Kein Dateiname angegeben")
	}
	same := normalized == normalizeRecentPath(a.filename)
	if !same && a.filename != "" {
		src, e1 := os.Stat(a.filename)
		dst, e2 := os.Stat(normalized)
		same = e1 == nil && e2 == nil && os.SameFile(src, dst)
	}
	if err := a.persistDocument(normalized, saveData, same, false); err != nil {
		return "", err
	}
	a.rememberFile(normalized)
	return normalized, nil
}
