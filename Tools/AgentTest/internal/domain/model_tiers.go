package domain

// EffectiveStub returns StandIn, or Subject when StandIn is empty.
func (s ModelSelection) EffectiveStub() string {
	if s.StandIn == "" {
		return s.Subject
	}
	return s.StandIn
}

// TierModels returns exactly {TierTestSubject: s.Subject, TierTestStub:
// s.EffectiveStub()}. It is the only tier-to-model derivation in the module.
func (s ModelSelection) TierModels() map[string]string {
	return map[string]string{
		TierTestSubject: s.Subject,
		TierTestStub:    s.EffectiveStub(),
	}
}
