package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/xuri/excelize/v2"
)

func readXLSXFile(path string) (TableDocument, error) {
	return readXLSXSheet(path, "")
}

func readXLSXSheet(path string, targetSheet string) (TableDocument, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return TableDocument{}, err
	}
	f, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		return TableDocument{}, fmt.Errorf("open xlsx: %w", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return TableDocument{Data: [][]string{}, Format: FormatXLSX, Sheets: []string{}}, nil
	}

	sheet := targetSheet
	if sheet == "" {
		sheet = sheets[0]
	}
	found := false
	for _, candidate := range sheets {
		if candidate == sheet {
			found = true
			break
		}
	}
	if !found {
		return TableDocument{}, fmt.Errorf("sheet '%s' not found", sheet)
	}

	rows, err := f.GetRows(sheet)
	if err != nil {
		return TableDocument{}, fmt.Errorf("read xlsx rows: %w", err)
	}

	return TableDocument{
		Workbook: raw,
		Data:     rows,
		Format:   FormatXLSX,
		Sheet:    sheet,
		Sheets:   sheets,
	}, nil
}

func writeXLSXFile(path string, doc TableDocument) error {
	var (
		f   *excelize.File
		err error
	)
	if len(doc.Workbook) > 0 {
		f, err = excelize.OpenReader(bytes.NewReader(doc.Workbook))
		if err != nil {
			return fmt.Errorf("open xlsx for update: %w", err)
		}
	} else {
		f = excelize.NewFile()
	}
	defer f.Close()

	sheet := doc.Sheet
	if sheet == "" {
		sheet = "Sheet1"
	}

	if len(doc.Workbook) == 0 && sheet != "Sheet1" {
		if err := f.SetSheetName("Sheet1", sheet); err != nil {
			return err
		}
	}
	existingRows, err := f.GetRows(sheet)
	if err != nil {
		return fmt.Errorf("read existing xlsx rows: %w", err)
	}

	if len(doc.Workbook) > 0 {
		changed, err := alignWorksheet(f, sheet, existingRows, doc)
		if err != nil {
			return err
		}
		if changed {
			existingRows, err = f.GetRows(sheet)
			if err != nil {
				return err
			}
		}
	}
	for rowIndex := len(existingRows); rowIndex > len(doc.Data); rowIndex-- {
		if err := f.RemoveRow(sheet, rowIndex); err != nil {
			return fmt.Errorf("remove xlsx row %d: %w", rowIndex, err)
		}
	}

	for rowIdx, row := range doc.Data {
		existingCols := 0
		if rowIdx < len(existingRows) {
			existingCols = len(existingRows[rowIdx])
		}
		for colIdx, value := range row {
			cellName, err := excelize.CoordinatesToCellName(colIdx+1, rowIdx+1)
			if err != nil {
				return fmt.Errorf("xlsx cell address: %w", err)
			}
			if (colIdx < existingCols && existingRows[rowIdx][colIdx] == value) || (colIdx >= existingCols && value == "") {
				continue
			}
			if len(utf16.Encode([]rune(value))) > excelize.TotalCellChars {
				return fmt.Errorf("Wert in %s ist für Excel zu lang", cellName)
			}
			if err := setExcelValue(f, sheet, cellName, value); err != nil {
				return fmt.Errorf("xlsx write cell: %w", err)
			}
		}
		for colIdx := len(row); colIdx < existingCols; colIdx++ {
			cellName, err := excelize.CoordinatesToCellName(colIdx+1, rowIdx+1)
			if err != nil {
				return fmt.Errorf("xlsx clear cell address: %w", err)
			}
			if err := f.SetCellStr(sheet, cellName, ""); err != nil {
				return fmt.Errorf("xlsx clear cell: %w", err)
			}
		}
	}

	if err := f.SaveAs(path); err != nil {
		return fmt.Errorf("save xlsx: %w", err)
	}
	return nil
}

func setExcelValue(f *excelize.File, sheet, cell, value string) error {
	typ, err := f.GetCellType(sheet, cell)
	if err != nil {
		return err
	}
	switch typ {
	case excelize.CellTypeBool:
		if strings.EqualFold(value, "true") || strings.EqualFold(value, "false") {
			return f.SetCellBool(sheet, cell, strings.EqualFold(value, "true"))
		}
	case excelize.CellTypeNumber, excelize.CellTypeUnset:
		raw, err := f.GetCellValue(sheet, cell, excelize.Options{RawCellValue: true})
		if err != nil {
			return err
		}
		if _, err := strconv.ParseFloat(raw, 64); err == nil {
			if _, ok := parseJSONNumber(value); ok {
				return f.SetCellDefault(sheet, cell, strings.TrimSpace(value))
			}
		}
	}
	return f.SetCellStr(sheet, cell, value)
}

