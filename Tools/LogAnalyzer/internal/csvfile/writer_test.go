package csvfile_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"mosaic-log-analyzer/internal/csvfile"
	"mosaic-log-analyzer/internal/domain"
)

const previousContent = "previous content\n"

var byteOrderMark = []byte{0xEF, 0xBB, 0xBF}

func sampleTable() domain.CSVTable {
	return domain.CSVTable{
		Header: []string{"run_id", "display_name", "input_tokens"},
		Rows:   [][]string{{"r1", "baseline", "0"}, {"r2", "", ""}},
	}
}

func write(path string, table domain.CSVTable, overwrite bool) error {
	return csvfile.NewWriter().WriteCSV(context.Background(), path, table, overwrite)
}

func existingFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "runs.csv")
	if err := os.WriteFile(path, []byte(previousContent), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeNew writes table to a new file and returns the file's bytes.
func writeNew(t *testing.T, table domain.CSVTable) []byte {
	t.Helper()
	path := filepath.Join(t.TempDir(), "runs.csv")
	if err := write(path, table, false); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// readRecords parses the file with a standard CSV reader after the byte order mark.
func readRecords(t *testing.T, data []byte) [][]string {
	t.Helper()
	if !bytes.HasPrefix(data, byteOrderMark) {
		t.Fatalf("the file does not start with a byte order mark: %q", data)
	}
	records, err := csv.NewReader(bytes.NewReader(data[len(byteOrderMark):])).ReadAll()
	if err != nil {
		t.Fatalf("not a standard CSV table: %v\n%q", err, data)
	}
	return records
}

func TestWriteCSV_WritesByteOrderMarkHeaderAndRowsEndingInLF(t *testing.T) {
	data := writeNew(t, sampleTable())

	want := string(byteOrderMark) + "run_id,display_name,input_tokens\nr1,baseline,0\nr2,,\n"
	if string(data) != want {
		t.Errorf("file = %q\nwant %q", data, want)
	}
}

func TestWriteCSV_TableWithoutRows_WritesTheHeaderOnly(t *testing.T) {
	table := sampleTable()
	table.Rows = nil

	records := readRecords(t, writeNew(t, table))

	if !reflect.DeepEqual(records, [][]string{table.Header}) {
		t.Errorf("records = %q, want the header only", records)
	}
}

func TestWriteCSV_AwkwardText_ReadsBackUnchanged(t *testing.T) {
	cells := []string{
		"a,b", "a;b", `say "hi"`, `"quoted"`, "line one\nline two", "tab\tinside",
		" leading and trailing ", "\u00e9\u00fc\u010d \u65e5\u672c \U0001F600",
		"a=b", "x-y", "x@y", "'already quoted",
	}
	table := domain.CSVTable{Header: []string{"display_name", "group"}}
	for _, c := range cells {
		table.Rows = append(table.Rows, []string{c, c})
	}

	records := readRecords(t, writeNew(t, table))

	want := append([][]string{table.Header}, table.Rows...)
	if !reflect.DeepEqual(records, want) {
		t.Errorf("records = %q\nwant %q", records, want)
	}
}

// A spreadsheet reads a cell that begins like a formula as one.
func TestWriteCSV_CellThatBeginsLikeAFormula_GetsALeadingApostrophe(t *testing.T) {
	cells := []string{"=1+1", "+1", "-1", "@cmd", "\tx", "\rx", `=HYPERLINK("a","b")`}
	table := domain.CSVTable{Header: []string{"display_name", "group"}}
	for _, c := range cells {
		table.Rows = append(table.Rows, []string{c, "plain"}, []string{"plain", c})
	}

	records := readRecords(t, writeNew(t, table))

	if len(records) != 2*len(cells)+1 {
		t.Fatalf("%d records, want %d", len(records), 2*len(cells)+1)
	}
	for i, c := range cells {
		if got := records[2*i+1]; got[0] != "'"+c || got[1] != "plain" {
			t.Errorf("row of %q = %q, want the first cell prefixed with an apostrophe", c, got)
		}
		if got := records[2*i+2]; got[0] != "plain" || got[1] != "'"+c {
			t.Errorf("row of %q = %q, want the second cell prefixed with an apostrophe", c, got)
		}
	}
}

func TestWriteCSV_DoesNotChangeTheGivenTable(t *testing.T) {
	table := domain.CSVTable{Header: []string{"display_name"}, Rows: [][]string{{"=1"}}}

	writeNew(t, table)

	if table.Rows[0][0] != "=1" {
		t.Errorf("the caller's cell became %q", table.Rows[0][0])
	}
}

func TestWriteCSV_ExistingFileWithoutOverwriteIsRefusedAndUntouched(t *testing.T) {
	path := existingFile(t)

	err := write(path, sampleTable(), false)

	if !errors.Is(err, domain.ErrCSVFileExists) {
		t.Fatalf("err = %v, want ErrCSVFileExists", err)
	}
	if got, _ := os.ReadFile(path); string(got) != previousContent {
		t.Errorf("the refused write changed the file: %q", got)
	}
}

func TestWriteCSV_ExistingFileWithOverwriteIsReplaced(t *testing.T) {
	path := existingFile(t)

	if err := write(path, sampleTable(), true); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if records := readRecords(t, data); len(records) != 3 {
		t.Errorf("%d records after overwrite, want 3", len(records))
	}
}

// A second hard link keeps the old file object reachable: it changes if the writer
// rewrites the target in place, which would lose the old content on a failed write.
func TestWriteCSV_Overwrite_PutsANewFileAtThePathAndNeverRewritesTheOldOne(t *testing.T) {
	path := existingFile(t)
	other := filepath.Join(filepath.Dir(path), "other-link.csv")
	if err := os.Link(path, other); err != nil {
		t.Skipf("the filesystem cannot create hard links: %v", err)
	}

	if err := write(path, sampleTable(), true); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}

	if got, err := os.ReadFile(other); err != nil || string(got) != previousContent {
		t.Errorf("the old file was rewritten in place: %q, %v", got, err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if records := readRecords(t, data); len(records) != 3 {
		t.Errorf("%d records at the path, want the new table with 3", len(records))
	}
}

func TestWriteCSV_CreatesMissingParentDirectories(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out", "deeper", "runs.csv")

	if err := write(path, sampleTable(), false); err != nil {
		t.Fatalf("WriteCSV: %v", err)
	}
	if info, err := os.Stat(path); err != nil || info.Size() == 0 {
		t.Errorf("no file in the created directory: %v", err)
	}
}

func TestWriteCSV_LeavesNoOtherFileBehind(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runs.csv")

	first := write(path, sampleTable(), false)
	second := write(path, sampleTable(), false)

	if first != nil || !errors.Is(second, domain.ErrCSVFileExists) {
		t.Fatalf("errors = %v, %v; want written then refused", first, second)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "runs.csv" {
		t.Errorf("directory holds %d entries, want only runs.csv", len(entries))
	}
}

func TestWriteCSV_CancelledContextKeepsTheOldContent(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	path := existingFile(t)

	err := csvfile.NewWriter().WriteCSV(ctx, path, sampleTable(), true)

	if err == nil {
		t.Error("a cancelled context must return an error")
	}
	if got, _ := os.ReadFile(path); string(got) != previousContent {
		t.Errorf("a cancelled write changed the file: %q", got)
	}
}

func TestWriteCSV_PathBelowAFileReturnsAnErrorOtherThanExists(t *testing.T) {
	blocker := existingFile(t)

	err := write(filepath.Join(blocker, "runs.csv"), sampleTable(), false)

	if err == nil {
		t.Fatal("a path below a regular file cannot be written; want an error")
	}
	if errors.Is(err, domain.ErrCSVFileExists) {
		t.Errorf("err = %v; an I/O failure is not the exists error", err)
	}
	if got, _ := os.ReadFile(blocker); string(got) != previousContent {
		t.Errorf("the failed write changed the blocking file: %q", got)
	}
}

func TestWriteCSV_FailedReplaceKeepsTheTargetAndLeavesNoTemporaryFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "runs.csv")
	inside := filepath.Join(path, "keep")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inside, []byte(previousContent), 0o644); err != nil {
		t.Fatal(err)
	}

	err := write(path, sampleTable(), true)

	if err == nil {
		t.Fatal("a directory cannot be replaced by a file; want an error")
	}
	if got, _ := os.ReadFile(inside); string(got) != previousContent {
		t.Errorf("the failed write damaged the target: %q", got)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Errorf("directory holds %d entries, want only the target", len(entries))
	}
}
