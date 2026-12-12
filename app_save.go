package main

import (
	"errors"
	"fmt"
)

func (a *App) persistDocument(path string, data SaveData, same, force bool) error {
	if data.Revision != 0 && data.Revision != a.revision {
		return errors.New("Die Tabelle hat sich inzwischen geändert. Bitte neu laden.")
	}
	if same && a.readOnly {
		return errors.New("current file is read-only")
	}
	if len(data.Data) == 0 || len(data.Data[0]) == 0 {
		return errors.New("no data to save")
	}
	format := detectFormatFromExt(path)
	if format == "" {
		return errors.New("Nicht unterstützte Dateiendung")
	}
	var check func() error
	if same && !force {
		check = a.ensureFileConflictFree
		if err := check(); err != nil {
			return err
		}
	}
	deleted := make(map[int]bool, len(data.DeletedRows))
	for _, idx := range data.DeletedRows {
		deleted[idx] = true
	}
	doc := TableDocument{Format: format, Data: make([][]string, 0, len(data.Data))}
	if format == FormatXLSX && a.currentFormat == FormatXLSX {
		doc.RowOrigins = []int{}
	}
	if (data.RowOrigins != nil && len(data.RowOrigins) != len(data.Data)-1) ||
		(data.ColumnOrigins != nil && len(data.ColumnOrigins) != len(data.Data[0])) {
		return errors.New("Unvollständige Zeilen- oder Spaltenzuordnung")
	}
	for idx, row := range data.Data {
		if idx > 0 && deleted[idx-1] {
			continue
		}
		doc.Data = append(doc.Data, append([]string{}, row...))
		if idx > 0 && format == a.currentFormat && (format == FormatJSON || format == FormatXLSX) {
			origin := idx - 1
			if data.RowOrigins != nil {
				origin = data.RowOrigins[origin]
			} else if idx >= len(a.tableData) {
				origin = -1
			}
			doc.RowOrigins = append(doc.RowOrigins, origin)
		}
	}
	doc.ColumnOrigins = data.ColumnOrigins
	switch format {
	case FormatCSV, FormatTSV:
		doc.Delimiter = ','
		if format == FormatTSV {
			doc.Delimiter = '\t'
		}
		doc.Encoding = "utf-8"
		if format == a.currentFormat {
			doc.Delimiter = a.currentDelim
			doc.Encoding = a.currentEncoding
			doc.CRLF = a.crlf
		}
	case FormatJSON:
		if a.currentJSONMeta != nil {
			doc.JSONMeta = remapJSONMetadata(a.currentJSONMeta, doc)
		}
	case FormatXLSX:
		doc.Sheet = a.loadedSheetRef
		doc.Workbook = a.workbook
	}
	saved, err := persistTableFile(path, doc, check)
	if err != nil {
		return fmt.Errorf("Speichern fehlgeschlagen: %w", err)
	}
	a.setLoadedDocument(path, saved)
	return nil
}

// Origins identify cells in the loaded document, even after sorting, inserting,
// deleting or renaming. -1 denotes a new row or column.
func remapJSONMetadata(original *JSONMetadata, doc TableDocument) *JSONMetadata {
	meta := &JSONMetadata{Container: original.Container, Extra: original.Extra}
	cols := doc.ColumnOrigins
	if cols == nil {
		cols = make([]int, len(doc.Data[0]))
		for i := range cols {
			cols[i] = i
		}
	}
	for _, c := range cols {
		var column JSONCellMeta
		if c >= 0 && c < len(original.Columns) {
			column = original.Columns[c]
		}
		meta.Columns = append(meta.Columns, column)
	}
	for _, r := range doc.RowOrigins {
		cells := make([]JSONCellMeta, len(cols))
		for ci, c := range cols {
			cells[ci] = jsonCellMetaAt(original, r, c)
		}
		meta.Cells = append(meta.Cells, cells)
	}
	return meta
}
