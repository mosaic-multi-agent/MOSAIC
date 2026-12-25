// Package suitecheck compares the saved with the current state of a suite.
package suitecheck

// Subject is what the results of a suite are about.
type Subject struct {
	// Agents maps each subject agent key of the suite to its fingerprint.
	Agents    map[string]string
	Model     string
	HarnessID string
}

// Test is the part of one test that the comparison looks at.
type Test struct {
	ID          string
	Version     int
	Fingerprint string
	Repetitions int
}
