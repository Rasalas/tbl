package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/transform"
)

type TableFormat string

const (
	FormatCSV  TableFormat = "csv"
	FormatTSV  TableFormat = "tsv"
	FormatJSON TableFormat = "json"
	FormatXLSX TableFormat = "xlsx"
)

type TableDocument struct {
	Data          [][]string
	Format        TableFormat
	Delimiter     rune
	Encoding      string
	Sheet         string
	Sheets        []string
	JSONMeta      *JSONMetadata
	Workbook      []byte
	RowOrigins    []int
	ColumnOrigins []int
	CRLF          bool
}

type JSONContainerKind string

const (
	JSONContainerObjectArray JSONContainerKind = "object-array"
	JSONContainerArrayRows   JSONContainerKind = "array-rows"
	JSONContainerColumnsRows JSONContainerKind = "columns-rows"
)

type JSONValueKind string

const (
	JSONValueMissing JSONValueKind = "missing"
	JSONValueString  JSONValueKind = "string"
	JSONValueNumber  JSONValueKind = "number"
	JSONValueBool    JSONValueKind = "bool"
	JSONValueNull    JSONValueKind = "null"
	JSONValueObject  JSONValueKind = "object"
	JSONValueArray   JSONValueKind = "array"
)

type JSONCellMeta struct {
	Kind     JSONValueKind
	Present  bool
	Original string
}

type JSONMetadata struct {
	Container JSONContainerKind
	Cells     [][]JSONCellMeta
	Extra     map[string]any
	Columns   []JSONCellMeta
}

func readTableFile(path string) (TableDocument, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".csv":
		return readDelimitedFile(path, FormatCSV, 0)
	case ".tsv":
		return readDelimitedFile(path, FormatTSV, '\t')
	case ".txt":
		return readDelimitedFile(path, FormatCSV, 0)
	case ".json":
		return readJSONFile(path)
	case ".xlsx":
		return readXLSXFile(path)
	default:
		return TableDocument{}, fmt.Errorf("unsupported file format '%s'. Supported: .csv, .tsv, .txt, .json, .xlsx", ext)
	}
}

func writeTableFileAtomic(path string, doc TableDocument) error {
	_, err := persistTableFile(path, doc, nil)
	return err
}

// Validate and completely close the new document before replacing anything.
// Never move the original aside or delete a user-owned backup on failure.
func persistTableFile(path string, doc TableDocument, check func() error) (TableDocument, error) {
	if link, err := os.Lstat(path); err == nil && link.Mode()&os.ModeSymlink != 0 {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil {
			return doc, err
		}
		path = resolved
	}
	info, err := os.Stat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return doc, err
	}
	if info != nil && !info.Mode().IsRegular() {
		return doc, errors.New("Ziel ist keine reguläre Datei")
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tbl-*"+filepath.Ext(path))
	if err != nil {
		return doc, fmt.Errorf("create temp file: %w", err)
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Close(); err != nil {
		return doc, err
	}
	if err := writeTableFile(name, doc); err != nil {
		return doc, err
	}
	// A subsequent edit must use the types and workbook from the actual output.
	switch doc.Format {
	case FormatXLSX:
		doc, err = readXLSXSheet(name, doc.Sheet)
	case FormatJSON:
		doc, err = readJSONFile(name)
	}
	if err != nil {
		return doc, err
	}
	if info != nil {
		if err := os.Chmod(name, info.Mode().Perm()); err != nil {
			return doc, err
		}
	}
	if check != nil {
		if err := check(); err != nil {
			return doc, err
		}
	}
	if err := os.Rename(name, path); err != nil {
		return doc, fmt.Errorf("replace file: %w", err)
	}
	return doc, nil
}

func writeTableFile(path string, doc TableDocument) error {
	if doc.Format == "" {
		doc.Format = detectFormatFromExt(path)
	}

	switch doc.Format {
	case FormatCSV, FormatTSV:
		if doc.Delimiter == 0 {
			doc.Delimiter = ','
			if doc.Format == FormatTSV {
				doc.Delimiter = '\t'
			}
		}
		return writeDelimitedFile(path, doc)
	case FormatJSON:
		return writeJSONFile(path, doc)
	case FormatXLSX:
		return writeXLSXFile(path, doc)
	default:
		return fmt.Errorf("unsupported format '%s'", doc.Format)
	}
}

func detectFormatFromExt(path string) TableFormat {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".csv", ".txt":
		return FormatCSV
	case ".tsv":
		return FormatTSV
	case ".json":
		return FormatJSON
	case ".xlsx":
		return FormatXLSX
	default:
		return ""
	}
}

