package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

const previewSampleBytes = 64 * 1024
const previewRowLimit = 12

type ImportOptions struct {
	Delimiter       string `json:"delimiter"`
	CustomDelimiter string `json:"customDelimiter"`
	Encoding        string `json:"encoding"`
}

type ImportPreview struct {
	Path              string     `json:"path"`
	Format            string     `json:"format"`
	Rows              [][]string `json:"rows"`
	DetectedDelimiter string     `json:"detectedDelimiter"`
	SelectedDelimiter string     `json:"selectedDelimiter"`
	DetectedEncoding  string     `json:"detectedEncoding"`
	SelectedEncoding  string     `json:"selectedEncoding"`
}

func readTableFileWithOptions(path string, options ImportOptions) (TableDocument, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".csv":
		return readDelimitedFileWithOptions(path, FormatCSV, options, 0)
	case ".tsv":
		if options.Delimiter == "" {
			options.Delimiter = "tab"
		}
		return readDelimitedFileWithOptions(path, FormatTSV, options, 0)
	case ".txt":
		return readDelimitedFileWithOptions(path, FormatCSV, options, 0)
	default:
		return readTableFile(path)
	}
}

func previewTableFile(path string, options ImportOptions) (ImportPreview, error) {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".csv":
		return previewDelimitedFile(path, FormatCSV, options)
	case ".tsv":
		if options.Delimiter == "" {
			options.Delimiter = "tab"
		}
		return previewDelimitedFile(path, FormatTSV, options)
	case ".txt":
		return previewDelimitedFile(path, FormatCSV, options)
	default:
		return ImportPreview{}, fmt.Errorf("preview not supported for '%s'", ext)
	}
}

func previewDelimitedFile(path string, format TableFormat, options ImportOptions) (ImportPreview, error) {
	file, err := os.Open(path)
	if err != nil {
		return ImportPreview{}, fmt.Errorf("open file: %w", err)
	}
	defer file.Close()

	sample := make([]byte, previewSampleBytes+1)
	n, readErr := io.ReadFull(file, sample)
	if readErr != nil && readErr != io.EOF && readErr != io.ErrUnexpectedEOF {
		return ImportPreview{}, fmt.Errorf("read preview sample: %w", readErr)
	}

	if n > previewSampleBytes {
		// Avoid decoding a partial UTF-8 rune or truncating a quoted preview field.
		n = 0
		quoted := false
		for i, b := range sample[:previewSampleBytes] {
			if b == '"' {
				quoted = !quoted
			}
			if b == '\n' && !quoted {
				n = i + 1
			}
		}
		if n == 0 {
			return ImportPreview{Path: path, Format: string(format), Rows: [][]string{}}, nil
		}
	}
	decoded, encodingName, err := decodeImportBytes(sample[:n], options.Encoding)
	if err != nil {
		return ImportPreview{}, err
	}
	delimiter, delimiterLabel, err := resolveImportDelimiter(format, options, decoded)
	if err != nil {
		return ImportPreview{}, err
	}

	rows, err := parseDelimitedBytes(decoded, delimiter, previewRowLimit)
	if err != nil {
		return ImportPreview{}, err
	}

	return ImportPreview{
		Path:              path,
		Format:            string(format),
		Rows:              rows,
		DetectedDelimiter: delimiterLabel,
		SelectedDelimiter: delimiterLabel,
		DetectedEncoding:  encodingName,
		SelectedEncoding:  encodingName,
	}, nil
}

func readDelimitedFileWithOptions(path string, format TableFormat, options ImportOptions, maxRows int) (TableDocument, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return TableDocument{}, fmt.Errorf("read file: %w", err)
	}

	decoded, encodingName, err := decodeImportBytes(raw, options.Encoding)
	if err != nil {
		return TableDocument{}, err
	}
	delimiter, _, err := resolveImportDelimiter(format, options, decoded)
	if err != nil {
		return TableDocument{}, err
	}

	rows, err := parseDelimitedBytes(decoded, delimiter, maxRows)
	if err != nil {
		return TableDocument{}, err
	}

	return TableDocument{
		Data:      rows,
		Format:    format,
		Delimiter: delimiter,
		Encoding:  encodingName,
		CRLF:      bytes.Contains(decoded, []byte("\r\n")),
	}, nil
}

