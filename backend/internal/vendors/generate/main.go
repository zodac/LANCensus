// Command generate turns the IEEE's CSV files into the list that package vendors embeds. It isn't part of the program.
//
// Usage: generate <output.gz> <input.csv>...
package main

import (
	"compress/gzip"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strings"
)

// fewest is well below the real number (about 55,000), so that a cut-off download is noticed.
const fewest = 45_000

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "generate:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) < 2 {
		return errors.New("usage: generate <output.gz> <input.csv>")
	}
	names := map[string]string{}
	for _, path := range args[1:] {
		if err := read(path, names); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
	}
	if len(names) < fewest {
		return fmt.Errorf("only %d prefixes: is a download incomplete?", len(names))
	}
	output, err := os.Create(args[0]) // #nosec G304 G703 -- a developer's own argument
	if err != nil {
		return err
	}
	writer, err := gzip.NewWriterLevel(output, gzip.BestCompression)
	if err != nil {
		return err
	}
	for _, prefix := range slices.Sorted(maps.Keys(names)) {
		if _, err = fmt.Fprintf(writer, "%s\t%s\n", prefix, names[prefix]); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(os.Stdout, "%d prefixes\n", len(names))
	return errors.Join(err, writer.Close(), output.Close())
}

// read adds a file's prefixes. Its columns are the registry, the prefix in hexadecimal, the name and the address.
func read(path string, names map[string]string) error {
	file, err := os.Open(path) // #nosec G304 G703 -- a developer's own argument
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	reader := csv.NewReader(file)
	reader.LazyQuotes = true
	if _, err = reader.Read(); err != nil { // the heading
		return err
	}
	for {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if len(row) < 3 || len(row[1]) < 6 {
			return fmt.Errorf("unexpected row %q", row)
		}
		name := strings.Join(strings.Fields(row[2]), " ")
		if name == "" || name == "Private" || name == "IEEE Registration Authority" { // the last is split into smaller blocks
			continue
		}
		names[strings.ToLower(row[1])] = name
	}
}
