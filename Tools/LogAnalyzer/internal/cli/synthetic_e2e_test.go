package cli_test

// A log with entries Claude Code wrote itself must be reported exactly like the
// same log without them.

import (
	"path/filepath"
	"strings"
	"testing"

	"mosaic-log-analyzer/internal/domain"
)

// synthLarge is large enough that a zero-context call in between would look like
// a compaction.
const synthLarge = 150000

func synthOrchestratorTree(entries []synthEvent, transcriptEntries []synthEvent, middle bool) synthTree {
	first := synthLine(synthRecord("00:10", "r1", synthRealModel, synthLarge))
	second := synthLine(synthRecord("00:30", "r2", synthRealModel, synthLarge))
	msg1 := synthLine(synthMessage("r1", synthRealModel))
	msg2 := synthLine(synthMessage("r2", synthRealModel))
	events := synthJoin(first, second, entries)
	messages := synthJoin(msg1, msg2, transcriptEntries)
	if middle {
		events = synthJoin(first, entries, second)
		messages = synthJoin(msg1, transcriptEntries, msg2)
	}
	return synthTree{synthOrchPath(): events, synthOrchTranscript(): messages}
}

// synthEntryTime places a middle entry between the two real records by time as
// well as by file position, since calls are ordered by timestamp.
func synthEntryTime(middle bool, between, after string) string {
	if middle {
		return between
	}
	return after
}

func synthOrchestratorRecord(v synthVariant, middle bool) synthTree {
	at := synthEntryTime(middle, "00:20", "00:40")
	return synthOrchestratorTree(
		v.entry(synthRecord(at, "syn1", synthName, 0)),
		v.entry(synthMessage("syn1", synthName)), middle)
}

func synthSubagentTree(v synthVariant, middle bool) synthTree {
	at := synthEntryTime(middle, "01:20", "01:40")
	entry := v.entry(synthRecord(at, "syn1", synthName, 0))
	first := synthLine(synthRecord("01:10", "a1", synthRealModel, synthLarge))
	second := synthLine(synthRecord("01:30", "a2", synthRealModel, synthLarge))
	records := synthJoin(first, second, entry)
	if middle {
		records = synthJoin(first, entry, second)
	}
	return synthTree{
		synthAgentPath(): synthJoin(synthLine(synthStart("01:00", "w#1")), records,
			synthLine(synthEndEv("02:00", "w#1", v.model(), synthUsage(0, 0)))),
		synthAgentTranscript(): synthJoin(
			synthLine(synthMessage("a1", synthRealModel)), synthLine(synthMessage("a2", synthRealModel)),
			v.entry(synthMessage("syn1", synthName))),
	}
}

func synthScenarios() map[string]func(synthVariant) synthTree {
	return map[string]func(synthVariant) synthTree{
		"orchestrator, entry last":   func(v synthVariant) synthTree { return synthOrchestratorRecord(v, false) },
		"orchestrator, entry middle": func(v synthVariant) synthTree { return synthOrchestratorRecord(v, true) },
		"subagent, entry last":       func(v synthVariant) synthTree { return synthSubagentTree(v, false) },
		"subagent, entry middle":     func(v synthVariant) synthTree { return synthSubagentTree(v, true) },
		"turns of orchestrator and subagent": func(v synthVariant) synthTree {
			return synthTree{
				synthOrchPath(): synthJoin(
					synthLine(synthRecord("00:10", "r1", synthRealModel, 500)),
					synthLine(synthTurnEv("00:20", v.model())),
					v.entry(synthRecord("00:20", "syn1", synthName, 0))),
				synthAgentPath(): synthJoin(
					synthLine(synthStart("01:00", "w#1")),
					synthLine(synthRecord("01:10", "a1", synthRealModel, 500)),
					synthLine(synthTurnEv("01:20", v.model())),
					synthLine(synthEndEv("02:00", "w#1", v.model(), synthUsage(0, 0)))),
			}
		},
		"run usage without an agent": func(v synthVariant) synthTree {
			return synthTree{
				synthOrchPath(): synthLine(synthRecord("00:10", "r1", synthRealModel, 500)),
				synthRunID + "/00_unattributed_events.jsonl": synthJoin(
					synthLine(synthRecord("00:20", "u1", synthRealModel, 500)),
					v.entry(synthRecord("00:30", "syn1", synthName, 0))),
			}
		},
		"run without a known id": func(v synthVariant) synthTree {
			return synthTree{"unknown-run/00_orchestrator_events.jsonl": synthJoin(
				synthLine(synthRecordFor("00:10", "", "r1", synthRealModel, 500)),
				v.entry(synthRecordFor("00:20", "", "syn1", synthName, 0)),
				synthLine(synthRecordFor("00:30", "", "r2", synthRealModel, 500)))}
		},
		"real end usage beside a synthetic record": func(v synthVariant) synthTree {
			return synthTree{synthAgentPath(): synthJoin(
				synthLine(synthStart("01:00", "w#1")),
				v.entry(synthRecord("01:10", "syn1", synthName, 0)),
				synthLine(synthEndEv("02:00", "w#1", synthRealModel, synthUsage(500, 50))))}
		},
	}
}

