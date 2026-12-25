package savedsuite

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"hash/crc32"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"

	"mosaic-agent-test/internal/domain"
)

// A saved suite folder holds the manifest and the record file it names. The
// record file has one checksummed line per finished repetition and only grows.
// Dropping repetitions writes a new record file and then replaces the manifest,
// so that both change in one step.
const (
	manifestName   = "suite.json"
	lockName       = "lock"
	outputDirName  = "output"
	manifestFormat = 1
)

type manifest struct {
	Format     int
	Generation int // names the current record file
	Header     Header
}

type savedState struct {
	manifest manifest
	records  []domain.RepetitionResult // in the order of saving
	size     int64                     // bytes of complete lines in the record file
}

func recordsName(generation int) string {
	return "records-" + strconv.Itoa(generation) + ".log"
}

func writeManifest(dir string, m manifest) error {
	data, err := marshal(m)
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, manifestName), data)
}

func readManifest(dir string) (manifest, error) {
	data, err := readFile(filepath.Join(dir, manifestName))
	if errors.Is(err, fs.ErrNotExist) {
		return manifest{}, ErrNotFound
	}
	if err != nil {
		return manifest{}, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
	m, err := unmarshal[manifest](data)
	if err != nil {
		return manifest{}, fmt.Errorf("%w: %s: %w", ErrDamaged, manifestName, err)
	}
	if m.Format != manifestFormat {
		return manifest{}, fmt.Errorf("%w: unknown format %d", ErrDamaged, m.Format)
	}
	return m, nil
}

// readState reads the saved suite in dir. With ErrDamaged the result holds
// whatever could still be read.
func readState(dir string) (savedState, error) {
	for {
		m, err := readManifest(dir)
		if err != nil {
			return savedState{}, err
		}
		data, err := readFile(filepath.Join(dir, recordsName(m.Generation)))
		if err == nil {
			st := savedState{manifest: m}
			st.records, st.size, err = parseRecords(data)
			return st, err
		}
		// A restart may have replaced the record file since the manifest was read.
		if now, nowErr := readManifest(dir); nowErr == nil && now.Generation != m.Generation {
			continue
		}
		return savedState{manifest: m}, fmt.Errorf("%w: %w", ErrDamaged, err)
	}
}

func encodeRecord(r domain.RepetitionResult) ([]byte, error) {
	data, err := marshal(r)
	if err != nil {
		return nil, err
	}
	line := fmt.Appendf(nil, "%08x ", crc32.ChecksumIEEE(data))
	return append(append(line, data...), '\n'), nil
}

func decodeRecord(line []byte) (domain.RepetitionResult, error) {
	sum, data, found := bytes.Cut(line, []byte(" "))
	want, err := strconv.ParseUint(string(sum), 16, 32)
	if !found || err != nil || crc32.ChecksumIEEE(data) != uint32(want) {
		return domain.RepetitionResult{}, errors.New("record checksum does not match")
	}
	return unmarshal[domain.RepetitionResult](data)
}

// parseRecords reads the complete lines. A last line without its end is a write
// that did not finish and is left out.
func parseRecords(data []byte) (records []domain.RepetitionResult, size int64, err error) {
	for {
		end := bytes.IndexByte(data[size:], '\n')
		if end < 0 {
			return records, size, nil
		}
		r, decodeErr := decodeRecord(data[size : size+int64(end)])
		if decodeErr != nil {
			return records, size, fmt.Errorf("%w: %w", ErrDamaged, decodeErr)
		}
		records = append(records, r)
		size += int64(end) + 1
	}
}

// suite returns the state with the repetitions in plan order and by number.
func (st savedState) suite() Suite {
	order := map[string]int{}
	for i, test := range st.manifest.Header.Tests {
		order[test.ID] = i
	}
	reps := slices.Clone(st.records)
	slices.SortStableFunc(reps, func(a, b domain.RepetitionResult) int {
		return cmp.Or(cmp.Compare(order[a.TestID], order[b.TestID]), cmp.Compare(a.Number, b.Number))
	})
	return Suite{Header: st.manifest.Header, Repetitions: reps}
}
