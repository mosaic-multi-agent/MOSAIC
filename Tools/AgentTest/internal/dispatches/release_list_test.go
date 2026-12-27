package dispatches_test

// Whether a reply that waits for several dispatches may be released.

import (
	"reflect"
	"slices"
	"testing"

	"mosaic-agent-test/internal/dispatches"
	"mosaic-agent-test/internal/domain"
)

var memberNames = []string{"catalog", "billing", "search"}

var arrivalOrders = [][]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}

func member(name string, match int) domain.DispatchSelector {
	return domain.DispatchSelector{
		Identity: planner(),
		Artifact: domain.ArtifactRef{Direction: domain.ArtifactOutput, Spellings: []string{name + ".md"}},
		Match:    match,
	}
}

func allMembers() []domain.DispatchSelector {
	var out []domain.DispatchSelector
	for _, name := range memberNames {
		out = append(out, member(name, 0))
	}
	return out
}

func waitsFor(event domain.ReleaseEvent, sels ...domain.DispatchSelector) *domain.ReleaseCondition {
	return &domain.ReleaseCondition{Event: event, Dispatches: sels}
}

func started(seq int, name string) dispatches.Dispatch {
	d := dispatchOf(seq, nil, []string{name + ".md"})
	d.Identity = planner()
	return d
}

// assertMissing checks what Missing names, and that Released agrees with it.
func assertMissing(t *testing.T, cond *domain.ReleaseCondition, all []dispatches.Dispatch,
	want ...domain.DispatchSelector) {
	t.Helper()
	if got := dispatches.Released(cond, all, "r1"); got != (len(want) == 0) {
		t.Errorf("Released = %v with %d dispatches missing", got, len(want))
	}
	got := dispatches.Missing(cond, all, "r1")
	if !slices.EqualFunc(got, want, func(a, b domain.DispatchSelector) bool { return reflect.DeepEqual(a, b) }) {
		t.Errorf("Missing = %+v, want %+v", got, want)
	}
}

// without lists the members not named in gone, in declared order.
func without(gone []int) []domain.DispatchSelector {
	var out []domain.DispatchSelector
	for i, sel := range allMembers() {
		if !slices.Contains(gone, i) {
			out = append(out, sel)
		}
	}
	return out
}

func TestReleased_SeveralStarted_OnlyWithTheLastInEveryOrder(t *testing.T) {
	cond := waitsFor(domain.ReleaseOnStarted, allMembers()...)
	for _, order := range arrivalOrders {
		var all []dispatches.Dispatch
		for n, i := range order {
			if got := dispatches.Released(cond, all, "r1"); got {
				t.Errorf("order %v: released after %d of 3", order, n)
			}
			all = append(all, started(n+1, memberNames[i]))
		}
		if !dispatches.Released(cond, all, "r1") {
			t.Errorf("order %v: not released after all started", order)
		}
	}
}

func TestReleased_SeveralFinished_OnlyWithTheLastFinishInEveryOrder(t *testing.T) {
	cond := waitsFor(domain.ReleaseOnFinished, allMembers()...)
	for _, order := range arrivalOrders {
		all := []dispatches.Dispatch{started(1, "catalog"), started(2, "billing"), started(3, "search")}
		for n, i := range order {
			if got := dispatches.Released(cond, all, "r1"); got {
				t.Errorf("order %v: released after %d finishes", order, n)
			}
			all[i].Finished = true
		}
		if !dispatches.Released(cond, all, "r1") {
			t.Errorf("order %v: not released after all finished", order)
		}
	}
}

func TestMissing_NamesWhatHasNotArrivedInDeclaredOrder(t *testing.T) {
	cond := waitsFor(domain.ReleaseOnStarted, allMembers()...)
	for _, order := range arrivalOrders {
		var all []dispatches.Dispatch
		assertMissing(t, cond, all, without(nil)...)
		for n, i := range order {
			all = append(all, started(n+1, memberNames[i]))
			assertMissing(t, cond, all, without(order[:n+1])...)
		}
	}
}

func TestMissing_StartedButUnfinishedIsMissingForFinished(t *testing.T) {
	cond := waitsFor(domain.ReleaseOnFinished, member("catalog", 0), member("billing", 0))
	finished := started(1, "catalog")
	finished.Finished = true

	assertMissing(t, cond, []dispatches.Dispatch{finished, started(2, "billing")}, member("billing", 0))
}

func TestMissing_NoCondition_IsEmpty(t *testing.T) {
	if got := dispatches.Missing(nil, []dispatches.Dispatch{started(1, "catalog")}, "r1"); len(got) != 0 {
		t.Errorf("Missing = %+v, want none", got)
	}
}

func TestMissing_RefusedDispatchCountsForItsEntryOnly(t *testing.T) {
	refused := dispatches.FromTracked([]domain.TrackedDispatch{{
		Seq: 1, Identity: planner(), State: domain.DispatchRefused,
		Message: domain.TaskMessage{OutputArtifacts: []string{"billing.md"}, Extraction: domain.ExtractionParsed},
	}})
	for _, event := range []domain.ReleaseEvent{domain.ReleaseOnStarted, domain.ReleaseOnFinished} {
		cond := waitsFor(event, member("catalog", 0), member("billing", 0))

		assertMissing(t, cond, refused, member("catalog", 0))
	}
}

func TestMissing_EachEntryCountsItsOwnMatches(t *testing.T) {
	cond := waitsFor(domain.ReleaseOnStarted, member("catalog", 2), member("billing", 0))
	all := []dispatches.Dispatch{started(1, "billing"), started(2, "catalog")}

	assertMissing(t, cond, all, member("catalog", 2))
	assertMissing(t, cond, append(all, started(3, "catalog")))
}

func TestMissing_EqualEntriesNameTheSameDispatch(t *testing.T) {
	cond := waitsFor(domain.ReleaseOnStarted, member("catalog", 0), member("catalog", 0))

	assertMissing(t, cond, nil, member("catalog", 0), member("catalog", 0))
	assertMissing(t, cond, []dispatches.Dispatch{started(1, "catalog")})
}
