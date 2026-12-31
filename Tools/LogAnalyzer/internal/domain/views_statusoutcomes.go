package domain

// StatusOutcomes says how a set of dispatches ended.
type StatusOutcomes struct {
	Returned int           // dispatches that returned a status; the base of every share
	Codes    []StatusCount // returned codes in the tool's usual order; nil when none
	NoStatus int           // ended without a status
	Open     int           // not ended
}

// StatusCount is the number of dispatches that returned one status code.
type StatusCount struct {
	Code       string // as logged
	Dispatches int    // at least 1
}

// Count is the number of dispatches that returned code; 0 when none did.
func (o StatusOutcomes) Count(code string) int {
	for _, c := range o.Codes {
		if c.Code == code {
			return c.Dispatches
		}
	}
	return 0
}

// Share is Count(code) / Returned; undefined when Returned is 0.
func (o StatusOutcomes) Share(code string) Ratio {
	return Ratio{Numerator: int64(o.Count(code)), Denominator: int64(o.Returned)}
}