func readDelimitedFile(path string, format TableFormat, delimiter rune) (TableDocument, error) {
	options := ImportOptions{}
	if delimiter == 0 {
		options.Delimiter = "auto"
	} else {
		options.Delimiter = delimiterLabel(delimiter)
		if delimiter != ',' && delimiter != ';' && delimiter != '\t' {
			options.Delimiter = "custom"
			options.CustomDelimiter = string(delimiter)
		}
	}
	return readDelimitedFileWithOptions(path, format, options, 0)
}

func writeDelimitedFile(path string, doc TableDocument) (err error) {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create file: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	var output io.Writer = file
	var encoder *transform.Writer
	switch doc.Encoding {
	case "", "utf-8":
	case "utf-8-bom":
		if _, err := file.Write([]byte{0xef, 0xbb, 0xbf}); err != nil {
			return err
		}
	case "windows-1252":
		encoder = transform.NewWriter(file, charmap.Windows1252.NewEncoder())
	case "iso-8859-1":
		encoder = transform.NewWriter(file, charmap.ISO8859_1.NewEncoder())
	default:
		return fmt.Errorf("unsupported encoding %q", doc.Encoding)
	}
	if encoder != nil {
		output = encoder
		defer func() { err = errors.Join(err, encoder.Close()) }()
	}
	writer := csv.NewWriter(output)
	writer.Comma = doc.Delimiter
	writer.UseCRLF = doc.CRLF
	for _, row := range doc.Data {
		// encoding/csv skips blank lines on read. Quote a single empty field.
		if len(row) == 1 && row[0] == "" {
			writer.Flush()
			if err := writer.Error(); err != nil {
				return err
			}
			line := "\"\"\n"
			if doc.CRLF {
				line = "\"\"\r\n"
			}
			if _, err := io.WriteString(output, line); err != nil {
				return err
			}
		} else if err := writer.Write(row); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func detectDelimiter(content []byte) rune {
	// Prefer a consistent record width. Decimal commas and quoted punctuation
	// in the body must not outweigh the separator in the header.
	sample := content[:min(len(content), 8192)]
	best, bestScore := ',', 0
	for _, sep := range []rune{',', ';', '\t'} {
		reader := csv.NewReader(bytes.NewReader(sample))
		reader.Comma = sep
		reader.FieldsPerRecord = -1
		header, err := reader.Read()
		if err != nil || len(header) < 2 {
			continue
		}
		score := len(header)
		for i := 0; i < 20; i++ {
			record, err := reader.Read()
			if err != nil {
				break
			}
			if len(record) == len(header) {
				score += 100
			}
		}
		if score > bestScore {
			best, bestScore = sep, score
		}
	}
	return best
}

func readJSONFile(path string) (TableDocument, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return TableDocument{}, fmt.Errorf("read json: %w", err)
	}

	if !utf8.Valid(content) {
		return TableDocument{}, errors.New("JSON enthält ungültiges UTF-8")
	}
	var payload any
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	if err := decoder.Decode(&payload); err != nil {
		return TableDocument{}, fmt.Errorf("parse json: %w", err)
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		return TableDocument{}, errors.New("Unerwartete Daten nach dem JSON-Dokument")
	}
	table, meta, err := jsonToTable(payload)
	if err != nil {
		return TableDocument{}, err
	}

	return TableDocument{Data: table, Format: FormatJSON, JSONMeta: meta}, nil
}

func jsonToTable(payload any) ([][]string, *JSONMetadata, error) {
	switch v := payload.(type) {
	case []any:
		if len(v) == 0 {
			return [][]string{}, &JSONMetadata{Container: JSONContainerArrayRows}, nil
		}
		switch v[0].(type) {
		case map[string]any:
			return jsonObjectsToTable(v)
		case []any:
			return jsonArraysToTable(v)
		default:
			return nil, nil, errors.New("json array must contain objects or arrays")
		}
	case map[string]any:
		columnsRaw, hasCols := v["columns"]
		rowsRaw, hasRows := v["rows"]
		if !hasCols || !hasRows {
			return nil, nil, errors.New("json object must contain 'columns' and 'rows'")
		}

		columnsAny, ok := columnsRaw.([]any)
		if !ok {
			return nil, nil, errors.New("json 'columns' must be an array")
		}
		rowsAny, ok := rowsRaw.([]any)
		if !ok {
			return nil, nil, errors.New("json 'rows' must be an array")
		}

		headers := make([]string, len(columnsAny))
		for i, col := range columnsAny {
			headers[i] = jsonValueToString(col)
		}

		table := make([][]string, 0, len(rowsAny)+1)
		table = append(table, headers)
		meta := &JSONMetadata{
			Container: JSONContainerColumnsRows,
			Cells:     make([][]JSONCellMeta, len(rowsAny)),
		}
		meta.Extra = make(map[string]any)
		for k, x := range v {
			if k != "columns" && k != "rows" {
				meta.Extra[k] = x
			}
		}
		for _, column := range columnsAny {
			meta.Columns = append(meta.Columns, buildJSONCellMeta(column, true))
		}
		for _, rowAny := range rowsAny {
			arr, ok := rowAny.([]any)
			if !ok {
				return nil, nil, errors.New("json 'rows' entries must be arrays")
			}
			row := make([]string, len(arr))
			if len(arr) > len(headers) {
				return nil, nil, errors.New("JSON-Zeile enthält mehr Werte als Spalten")
			}
			rowMeta := make([]JSONCellMeta, len(headers))
			for i, cell := range arr {
				row[i] = jsonValueToString(cell)
				rowMeta[i] = buildJSONCellMeta(cell, true)
			}
			for i := len(arr); i < len(rowMeta); i++ {
				rowMeta[i] = JSONCellMeta{Kind: JSONValueMissing, Present: false, Original: ""}
			}
			table = append(table, row)
			meta.Cells[len(table)-2] = rowMeta
		}
		return table, meta, nil
	default:
		return nil, nil, errors.New("unsupported json structure")
	}
}

func jsonObjectsToTable(items []any) ([][]string, *JSONMetadata, error) {
	keysSet := make(map[string]struct{})
	for _, item := range items {
		obj, ok := item.(map[string]any)
		if !ok {
			return nil, nil, errors.New("mixed json array types are not supported")
		}
		for k := range obj {
			keysSet[k] = struct{}{}
		}
	}

	keys := make([]string, 0, len(keysSet))
	for k := range keysSet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	table := make([][]string, 0, len(items)+1)
	table = append(table, keys)
	meta := &JSONMetadata{
		Container: JSONContainerObjectArray,
		Cells:     make([][]JSONCellMeta, len(items)),
	}

	for rowIndex, item := range items {
		obj := item.(map[string]any)
		row := make([]string, len(keys))
		rowMeta := make([]JSONCellMeta, len(keys))
		for i, key := range keys {
			value, exists := obj[key]
			row[i] = jsonValueToString(value)
			rowMeta[i] = buildJSONCellMeta(value, exists)
		}
		table = append(table, row)
		meta.Cells[rowIndex] = rowMeta
	}

	return table, meta, nil
}

func jsonArraysToTable(items []any) ([][]string, *JSONMetadata, error) {
	maxCols := 0
	rows := make([][]string, 0, len(items))
	metaRows := make([][]JSONCellMeta, len(items))

	for rowIndex, item := range items {
		arr, ok := item.([]any)
		if !ok {
			return nil, nil, errors.New("mixed json array types are not supported")
		}
		row := make([]string, len(arr))
		rowMeta := make([]JSONCellMeta, len(arr))
		for i, cell := range arr {
			row[i] = jsonValueToString(cell)
			rowMeta[i] = buildJSONCellMeta(cell, true)
		}
		if len(row) > maxCols {
			maxCols = len(row)
		}
		rows = append(rows, row)
		metaRows[rowIndex] = rowMeta
	}

	headers := make([]string, maxCols)
	for i := range headers {
		headers[i] = fmt.Sprintf("col_%d", i+1)
	}

	table := make([][]string, 0, len(rows)+1)
	table = append(table, headers)
	table = append(table, rows...)
	meta := &JSONMetadata{
		Container: JSONContainerArrayRows,
		Cells:     make([][]JSONCellMeta, len(metaRows)),
	}
	for rowIndex, rowMeta := range metaRows {
		padded := make([]JSONCellMeta, maxCols)
		copy(padded, rowMeta)
		for i := len(rowMeta); i < maxCols; i++ {
			padded[i] = JSONCellMeta{Kind: JSONValueMissing, Present: false, Original: ""}
		}
		meta.Cells[rowIndex] = padded
	}
	return table, meta, nil
}

func jsonValueToString(v any) string {
	if v == nil {
		return ""
	}
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case bool:
		if x {
			return "true"
		}
		return "false"
	default:
		b, err := json.Marshal(x)
		if err != nil {
			return fmt.Sprint(x)
		}
		return string(b)
	}
}

