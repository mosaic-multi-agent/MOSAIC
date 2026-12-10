package deploy

// run_events.go writes the events the app collected before Execute into the run log.

import (
	"time"

	"mosaic-deploy/internal/logging"
)

// writeRunEvents logs each event through log, in order. StartRun has just truncated the
// latest log, so this is the path by which planning-time events reach it. An event without a
// time is stamped with the run's start time.
func writeRunEvents(log logging.Logger, events []logging.Event, started time.Time) {
	for _, ev := range events {
		if ev.Time.IsZero() {
			ev.Time = started
		}
		log.Event(ev)
	}
}
