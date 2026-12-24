package domain

// ModelValidity is the outcome of comparing the selected subject model with the
// model(s) observed in the run's logs. The empty value means "not assessed":
// no result was evaluated for the run.
type ModelValidity string

const (
	// ModelVerified: every observed subject model equals the selection.
	ModelVerified ModelValidity = "verified"
	// ModelMismatch: at least one observed subject model differs from the selection.
	ModelMismatch ModelValidity = "mismatch"
	// ModelNoEvidence: the subject model could not be determined.
	ModelNoEvidence ModelValidity = "no_evidence"
)

// ModelVerdict is the model verdict of a suite or session, derived from all of
// its runs.
type ModelVerdict string

const (
	// ModelVerdictVerified: at least one run exists and every run is verified.
	ModelVerdictVerified ModelVerdict = "MODEL_VERIFIED"
	// ModelVerdictUnverified: the model of some run is unverified, no run
	// exists, or a session holds a suite without runs.
	ModelVerdictUnverified ModelVerdict = "MODEL_UNVERIFIED"
	// ModelVerdictNoResult: no run is unverified, but at least one did not start
	// or hit a tool error, so the suite says nothing about the model.
	ModelVerdictNoResult ModelVerdict = "NO_MODEL_RESULT"
)

// ReasonModelUnverified is the failure reason of a run whose subject model is
// not verified (mismatch or no evidence).
const ReasonModelUnverified FailureReason = "MODEL_UNVERIFIED"

// Exclusion reasons for runs whose subject model is not verified. Neither is
// ever retried.
const (
	ExclusionModelMismatch        ExclusionReason = "model_mismatch"
	ExclusionModelEvidenceMissing ExclusionReason = "model_evidence_missing"
)