func TestE2E_Report_WithSyntheticEntries_EqualsReportWithoutThem(t *testing.T) {
	for name, build := range synthScenarios() {
		t.Run(name, func(t *testing.T) {
			// Both trees use the same location so that paths cannot differ.
			root := filepath.Join(t.TempDir(), "logs")
			synthWrite(t, root, build(synthVariant{with: false}))
			_, want := synthReport(t, root)
			synthWrite(t, root, build(synthVariant{with: true}))

			_, got := synthReport(t, root)

			if diff := e2eFirstDiff("report", want, got); diff != "" {
				t.Errorf("reports differ (without != with): %s", diff)
			}
		})
	}
}

func TestE2E_Report_SyntheticMessageBesideAnUncapturedRealMessage_StillReportsTheGap(t *testing.T) {
	root := filepath.Join(t.TempDir(), "logs")
	synthWrite(t, root, synthOrchestratorTree(nil, synthJoin(
		synthLine(synthMessage("syn1", synthName)),
		synthLine(synthMessage("not-captured", synthRealModel))), false))

	_, report := synthReport(t, root)

	gaps := e2eFindingsOfKind(report, domain.FindingTranscriptCaptureGap)
	if len(gaps) != 1 {
		t.Fatalf("capture gap findings = %v, want exactly one", gaps)
	}
	if detail, _ := gaps[0]["detail"].(string); !strings.HasPrefix(detail, "1 ") {
		t.Errorf("gap detail = %q, want only the one real message counted", detail)
	}
}

// synthOnlySession is an orchestrator and a subagent whose every usage entry is
// synthetic.
func synthOnlySession() synthTree {
	return synthTree{
		synthOrchPath(): {
			synthRecord("00:10", "syn1", synthName, 0),
			synthTurnEv("00:10", synthName),
		},
		synthOrchTranscript(): {synthMessage("syn1", synthName)},
		synthAgentPath(): {
			synthStart("01:00", "w#1"),
			synthRecord("01:10", "syn2", synthName, 0),
			synthEndEv("02:00", "w#1", synthName, synthUsage(0, 0)),
		},
		synthAgentTranscript(): {synthMessage("syn2", synthName)},
	}
}

func TestE2E_Report_SessionWithOnlySyntheticEntries_HasNoModelRequestOrCostGap(t *testing.T) {
	root := filepath.Join(t.TempDir(), "logs")
	synthWrite(t, root, synthOnlySession())

	text, report := synthReport(t, root)

	if strings.Contains(text, synthName) {
		t.Errorf("report names the model %s", synthName)
	}
	if findings := e2eFindingsOf(report); len(findings) != 0 {
		t.Errorf("findings = %v, want none", findings)
	}
	run := e2eRunsOf(report)[synthRunID]
	if run == nil {
		t.Fatalf("run %s missing from the report", synthRunID)
	}
	if complete := run["totals"].(map[string]any)["money"].(map[string]any)["complete"]; complete != true {
		t.Errorf("run cost complete = %v, want true", complete)
	}
	agents := run["agents"].([]any)
	if len(agents) != 1 {
		t.Fatalf("agents = %v, want exactly the one subagent", agents)
	}
	actors := append([]any{run["orchestrator"]}, agents...)
	for _, a := range actors {
		synthAssertNoCalls(t, a.(map[string]any))
	}
}

func synthAssertNoCalls(t *testing.T, actor map[string]any) {
	t.Helper()
	name := actor["actor"]
	for _, key := range []string{"models", "unpriced_models"} {
		if list, _ := actor[key].([]any); len(list) != 0 {
			t.Errorf("%v %s = %v, want none", name, key, list)
		}
	}
	if actor["requests_without_model"] != float64(0) {
		t.Errorf("%v requests_without_model = %v, want 0", name, actor["requests_without_model"])
	}
	context := actor["context"].(map[string]any)
	if context["calls"] != float64(0) || context["final"] != nil {
		t.Errorf("%v context calls=%v final=%v, want no call", name, context["calls"], context["final"])
	}
}
