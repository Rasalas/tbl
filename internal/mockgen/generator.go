package mockgen

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/brianvoe/gofakeit/v7"
)

var header = []string{"Name", "Alter", "Stadt", "Beruf", "E-Mail"}

type Result struct {
	Rows  int
	Bytes int64
}

type CountConfig struct {
	Count     int
	Output    string
	Seed      int64
	Delimiter rune
	Profile   string
}

type SizeConfig struct {
	SizeMB       float64
	Output       string
	Seed         int64
	Delimiter    rune
	CheckEveryN  int
	BufferSizeMB int
	Profile      string
}

func DefaultCountOutput(count int) string {
	return fmt.Sprintf("mock-%d.csv", count)
}

func DefaultSizeOutput(sizeMB float64) string {
	return fmt.Sprintf("mock-%.0fmb.csv", sizeMB)
}

func GenerateCount(cfg CountConfig) (Result, error) {
	if cfg.Count < 1 {
		return Result{}, fmt.Errorf("count must be >= 1")
	}
	if cfg.Output == "" {
		cfg.Output = DefaultCountOutput(cfg.Count)
	}
	if cfg.Seed == 0 {
		cfg.Seed = time.Now().UnixNano()
	}
	if cfg.Delimiter == 0 {
		cfg.Delimiter = ';'
	}

	handle, err := newCSVHandle(cfg.Output, cfg.Delimiter, 1)
	if err != nil {
		return Result{}, err
	}
	defer handle.close()

	if err := handle.writer.Write(header); err != nil {
		return Result{}, fmt.Errorf("write header: %w", err)
	}

	provider, err := newRecordProvider(cfg.Seed, cfg.Profile)
	if err != nil {
		return Result{}, err
	}

	for i := 0; i < cfg.Count; i++ {
		if err := handle.writer.Write(provider.Next()); err != nil {
			return Result{}, fmt.Errorf("write row: %w", err)
		}
	}

	if err := handle.flush(); err != nil {
		return Result{}, err
	}

	return Result{Rows: cfg.Count, Bytes: handle.counter.n}, nil
}

