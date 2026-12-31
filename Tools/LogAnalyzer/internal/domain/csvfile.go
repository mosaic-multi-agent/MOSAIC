package domain

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
)

// CSVFileSuffix is the required extension of a CSV export file.
const CSVFileSuffix = ".csv"

// IsCSVFileName reports whether the base name ends in ".csv" (any case) and is
// longer than the suffix.
func IsCSVFileName(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	return len(base) > len(CSVFileSuffix) && strings.HasSuffix(base, CSVFileSuffix)
}

// ErrCSVFileExists is returned (wrapped or not; test with errors.Is) when the
// target exists and overwrite is false.
var ErrCSVFileExists = errors.New("CSV file already exists")

// CSVTable is a header and rows of cells; every row has len(Header) cells.
type CSVTable struct {
	Header []string
	Rows   [][]string
}

// CSVFileWriter writes a CSV export file.
type CSVFileWriter interface {
	// WriteCSV writes the table to path and creates missing parent directories.
	// When path exists and overwrite is false it returns an error matching
	// ErrCSVFileExists and leaves the file untouched. On any error path holds its
	// previous content or nothing.
	WriteCSV(ctx context.Context, path string, table CSVTable, overwrite bool) error
}
