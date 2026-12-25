package resultstore

// unknownValue is what a report writes for a value a run never learned, and
// what a report is filed under when no run knows it.
const unknownValue = "unknown"

// filingMetadata is what a stored report is filed and labelled under.
type filingMetadata struct {
	version string
	harness string
	model   string
}

// filingMetadataOf takes each value from the first run that knows it, because
// a run that did not start lacks them. The model comes from a run with a
// verified model; stored reports without one fall back to the first observed,
// then the first selected model.
func filingMetadataOf(wire ReportWire) filingMetadata {
	var version, harness, verified, observed, selected string
	for _, test := range wire.Tests {
		for _, run := range test.Runs {
			version = firstKnown(version, knownValue(run.SubjectVersion))
			harness = firstKnown(harness, knownValue(run.HarnessID))
			if isVerifiedRun(run) {
				verified = firstKnown(verified, observedModel(run))
			}
			observed = firstKnown(observed, observedModel(run))
			selected = firstKnown(selected, knownValue(run.SubjectModel))
		}
	}
	return filingMetadata{
		version: firstKnown(version, unknownValue),
		harness: firstKnown(harness, unknownValue),
		model:   firstKnown(firstKnown(firstKnown(verified, observed), selected), unknownValue),
	}
}

// knownValue returns value, or the empty string when it says nothing.
func knownValue(value string) string {
	if value == unknownValue {
		return ""
	}
	return value
}

// firstKnown returns current unless it is empty, else next.
func firstKnown(current, next string) string {
	if current != "" {
		return current
	}
	return next
}

// hasRuns reports whether any test of the report has a run.
func hasRuns(wire ReportWire) bool {
	for _, test := range wire.Tests {
		if len(test.Runs) > 0 {
			return true
		}
	}
	return false
}
