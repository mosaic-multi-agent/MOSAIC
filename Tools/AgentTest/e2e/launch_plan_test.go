package e2e

// What the scripted subject does about the launch itself, before it plays any
// turn: fail to start for a while, or hang until it is killed. Every launch is
// logged, so a test can tell which repetitions ran and which ran side by side.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"mosaic-agent-test/internal/domain"
	"mosaic-agent-test/internal/runstate"
)

const (
	launchLogName = "log"
	hangPrefix    = "hang-"
	hangLimit     = 2 * time.Minute
	outageMessage = "harness: overloaded"
)

// launchPlan says how the launches of one session go. Launches are numbered
// from 1 in the order the subject processes claim them.
type launchPlan struct {
	Dir string `json:"dir"`
	// Fail are the numbers of the launches that fail; from FailAllFrom (when
	// above 0) every launch fails.
	Fail        []int `json:"fail,omitempty"`
	FailAllFrom int   `json:"fail_all_from,omitempty"`
	// HangFrom, when above 0, makes this and every later launch hang.
	HangFrom int `json:"hang_from,omitempty"`
	// Hold keeps a launch that works running this long, so that launches
	// started side by side overlap in the log.
	Hold time.Duration `json:"hold,omitempty"`
}

// begin plays the launch. handled means the process must end with code without
// playing any turn; done must be called when the process ends.
func (p *launchPlan) begin(controlDir string) (done func(), handled bool, code int) {
	n := claimLaunch(p.Dir)
	test, rep := readTestIdentity(runstate.NewStore(controlDir, standinClock{}))
	p.log("start %d %s %d", n, test, rep)

	if p.HangFrom > 0 && n >= p.HangFrom {
		marker := filepath.Join(p.Dir, hangPrefix+strconv.Itoa(os.Getpid()))
		if err := os.WriteFile(marker, nil, 0o644); err != nil {
			fmt.Fprintln(os.Stderr, "fake-subject: writing the hang marker:", err)
		}
		time.Sleep(hangLimit)
		return func() {}, true, 1
	}
	if slices.Contains(p.Fail, n) || (p.FailAllFrom > 0 && n >= p.FailAllFrom) {
		fmt.Fprintln(os.Stderr, outageMessage)
		out, _ := json.Marshal(wireResult{Disposition: string(domain.DispositionSpawnFailed), ExitCode: 1})
		fmt.Fprintln(os.Stdout, string(out))
		p.log("end %d failed", n)
		return func() {}, true, 0
	}
	time.Sleep(p.Hold)
	return func() { p.log("end %d ok", n) }, false, 0
}

func claimLaunch(dir string) int {
	for n := 1; ; n++ {
		f, err := os.OpenFile(filepath.Join(dir, "launch-"+strconv.Itoa(n)), os.O_CREATE|os.O_EXCL, 0o644)
		if err == nil {
			f.Close()
			return n
		}
		if !os.IsExist(err) {
			fmt.Fprintln(os.Stderr, "fake-subject: claiming a launch number:", err)
			return n
		}
	}
}

func (p *launchPlan) log(format string, args ...any) {
	f, err := os.OpenFile(filepath.Join(p.Dir, launchLogName), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake-subject: opening the launch log:", err)
		return
	}
	defer f.Close()
	fmt.Fprintf(f, format+"\n", args...)
}

// launched is one launch as the log shows it. start and end are positions in
// the log; end is -1 when the launch never ended.
type launched struct {
	n, rep     int
	test       string
	start, end int
	ok         bool
}

// readLaunches returns the launches in the order they started.
func readLaunches(t *testing.T, dir string) []launched {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, launchLogName))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatalf("reading the launch log: %v", err)
	}
	var out []launched
	index := map[int]int{}
	for i, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		f := strings.Fields(line)
		n, _ := strconv.Atoi(f[1])
		if f[0] == "start" {
			rep, _ := strconv.Atoi(f[3])
			index[n] = len(out)
			out = append(out, launched{n: n, test: f[2], rep: rep, start: i, end: -1})
			continue
		}
		l := &out[index[n]]
		l.end, l.ok = i, f[2] == "ok"
	}
	return out
}

// repetitionsOf lists "test/rep" of the launches that worked, sorted.
func repetitionsOf(launches []launched) []string {
	var out []string
	for _, l := range launches {
		if l.ok {
			out = append(out, fmt.Sprintf("%s/%d", l.test, l.rep))
		}
	}
	slices.Sort(out)
	return out
}

// requireSomeOverlap fails unless at least two of the launches from index on
// ran side by side.
func requireSomeOverlap(t *testing.T, launches []launched, from int) {
	t.Helper()
	for i := from; i < len(launches); i++ {
		for _, later := range launches[i+1:] {
			if launches[i].end < 0 || later.start < launches[i].end {
				return
			}
		}
	}
	t.Errorf("no launches from index %d ran side by side; launches: %+v", from, launches)
}

// requireAlone fails when any launch ran beside launches[i]: the earlier ones
// must have ended before it started, the later ones started after it ended.
func requireAlone(t *testing.T, launches []launched, i int) {
	t.Helper()
	alone := launches[i]
	for j, other := range launches {
		before := j < i && other.end >= 0 && other.end < alone.start
		after := j > i && alone.end >= 0 && other.start > alone.end
		if j != i && !before && !after {
			t.Errorf("launch %d ran beside launch %d; launches: %+v", other.n, alone.n, launches)
		}
	}
}
