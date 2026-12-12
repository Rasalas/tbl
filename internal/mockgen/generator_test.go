package mockgen

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateCount(t *testing.T) {
	output := filepath.Join(t.TempDir(), "count.csv")
	res, err := GenerateCount(CountConfig{
		Count:  25,
		Output: output,
		Seed:   123,
	})
	if err != nil {
		t.Fatalf("GenerateCount failed: %v", err)
	}
	if res.Rows != 25 {
		t.Fatalf("expected 25 rows, got %d", res.Rows)
	}

	f, err := os.Open(output)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer f.Close()

	recs, err := csv.NewReader(f).ReadAll()
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	if len(recs) != 26 {
		t.Fatalf("expected 26 csv lines incl header, got %d", len(recs))
	}
}

func TestGenerateCountGermanProfileContainsUmlauts(t *testing.T) {
	output := filepath.Join(t.TempDir(), "count-de.csv")
	_, err := GenerateCount(CountConfig{
		Count:   40,
		Output:  output,
		Seed:    123,
		Profile: "de",
	})
	if err != nil {
		t.Fatalf("GenerateCount failed: %v", err)
	}

	f, err := os.Open(output)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer f.Close()

	reader := csv.NewReader(f)
	reader.Comma = ';'
	recs, err := reader.ReadAll()
	if err != nil {
		t.Fatalf("read csv: %v", err)
	}
	if len(recs) < 2 {
		t.Fatalf("expected data rows, got %d", len(recs))
	}

	hasUmlaut := false
	for _, row := range recs[1:] {
		if len(row) < 5 {
			t.Fatalf("expected 5 columns, got %d", len(row))
		}
		if strings.ContainsAny(row[0]+row[2]+row[3], "äöüÄÖÜß") {
			hasUmlaut = true
		}
		for _, r := range row[4] {
			if r > 127 {
				t.Fatalf("email must stay ASCII-safe, got %q", row[4])
			}
		}
	}
	if !hasUmlaut {
		t.Fatalf("expected at least one umlaut in generated DE profile rows")
	}
}

func TestGenerateSize(t *testing.T) {
	output := filepath.Join(t.TempDir(), "size.csv")
	sizeMB := 0.2
	res, err := GenerateSize(SizeConfig{
		SizeMB: sizeMB,
		Output: output,
		Seed:   123,
	})
	if err != nil {
		t.Fatalf("GenerateSize failed: %v", err)
	}
	if res.Rows <= 0 {
		t.Fatalf("expected generated rows > 0, got %d", res.Rows)
	}

	info, err := os.Stat(output)
	if err != nil {
		t.Fatalf("stat output: %v", err)
	}
	target := int64(sizeMB * float64(1024*1024))
	if info.Size() < target {
		t.Fatalf("expected file >= %d bytes, got %d", target, info.Size())
	}
}

func TestGenerateCountUnknownProfile(t *testing.T) {
	output := filepath.Join(t.TempDir(), "count-unknown.csv")
	_, err := GenerateCount(CountConfig{
		Count:   10,
		Output:  output,
		Seed:    123,
		Profile: "unknown",
	})
	if err == nil {
		t.Fatalf("expected error for unknown profile")
	}
}

func TestMockEmailUsesExampleDomain(t *testing.T) {
	for _, profile := range []string{"de", "en", "faker"} {
		provider, err := newRecordProvider(123, profile)
		if err != nil {
			t.Fatal(err)
		}
		for range 100 {
			if email := provider.Next()[4]; !strings.HasSuffix(email, "@example.com") {
				t.Fatalf("profile %s produced a non-example address", profile)
			}
		}
	}
}
