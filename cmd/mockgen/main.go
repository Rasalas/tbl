package main

import (
	"flag"
	"fmt"
	"os"

	"tbl/internal/mockgen"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}

	subcmd := os.Args[1]
	switch subcmd {
	case "count":
		runCount(os.Args[2:])
	case "size":
		runSize(os.Args[2:])
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand: %s\n", subcmd)
		usage()
		os.Exit(2)
	}
}

func runCount(args []string) {
	fs := flag.NewFlagSet("count", flag.ExitOnError)
	count := fs.Int("count", 1000, "number of records")
	output := fs.String("output", "", "output csv path")
	seed := fs.Int64("seed", 0, "random seed (default: now)")
	profile := fs.String("profile", "faker", "data profile: faker|en|de")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	result, err := mockgen.GenerateCount(mockgen.CountConfig{
		Count:   *count,
		Output:  *output,
		Seed:    *seed,
		Profile: *profile,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	out := *output
	if out == "" {
		out = mockgen.DefaultCountOutput(*count)
	}
	fmt.Printf("Generated %d records and saved to %s (%d bytes)\n", result.Rows, out, result.Bytes)
}

func runSize(args []string) {
	fs := flag.NewFlagSet("size", flag.ExitOnError)
	sizeMB := fs.Float64("size-mb", 25.0, "target size in MB")
	output := fs.String("output", "", "output csv path")
	seed := fs.Int64("seed", 0, "random seed (default: now)")
	profile := fs.String("profile", "faker", "data profile: faker|en|de")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	result, err := mockgen.GenerateSize(mockgen.SizeConfig{
		SizeMB:  *sizeMB,
		Output:  *output,
		Seed:    *seed,
		Profile: *profile,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}

	out := *output
	if out == "" {
		out = mockgen.DefaultSizeOutput(*sizeMB)
	}
	fmt.Printf("Generated %d rows -> %s (%d bytes)\n", result.Rows, out, result.Bytes)
}

func usage() {
	fmt.Println("mockgen: generate mock CSV data")
	fmt.Println("")
	fmt.Println("Usage:")
	fmt.Println("  go run ./cmd/mockgen count --count 100000 --profile de --output doc/res/mock/mock-100000.csv")
	fmt.Println("  go run ./cmd/mockgen size --size-mb 50 --profile de --output doc/res/mock/mock-50mb.csv")
}
