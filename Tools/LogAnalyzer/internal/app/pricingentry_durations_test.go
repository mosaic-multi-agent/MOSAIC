package app_test

// Tests for the price questions and the saved entry of a provider with its own
// cache-write durations, and of one without. Both ways to enter a price (the
// missing-price flow and the price edit) are covered.

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"mosaic-common/interaction"
	"mosaic-log-analyzer/internal/app"
	"mosaic-log-analyzer/internal/domain"
)

const (
	durationsKeyPrefix = "shared-model [openai]:"
	writes30m          = app.RateFieldCacheWriteRatesPrefix + "30m"
	writes12h          = app.RateFieldCacheWriteRatesPrefix + "12h"
)

var durationAnswers = map[string]string{
	"input": "2.00", "cache_read": "0.10", writes30m: "2.50", writes12h: "5.00", "output": "10.00",
}

var longDurationAnswers = map[string]string{
	"input": "4.00", "cache_read": "0.20", writes30m: "6.00", writes12h: "12.00", "output": "15.00",
}

// openaiDurations gives openai the durations in stated order.
func openaiDurations(names ...domain.CacheWriteTier) func(*fakePricingStore) {
	return func(s *fakePricingStore) {
		s.table = s.table.WithCacheWrites(domain.ProviderCacheWrites{Provider: "openai", Durations: names, Assumed: names[0]})
	}
}

// fieldScript answers every rate question by the field after the last ":" and
// the threshold as given ("" skips it); unlisted fields are skipped.
func fieldScript(standard map[string]string, threshold string, long map[string]string) *scriptedInteraction {
	return &scriptedInteraction{
		onSelectOne: func(q interaction.ChoiceQuestion) interaction.ChoiceAnswer {
			if q.ID == app.QuestionPricingAction {
				return interaction.ChoiceAnswer{Status: interaction.Answered, OptionID: app.PricingActionEnter}
			}
			return interaction.ChoiceAnswer{Status: interaction.SkippedOne}
		},
		onAskText: func(q interaction.TextQuestion) interaction.TextAnswer {
			if q.ID == app.QuestionPricingThreshold && threshold != "" {
				return interaction.TextAnswer{Status: interaction.Answered, Text: threshold}
			}
			if q.ID == app.QuestionPricingRate {
				answers, field := standard, q.Subject[strings.LastIndex(q.Subject, ":")+1:]
				if lc, ok := strings.CutPrefix(field, app.LongContextFieldPrefix); ok {
					answers, field = long, lc
				}
				if v, ok := answers[field]; ok {
					return interaction.TextAnswer{Status: interaction.Answered, Text: v}
				}
			}
			return interaction.TextAnswer{Status: interaction.SkippedOne}
		},
	}
}

// entryPaths are the two ways to enter a price for the scenario model.
var entryPaths = []struct {
	name string
	run  func(t *testing.T, svc *app.Service, res app.Result, key domain.PricingKey)
}{
	{"missing price", func(t *testing.T, svc *app.Service, res app.Result, _ domain.PricingKey) {
		if _, err := svc.ResolvePricingGaps(context.Background(), res.Session, res.Report); err != nil {
			t.Fatalf("ResolvePricingGaps: %v", err)
		}
	}},
	{"price edit", func(t *testing.T, svc *app.Service, res app.Result, key domain.PricingKey) {
		if _, err := svc.EditModelPricing(context.Background(), res.Session, res.Report, key); err != nil {
			t.Fatalf("EditModelPricing: %v", err)
		}
	}},
}

// forEachEntryPath runs the flow of each path for the model under provider, in a
// table where openai has the durations 30m and 12h.
func forEachEntryPath(t *testing.T, provider domain.ProviderID, script func() *scriptedInteraction,
	check func(t *testing.T, ia *scriptedInteraction, store *fakePricingStore)) {
	t.Helper()
	for _, path := range entryPaths {
		t.Run(path.name, func(t *testing.T) {
			ia := script()
			svc, res, store := providerGapAnalysisWith(t, ia, []domain.ProviderID{provider}, openaiDurations("30m", "12h"))

			path.run(t, svc, res, domain.PricingKey{Provider: provider, Model: providerGapModel})

			check(t, ia, store)
		})
	}
}

// rateSubjects lists the subjects of the rate and threshold questions in order.
func rateSubjects(ia *scriptedInteraction) []string {
	var out []string
	for _, q := range ia.askTextCalls {
		out = append(out, q.Subject)
	}
	return out
}