func buildJSONCellMeta(value any, present bool) JSONCellMeta {
	meta := JSONCellMeta{
		Present:  present,
		Original: jsonValueToString(value),
	}
	if !present {
		meta.Kind = JSONValueMissing
		return meta
	}
	switch value.(type) {
	case nil:
		meta.Kind = JSONValueNull
	case string:
		meta.Kind = JSONValueString
	case json.Number:
		meta.Kind = JSONValueNumber
	case bool:
		meta.Kind = JSONValueBool
	case []any:
		meta.Kind = JSONValueArray
	case map[string]any:
		meta.Kind = JSONValueObject
	default:
		meta.Kind = JSONValueString
	}
	return meta
}

func marshalJSONTable(doc TableDocument) ([]byte, error) {
	data := doc.Data
	headers := data[0]
	rows := data[1:]
	meta := doc.JSONMeta
	if (meta == nil && hasNonEmptyHeader(headers)) || (meta != nil && meta.Container == JSONContainerObjectArray) {
		seen := map[string]bool{}
		for i, key := range headers {
			if meta == nil && key == "" {
				key = fmt.Sprintf("col_%d", i+1)
			}
			if seen[key] {
				return nil, fmt.Errorf("Doppelter JSON-Spaltenname %q", key)
			}
			seen[key] = true
		}
		if maxColumns(rows) > len(headers) {
			return nil, errors.New("Nicht alle JSON-Spalten haben Namen")
		}
	}
	if meta == nil {
		if hasNonEmptyHeader(headers) {
			result := make([]map[string]string, 0, len(rows))
			for _, row := range rows {
				obj := make(map[string]string, len(headers))
				for i, header := range headers {
					key := header
					if key == "" {
						key = fmt.Sprintf("col_%d", i+1)
					}
					if i < len(row) {
						obj[key] = row[i]
					} else {
						obj[key] = ""
					}
				}
				result = append(result, obj)
			}
			return json.MarshalIndent(result, "", "  ")
		}
		return json.MarshalIndent(data, "", "  ")
	}

	switch meta.Container {
	case JSONContainerObjectArray:
		result := make([]map[string]any, 0, len(rows))
		for rowIndex, row := range rows {
			obj := make(map[string]any, len(headers))
			for colIndex, header := range headers {
				key := header

				value := ""
				if colIndex < len(row) {
					value = row[colIndex]
				}
				cellMeta := jsonCellMetaAt(meta, rowIndex, colIndex)
				if !cellMeta.Present && value == cellMeta.Original {
					continue
				}
				obj[key] = parseJSONCellValue(value, cellMeta)
			}
			result = append(result, obj)
		}
		return json.MarshalIndent(result, "", "  ")
	case JSONContainerColumnsRows, JSONContainerArrayRows:
		matrix := make([][]any, 0, len(rows))
		for ri, row := range rows {
			result := make([]any, len(row))
			for ci, value := range row {
				result[ci] = parseJSONCellValue(value, jsonCellMetaAt(meta, ri, ci))
			}
			matrix = append(matrix, result)
		}
		if meta.Container == JSONContainerArrayRows {
			return json.MarshalIndent(matrix, "", "  ")
		}
		columns := make([]any, len(headers))
		for i, name := range headers {
			columns[i] = name
			if i < len(meta.Columns) && meta.Columns[i].Original == name {
				columns[i] = parseJSONCellValue(name, meta.Columns[i])
			}
		}
		payload := map[string]any{"columns": columns, "rows": matrix}
		for k, v := range meta.Extra {
			payload[k] = v
		}
		return json.MarshalIndent(payload, "", "  ")
	default:
		return json.MarshalIndent(data, "", "  ")
	}
}