func GenerateSize(cfg SizeConfig) (Result, error) {
	if cfg.SizeMB <= 0 {
		return Result{}, fmt.Errorf("size-mb must be > 0")
	}
	if cfg.Output == "" {
		cfg.Output = DefaultSizeOutput(cfg.SizeMB)
	}
	if cfg.Seed == 0 {
		cfg.Seed = time.Now().UnixNano()
	}
	if cfg.Delimiter == 0 {
		cfg.Delimiter = ';'
	}
	if cfg.CheckEveryN <= 0 {
		cfg.CheckEveryN = 512
	}
	if cfg.BufferSizeMB <= 0 {
		cfg.BufferSizeMB = 1
	}

	targetBytes := int64(cfg.SizeMB * 1024 * 1024)
	if targetBytes < 1 {
		targetBytes = 1
	}

	handle, err := newCSVHandle(cfg.Output, cfg.Delimiter, cfg.BufferSizeMB)
	if err != nil {
		return Result{}, err
	}
	defer handle.close()

	if err := handle.writer.Write(header); err != nil {
		return Result{}, fmt.Errorf("write header: %w", err)
	}

	provider, err := newRecordProvider(cfg.Seed, cfg.Profile)
	if err != nil {
		return Result{}, err
	}

	rows := 0
	for {
		if err := handle.writer.Write(provider.Next()); err != nil {
			return Result{}, fmt.Errorf("write row: %w", err)
		}
		rows++

		if rows%cfg.CheckEveryN == 0 {
			if err := handle.flush(); err != nil {
				return Result{}, err
			}
			if handle.counter.n >= targetBytes {
				break
			}
		}
	}

	if err := handle.flush(); err != nil {
		return Result{}, err
	}

	return Result{Rows: rows, Bytes: handle.counter.n}, nil
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (cw *countingWriter) Write(p []byte) (int, error) {
	n, err := cw.w.Write(p)
	cw.n += int64(n)
	return n, err
}

type csvHandle struct {
	file    *os.File
	counter *countingWriter
	buffer  *bufio.Writer
	writer  *csv.Writer
}

func newCSVHandle(output string, delimiter rune, bufferSizeMB int) (*csvHandle, error) {
	if err := ensureOutputDir(output); err != nil {
		return nil, err
	}

	file, err := os.Create(output)
	if err != nil {
		return nil, fmt.Errorf("create output file: %w", err)
	}

	counter := &countingWriter{w: file}
	buffer := bufio.NewWriterSize(counter, bufferSizeMB*1024*1024)
	writer := csv.NewWriter(buffer)
	writer.Comma = delimiter

	return &csvHandle{
		file:    file,
		counter: counter,
		buffer:  buffer,
		writer:  writer,
	}, nil
}

func (h *csvHandle) flush() error {
	h.writer.Flush()
	if err := h.writer.Error(); err != nil {
		return fmt.Errorf("flush csv writer: %w", err)
	}
	if err := h.buffer.Flush(); err != nil {
		return fmt.Errorf("flush buffer: %w", err)
	}
	return nil
}

func (h *csvHandle) close() {
	if h.file != nil {
		_ = h.file.Close()
	}
}

func ensureOutputDir(path string) error {
	dir := filepath.Dir(path)
	if dir == "" || dir == "." {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}
	return nil
}

type recordProvider interface {
	Next() []string
}

func newRecordProvider(seed int64, profile string) (recordProvider, error) {
	normalized := normalizeProfile(profile)
	switch normalized {
	case "faker", "en":
		return &fakerProvider{faker: newFaker(seed)}, nil
	case "de":
		return newGermanProvider(seed), nil
	default:
		return nil, fmt.Errorf("unknown profile '%s' (supported: faker|en|de)", profile)
	}
}

func normalizeProfile(profile string) string {
	p := strings.TrimSpace(strings.ToLower(profile))
	if p == "" {
		return "faker"
	}
	switch p {
	case "de-de", "deutsch", "german":
		return "de"
	default:
		return p
	}
}

type fakerProvider struct {
	faker *gofakeit.Faker
}

func (p *fakerProvider) Next() []string {
	return []string{
		p.faker.Name(),
		fmt.Sprintf("%d", p.faker.Number(18, 80)),
		p.faker.City(),
		p.faker.JobTitle(),
		fmt.Sprintf("user%d@example.com", p.faker.Number(1, 99999999)),
	}
}

func newFaker(seed int64) *gofakeit.Faker {
	if seed == 0 {
		return gofakeit.New(0)
	}
	return gofakeit.New(uint64(seed))
}

type germanProvider struct {
	rng       *rand.Rand
	firstDone bool
}

var germanFirstNames = []string{"Jörg", "Björn", "Günter", "Sören", "Märta", "Lena", "Käthe", "Özlem", "Ümit", "Franziska", "Lukas", "Mia"}
var germanLastNames = []string{"Müller", "Schröder", "Köhler", "Weiß", "Groß", "Jäger", "Bäcker", "Höfer", "Schäfer", "Löffler", "Krüger", "Meyer"}
var germanCities = []string{"München", "Köln", "Düsseldorf", "Würzburg", "Lübeck", "Göttingen", "Nürnberg", "Osnabrück", "Bielefeld", "Berlin"}
var germanJobs = []string{"Softwareentwickler", "Datenanalystin", "Projektleiter", "Bürokauffrau", "Produktmanager", "Netzwerkingenieur", "Qualitätsprüferin", "Systemadministrator"}

func newGermanProvider(seed int64) *germanProvider {
	if seed == 0 {
		seed = time.Now().UnixNano()
	}
	return &germanProvider{rng: rand.New(rand.NewSource(seed))}
}

func (p *germanProvider) Next() []string {
	if !p.firstDone {
		p.firstDone = true
		return []string{
			"Jörg Müller",
			"42",
			"Köln",
			"Qualitätsprüferin",
			germanEmail(p.rng, "Jörg", "Müller"),
		}
	}

	first := pickGerman(p.rng, germanFirstNames)
	last := pickGerman(p.rng, germanLastNames)
	age := 18 + p.rng.Intn(63)
	city := pickGerman(p.rng, germanCities)
	job := pickGerman(p.rng, germanJobs)
	email := germanEmail(p.rng, first, last)

	return []string{
		first + " " + last,
		fmt.Sprintf("%d", age),
		city,
		job,
		email,
	}
}

func pickGerman(rng *rand.Rand, items []string) string {
	return items[rng.Intn(len(items))]
}

func germanEmail(rng *rand.Rand, first, last string) string {
	local := slugGerman(first) + "." + slugGerman(last)
	if local == "." || local == "" {
		local = "user"
	}
	local = strings.Trim(local, ".")
	local = strings.ReplaceAll(local, "..", ".")
	suffix := fmt.Sprintf("%03d", rng.Intn(1000))
	return local + suffix + "@example.com"
}

func slugGerman(s string) string {
	mappings := map[rune]string{
		'ä': "ae",
		'ö': "oe",
		'ü': "ue",
		'ß': "ss",
		'Ä': "ae",
		'Ö': "oe",
		'Ü': "ue",
	}

	var b strings.Builder
	for _, r := range s {
		if repl, ok := mappings[r]; ok {
			b.WriteString(repl)
			continue
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToLower(r))
			continue
		}
		if r == ' ' || r == '-' || r == '_' || r == '.' {
			b.WriteRune('.')
		}
	}

	out := b.String()
	for strings.Contains(out, "..") {
		out = strings.ReplaceAll(out, "..", ".")
	}
	return strings.Trim(out, ".")
}