// expectedSubjects builds the subjects for the key: the fields, the threshold,
// and, with long set, the long-context fields.
func expectedSubjects(key string, long bool, fields ...string) []string {
	var out []string
	for _, f := range fields {
		out = append(out, key+":"+f)
	}
	out = append(out, key)
	if long {
		for _, f := range fields {
			out = append(out, key+":"+app.LongContextFieldPrefix+f)
		}
	}
	return out
}

func durationRateSet(answers map[string]string) domain.RateSet {
	return domain.RateSet{
		Input:     mustParseRate(answers["input"]),
		CacheRead: mustParseRate(answers["cache_read"]),
		Output:    mustParseRate(answers["output"]),
		CacheWrites: domain.NewDurationRates(map[domain.CacheWriteTier]domain.Rate{
			"30m": mustParseRate(answers[writes30m]),
			"12h": mustParseRate(answers[writes12h]),
		}),
	}
}

func requireSaved(t *testing.T, store *fakePricingStore, want domain.ModelPricing) {
	t.Helper()
	if len(store.putCalls) != 1 {
		t.Fatalf("Put calls = %d, want 1", len(store.putCalls))
	}
	if !reflect.DeepEqual(store.putCalls[0], want) {
		t.Errorf("saved entry = %+v, want %+v", store.putCalls[0], want)
	}
}

func TestPriceEntry_OwnDurations_AsksTheProvidersDurations(t *testing.T) {
	cases := []struct {
		name      string
		threshold string
		long      bool
	}{
		{"without long context", "", false},
		{"with long context", "272001", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			script := func() *scriptedInteraction { return fieldScript(durationAnswers, c.threshold, longDurationAnswers) }
			forEachEntryPath(t, "openai", script, func(t *testing.T, ia *scriptedInteraction, _ *fakePricingStore) {
				want := expectedSubjects("shared-model [openai]", c.long, "input", "cache_read", writes30m, writes12h, "output")
				if got := rateSubjects(ia); !equalStrings(got, want) {
					t.Errorf("asked %v, want %v", got, want)
				}
			})
		})
	}
}

func TestPriceEntry_OwnDurations_AsksInTheStatedOrder(t *testing.T) {
	ia := fieldScript(durationAnswers, "", nil)
	svc, res, _ := providerGapAnalysisWith(t, ia, []domain.ProviderID{"openai"}, openaiDurations("12h", "30m"))

	if _, err := svc.ResolvePricingGaps(context.Background(), res.Session, res.Report); err != nil {
		t.Fatalf("ResolvePricingGaps: %v", err)
	}

	want := expectedSubjects("shared-model [openai]", false, "input", "cache_read", writes12h, writes30m, "output")
	if got := rateSubjects(ia); !equalStrings(got, want) {
		t.Errorf("asked %v, want %v", got, want)
	}
}

func TestPriceEntry_OwnDurations_QuestionsKeepTheUsualShape(t *testing.T) {
	ia := fieldScript(durationAnswers, "272001", longDurationAnswers)
	svc, res, _ := providerGapAnalysisWith(t, ia, []domain.ProviderID{"openai"}, openaiDurations("30m", "12h"))

	if _, err := svc.ResolvePricingGaps(context.Background(), res.Session, res.Report); err != nil {
		t.Fatalf("ResolvePricingGaps: %v", err)
	}

	for _, field := range []string{writes30m, app.LongContextFieldPrefix + writes12h} {
		var found bool
		for _, q := range ia.askTextCalls {
			if q.Subject != durationsKeyPrefix+field {
				continue
			}
			found = true
			wantPrompt := "USD per million tokens for shared-model [openai] " + field + ":"
			if q.ID != app.QuestionPricingRate || q.Title != field || q.Prompt != wantPrompt {
				t.Errorf("question = %q/%q/%q, want %q/%q/%q", q.ID, q.Title, q.Prompt, app.QuestionPricingRate, field, wantPrompt)
			}
			if q.Validate == nil || q.Validate("abc") == nil || q.Validate("3.00") != nil {
				t.Errorf("%q must validate rates", field)
			}
		}
		if !found {
			t.Errorf("no question for %q; asked %v", field, rateSubjects(ia))
		}
	}
}

func TestPriceEntry_OwnDurations_SavesTheOwnForm(t *testing.T) {
	want := domain.ModelPricing{Provider: "openai", Model: providerGapModel, Standard: durationRateSet(durationAnswers)}
	t.Run("without long context", func(t *testing.T) {
		script := func() *scriptedInteraction { return fieldScript(durationAnswers, "", nil) }
		forEachEntryPath(t, "openai", script, func(t *testing.T, _ *scriptedInteraction, store *fakePricingStore) {
			requireSaved(t, store, want)
		})
	})
	t.Run("with long context", func(t *testing.T) {
		long := want
		long.HasLongContext = true
		long.LongContext = domain.LongContextPricing{Threshold: 272001, Rates: durationRateSet(longDurationAnswers)}
		script := func() *scriptedInteraction { return fieldScript(durationAnswers, "272001", longDurationAnswers) }
		forEachEntryPath(t, "openai", script, func(t *testing.T, _ *scriptedInteraction, store *fakePricingStore) {
			requireSaved(t, store, long)
		})
	})
}