// Apply structural changes before comparing cell values. Moving only the
// rendered text would detach formulas, numeric types and styles from rows.
func alignWorksheet(f *excelize.File, sheet string, rows [][]string, doc TableDocument) (bool, error) {
	changed := false
	for _, axis := range []struct {
		origins []int
		count   int
		columns bool
	}{{doc.ColumnOrigins, maxColumns(rows), true}, {doc.RowOrigins, max(0, len(rows)-1), false}} {
		if axis.origins == nil {
			continue
		}
		keep := make([]bool, axis.count)
		previous := -1
		sorted := false
		for _, origin := range axis.origins {
			if origin == -1 {
				continue
			}
			if origin < 0 || origin >= axis.count || keep[origin] {
				return false, fmt.Errorf("Ungültige Excel-Zuordnung %d", origin)
			}
			keep[origin] = true
			if origin < previous {
				sorted = true
			}
			previous = origin
		}
		for i := axis.count - 1; i >= 0; i-- {
			if keep[i] {
				continue
			}
			var err error
			if axis.columns {
				col, _ := excelize.ColumnNumberToName(i + 1)
				err = f.RemoveCol(sheet, col)
			} else {
				err = f.RemoveRow(sheet, i+2)
			}
			if err != nil {
				return false, err
			}
			changed = true
		}
		if sorted {
			if axis.columns {
				return false, fmt.Errorf("Spaltenreihenfolge nicht unterstützt")
			}
			if err := sortWorksheetRows(f, sheet, keep, axis.origins); err != nil {
				return false, err
			}
			changed = true
		}
		for i := 0; i < len(axis.origins); {
			if axis.origins[i] != -1 {
				i++
				continue
			}
			first := i
			for i < len(axis.origins) && axis.origins[i] == -1 {
				i++
			}
			if i == len(axis.origins) {
				break
			} // Appending needs no shift.
			var err error
			if axis.columns {
				col, _ := excelize.ColumnNumberToName(first + 1)
				err = f.InsertCols(sheet, col, i-first)
			} else {
				err = f.InsertRows(sheet, first+2, i-first)
			}
			if err != nil {
				return false, err
			}
			changed = true
		}
	}
	return changed, nil
}

// Reorder from an immutable snapshot, keeping typed values and number formats.
// Excelize cannot safely translate arbitrary formulas during a sort.
func sortWorksheetRows(f *excelize.File, sheet string, keep []bool, order []int) error {
	rows, err := f.GetRows(sheet, excelize.Options{RawCellValue: true})
	if err != nil {
		return err
	}
	positions := make([]int, len(keep))
	next := 1
	for i, present := range keep {
		if present {
			positions[i] = next
			next++
		}
	}
	type cell struct {
		address string
		value   any
		style   int
	}
	var writes []cell
	dest := 0
	for _, origin := range order {
		if origin == -1 {
			continue
		}
		dest++
		src := positions[origin]
		if src == dest {
			continue
		}
		var from, to []string
		if src < len(rows) {
			from = rows[src]
		}
		if dest < len(rows) {
			to = rows[dest]
		}
		for i := 0; i < max(len(from), len(to)); i++ {
			source, _ := excelize.CoordinatesToCellName(i+1, src+1)
			target, _ := excelize.CoordinatesToCellName(i+1, dest+1)
			formula, err := f.GetCellFormula(sheet, source)
			if err != nil {
				return err
			}
			if formula != "" {
				return fmt.Errorf("Sortieren würde die Formel in %s verschieben. Bitte die Sortierung rückgängig machen.", source)
			}
			style, err := f.GetCellStyle(sheet, source)
			if err != nil {
				return err
			}
			var value any
			if i < len(from) && from[i] != "" {
				typ, err := f.GetCellType(sheet, source)
				if err != nil {
					return err
				}
				value = from[i]
				switch typ {
				case excelize.CellTypeBool:
					value, err = strconv.ParseBool(from[i])
				case excelize.CellTypeNumber, excelize.CellTypeUnset:
					value = json.Number(from[i])
				case excelize.CellTypeError:
					return fmt.Errorf("Excel-Fehlerwert in %s kann nicht sortiert werden", source)
				}
				if err != nil {
					return err
				}
			}
			writes = append(writes, cell{target, value, style})
		}
	}
	for _, c := range writes {
		if number, ok := c.value.(json.Number); ok {
			err = f.SetCellDefault(sheet, c.address, number.String())
		} else {
			err = f.SetCellValue(sheet, c.address, c.value)
		}
		if err != nil {
			return err
		}
		if err := f.SetCellStyle(sheet, c.address, c.address, c.style); err != nil {
			return err
		}
	}
	return nil
}
