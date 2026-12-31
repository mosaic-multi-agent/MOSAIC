// Package csvfile is the I/O adapter that writes the CSV export of subagent
// dispatches.
package csvfile

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"mosaic-log-analyzer/internal/domain"
)

// byteOrderMark makes spreadsheets read the file as UTF-8.
const byteOrderMark = "\uFEFF"

// formulaStarts are the first characters that make a spreadsheet read a cell as a
// formula.
const formulaStarts = "=+-@\t\r"

// Writer implements domain.CSVFileWriter.
type Writer struct{}

// NewWriter returns a Writer.
func NewWriter() *Writer { return &Writer{} }

// WriteCSV implements domain.CSVFileWriter.
func (w *Writer) WriteCSV(ctx context.Context, path string, table domain.CSVTable, overwrite bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !overwrite {
		if _, err := os.Lstat(path); err == nil {
			return fmt.Errorf("%s: %w", path, domain.ErrCSVFileExists)
		}
	}
	data, err := encode(table)
	if err != nil {
		return fmt.Errorf("encode CSV: %w", err)
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create CSV directory: %w", err)
	}
	tmp, err := writeTemp(dir, data)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	return publish(tmp, path, overwrite)
}

// encode renders the header and rows with a leading byte order mark. The given
// table is not changed.
func encode(table domain.CSVTable) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString(byteOrderMark)
	w := csv.NewWriter(&buf)
	for _, record := range append([][]string{table.Header}, table.Rows...) {
		if err := w.Write(guardFormulas(record)); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// guardFormulas returns a copy of record in which a cell that begins like a
// formula has a leading apostrophe.
func guardFormulas(record []string) []string {
	guarded := make([]string, len(record))
	for i, cell := range record {
		if cell != "" && strings.IndexByte(formulaStarts, cell[0]) >= 0 {
			cell = "'" + cell
		}
		guarded[i] = cell
	}
	return guarded
}

// writeTemp writes data to a new temporary file in dir and returns its name.
func writeTemp(dir string, data []byte) (string, error) {
	f, err := os.CreateTemp(dir, ".csv-*.tmp")
	if err != nil {
		return "", fmt.Errorf("create temporary CSV file: %w", err)
	}
	name := f.Name()
	_, werr := f.Write(data)
	cerr := f.Close()
	if err := errors.Join(werr, cerr); err != nil {
		os.Remove(name)
		return "", fmt.Errorf("write CSV file: %w", err)
	}
	return name, nil
}

// publish moves the finished temporary file to path. Without overwrite it never
// replaces an existing file, even one that appeared since the first check.
func publish(tmp, path string, overwrite bool) error {
	if overwrite {
		if err := os.Rename(tmp, path); err != nil {
			return fmt.Errorf("replace CSV file: %w", err)
		}
		return nil
	}
	if err := os.Link(tmp, path); err == nil {
		return nil
	}
	if _, statErr := os.Lstat(path); statErr == nil {
		return fmt.Errorf("%s: %w", path, domain.ErrCSVFileExists)
	}
	// The filesystem cannot hard-link; the existence check above still holds.
	if err := os.Rename(tmp, path); err != nil {
		return fmt.Errorf("write CSV file: %w", err)
	}
	return nil
}

var _ domain.CSVFileWriter = (*Writer)(nil)