func TestPriceEntry_OwnDurations_ZeroIsSavedAsARate(t *testing.T) {
	answers := map[string]string{}
	for k, v := range durationAnswers {
		answers[k] = v
	}
	answers[writes12h] = "0"
	ia := fieldScript(answers, "", nil)
	svc, res, store := providerGapAnalysisWith(t, ia, []domain.ProviderID{"openai"}, openaiDurations("30m", "12h"))

	if _, err := svc.ResolvePricingGaps(context.Background(), res.Session, res.Report); err != nil {
		t.Fatalf("ResolvePricingGaps: %v", err)
	}

	requireSaved(t, store, domain.ModelPricing{Provider: "openai", Model: providerGapModel, Standard: durationRateSet(answers)})
}

func TestPriceEntry_OwnDurations_ASkippedRateSavesNothing(t *testing.T) {
	without := func(m map[string]string, field string) map[string]string {
		out := map[string]string{}
		for k, v := range m {
			if k != field {
				out[k] = v
			}
		}
		return out
	}
	cases := []struct {
		name, asked    string
		standard, long map[string]string
	}{
		{"standard set", writes12h, without(durationAnswers, writes12h), longDurationAnswers},
		{"long-context set", app.LongContextFieldPrefix + writes30m, durationAnswers, without(longDurationAnswers, writes30m)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			script := func() *scriptedInteraction { return fieldScript(c.standard, "272001", c.long) }
			forEachEntryPath(t, "openai", script, func(t *testing.T, ia *scriptedInteraction, store *fakePricingStore) {
				asked := false
				for _, s := range rateSubjects(ia) {
					asked = asked || s == durationsKeyPrefix+c.asked
				}
				if !asked {
					t.Errorf("the skipped rate %q must have been asked; asked %v", c.asked, rateSubjects(ia))
				}
				if len(store.putCalls) != 0 {
					t.Errorf("an incomplete answer must save nothing; got %+v", store.putCalls)
				}
			})
		})
	}
}

func TestPriceEntry_OwnDurations_ReplacesAnOldFormEntry(t *testing.T) {
	old := providerPricing("openai")
	ia := fieldScript(durationAnswers, "", nil)
	svc, res, store := providerGapAnalysisWith(t, ia, []domain.ProviderID{"openai"}, openaiDurations("30m", "12h"), old)

	if _, err := svc.EditModelPricing(context.Background(), res.Session, res.Report, domain.PricingKey{Provider: "openai", Model: providerGapModel}); err != nil {
		t.Fatalf("EditModelPricing: %v", err)
	}

	want := domain.ModelPricing{Provider: "openai", Model: providerGapModel, Standard: durationRateSet(durationAnswers)}
	requireSaved(t, store, want)
	got, found := res.Session.Table().LookupFor("openai", providerGapModel)
	want.Source = domain.LevelProject
	if !found || !reflect.DeepEqual(got, want) {
		t.Errorf("session entry = %+v (%v), want %+v", got, found, want)
	}
}

// Another provider having durations must not change anything for this one.
func TestPriceEntry_ProviderWithoutDurations_AsksAndSavesAsBefore(t *testing.T) {
	cases := []struct {
		provider domain.ProviderID
		key      string
	}{
		{"anthropic", "shared-model [anthropic]"},
		{"", "shared-model"},
	}
	for _, c := range cases {
		t.Run(c.key, func(t *testing.T) {
			script := func() *scriptedInteraction { return fieldScript(standardAnswers, "272001", longContextAnswers) }
			forEachEntryPath(t, c.provider, script, func(t *testing.T, ia *scriptedInteraction, store *fakePricingStore) {
				want := expectedSubjects(c.key, true, "input", "cache_read", "cache_write_5m", "cache_write_1h", "output")
				if got := rateSubjects(ia); !equalStrings(got, want) {
					t.Errorf("asked %v, want %v", got, want)
				}
				requireSaved(t, store, domain.ModelPricing{
					Provider:       c.provider,
					Model:          providerGapModel,
					Standard:       rateSetOf(standardAnswers),
					HasLongContext: true,
					LongContext:    domain.LongContextPricing{Threshold: 272001, Rates: rateSetOf(longContextAnswers)},
				})
			})
		})
	}
}