func parseDelimitedBytes(content []byte, delimiter rune, maxRows int) ([][]string, error) {
	reader := csv.NewReader(bytes.NewReader(content))
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = false

	rows := make([][]string, 0, 1024)
	for {
		record, err := reader.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("parse delimited file: %w", err)
		}
		rows = append(rows, record)
		if maxRows > 0 && len(rows) >= maxRows {
			break
		}
	}

	return rows, nil
}

func decodeImportBytes(raw []byte, requestedEncoding string) ([]byte, string, error) {
	encodingName := normalizeImportEncoding(requestedEncoding)
	if encodingName == "" {
		if requestedEncoding != "" && !strings.EqualFold(requestedEncoding, "auto") {
			return nil, "", fmt.Errorf("Unbekannte Zeichenkodierung %q", requestedEncoding)
		}
		encodingName = detectImportEncoding(raw)
	}
	if encodingName == "utf-8" || encodingName == "utf-8-bom" {
		if !utf8.Valid(raw) {
			return nil, "", fmt.Errorf("Ungültiges UTF-8. Bitte die passende Zeichenkodierung auswählen.")
		}
		if detectImportEncoding(raw) == "utf-8-bom" {
			encodingName = "utf-8-bom"
		}
	}

	switch encodingName {
	case "utf-8":
		return bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}), "utf-8", nil
	case "utf-8-bom":
		return bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF}), "utf-8-bom", nil
	case "windows-1252":
		decoded, err := charmap.Windows1252.NewDecoder().Bytes(raw)
		if err != nil {
			return nil, "", fmt.Errorf("decode windows-1252: %w", err)
		}
		return decoded, "windows-1252", nil
	case "iso-8859-1":
		decoded, err := charmap.ISO8859_1.NewDecoder().Bytes(raw)
		if err != nil {
			return nil, "", fmt.Errorf("decode iso-8859-1: %w", err)
		}
		return decoded, "iso-8859-1", nil
	default:
		return nil, "", fmt.Errorf("unsupported encoding '%s'", requestedEncoding)
	}
}

func detectImportEncoding(raw []byte) string {
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		return "utf-8-bom"
	}
	return "utf-8"
}

func normalizeImportEncoding(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "auto":
		return ""
	case "utf-8", "utf8":
		return "utf-8"
	case "utf-8-bom", "utf8-bom", "utf-8 with bom":
		return "utf-8-bom"
	case "windows-1252", "cp1252", "win1252":
		return "windows-1252"
	case "iso-8859-1", "latin1", "iso8859-1":
		return "iso-8859-1"
	default:
		return ""
	}
}

func resolveImportDelimiter(format TableFormat, options ImportOptions, sample []byte) (rune, string, error) {
	switch strings.ToLower(strings.TrimSpace(options.Delimiter)) {
	case "", "auto":
		if format == FormatTSV {
			return '\t', "tab", nil
		}
		detected := detectDelimiter(sample)
		return detected, delimiterLabel(detected), nil
	case ",":
		return ',', ",", nil
	case ";":
		return ';', ";", nil
	case "tab":
		return '\t', "tab", nil
	case "custom":
		runes := []rune(options.CustomDelimiter)
		if len(runes) != 1 {
			return 0, "", fmt.Errorf("custom delimiter must be exactly one character")
		}
		return runes[0], string(runes[0]), nil
	default:
		runes := []rune(options.Delimiter)
		if len(runes) == 1 {
			return runes[0], string(runes[0]), nil
		}
		return 0, "", fmt.Errorf("unsupported delimiter '%s'", options.Delimiter)
	}
}

func delimiterLabel(delimiter rune) string {
	switch delimiter {
	case '\t':
		return "tab"
	case 0:
		return "auto"
	default:
		return string(delimiter)
	}
}
