package suite

import "mosaic-agent-test/internal/domain"

// Recorder receives everything that must survive the session.
type Recorder interface {
	SaveRepetition(r domain.RepetitionResult) error
	SaveOutput(o domain.RunOutput) error
}
