package main

import "errors"

type SheetInfo struct {
	Enabled bool     `json:"enabled"`
	Current string   `json:"current"`
	Sheets  []string `json:"sheets"`
}

func (a *App) GetSheetInfo() SheetInfo {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.currentFormat != FormatXLSX || len(a.loadedSheetNames) == 0 {
		return SheetInfo{
			Enabled: false,
			Current: "",
			Sheets:  []string{},
		}
	}

	return SheetInfo{
		Enabled: true,
		Current: a.loadedSheetRef,
		Sheets:  append([]string(nil), a.loadedSheetNames...),
	}
}

func (a *App) LoadSheet(sheet string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.filename == "" {
		return errors.New("no file loaded")
	}
	if a.currentFormat != FormatXLSX {
		return errors.New("current file is not an xlsx workbook")
	}
	if sheet == "" {
		return errors.New("sheet is required")
	}

	doc, err := readXLSXSheet(a.filename, sheet)
	if err != nil {
		return err
	}

	a.setLoadedDocument(a.filename, doc)
	return nil
}