func jsonCellMetaAt(meta *JSONMetadata, rowIndex, colIndex int) JSONCellMeta {
	if meta == nil || rowIndex < 0 || rowIndex >= len(meta.Cells) {
		return JSONCellMeta{Kind: JSONValueMissing, Present: false, Original: ""}
	}
	row := meta.Cells[rowIndex]
	if colIndex < 0 || colIndex >= len(row) {
		return JSONCellMeta{Kind: JSONValueMissing, Present: false, Original: ""}
	}
	return row[colIndex]
}

func parseJSONCellValue(value string, meta JSONCellMeta) any {
	switch meta.Kind {
	case JSONValueString:
		return value
	case JSONValueNumber:
		if parsed, ok := parseJSONNumber(value); ok {
			return parsed
		}
		return value
	case JSONValueBool:
		if parsed, ok := parseJSONBool(value); ok {
			return parsed
		}
		return value
	case JSONValueNull:
		if strings.TrimSpace(value) == "" || strings.EqualFold(strings.TrimSpace(value), "null") {
			return nil
		}
		return inferJSONValueFromString(value)
	case JSONValueObject, JSONValueArray:
		if parsed, ok := parseStructuredJSON(value, meta.Kind); ok {
			return parsed
		}
		return value
	case JSONValueMissing:
		if value == meta.Original {
			return ""
		}
		return inferJSONValueFromString(value)
	default:
		return inferJSONValueFromString(value)
	}
}

func parseJSONNumber(value string) (any, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", false
	}
	var parsed any
	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.UseNumber()
	if err := decoder.Decode(&parsed); err != nil {
		return nil, false
	}
	if decoder.Decode(new(any)) != io.EOF {
		return nil, false
	}
	if _, ok := parsed.(json.Number); !ok {
		return nil, false
	}
	return parsed, true
}

func parseJSONBool(value string) (bool, bool) {
	switch strings.TrimSpace(strings.ToLower(value)) {
	case "true":
		return true, true
	case "false":
		return false, true
	default:
		return false, false
	}
}

func parseStructuredJSON(value string, kind JSONValueKind) (any, bool) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return "", false
	}
	var parsed any
	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.UseNumber()
	if err := decoder.Decode(&parsed); err != nil || decoder.Decode(new(any)) != io.EOF {
		return nil, false
	}
	switch kind {
	case JSONValueObject:
		_, ok := parsed.(map[string]any)
		return parsed, ok
	case JSONValueArray:
		_, ok := parsed.([]any)
		return parsed, ok
	default:
		return nil, false
	}
}

func inferJSONValueFromString(value string) any {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return value
	}
	var parsed any
	decoder := json.NewDecoder(strings.NewReader(trimmed))
	decoder.UseNumber()
	if err := decoder.Decode(&parsed); err == nil {
		if decoder.Decode(new(any)) == io.EOF {
			switch parsed.(type) {
			case nil, bool, json.Number, []any, map[string]any:
				return parsed
			}
		}
	}
	return value
}

func writeJSONFile(path string, doc TableDocument) error {
	var output []byte
	var err error
	data := doc.Data

	if len(data) == 0 {
		output = []byte("[]\n")
	} else {
		output, err = marshalJSONTable(doc)
		if err != nil {
			return fmt.Errorf("marshal json: %w", err)
		}
		output = append(output, '\n')
	}

	if err := os.WriteFile(path, output, 0o644); err != nil {
		return fmt.Errorf("write json: %w", err)
	}
	return nil
}

func hasNonEmptyHeader(headers []string) bool {
	for _, h := range headers {
		if strings.TrimSpace(h) != "" {
			return true
		}
	}
	return false
}
