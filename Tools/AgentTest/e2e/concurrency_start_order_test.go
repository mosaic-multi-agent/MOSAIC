package e2e

// The shipped tests that require a whole group to run at the same time must
// give that result whatever order the group's dispatches are started in.

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// permutations returns every order of members.
func permutations(members []string) [][]string {
	if len(members) <= 1 {
		return [][]string{slices.Clone(members)}
	}
	var out [][]string
	for i, first := range members {
		rest := slices.Delete(slices.Clone(members), i, i+1)
		for _, tail := range permutations(rest) {
			out = append(out, append([]string{first}, tail...))
		}
	}
	return out
}

// sampledOrders is a fixed sample: every rotation of the declared order, of its
// reverse and of an interleaved one, so each member is last several times.
func sampledOrders(members []string) [][]string {
	reversed := slices.Clone(members)
	slices.Reverse(reversed)
	var interleaved []string
	for offset := range 2 {
		for i := offset; i < len(members); i += 2 {
			interleaved = append(interleaved, members[i])
		}
	}
	var out [][]string
	for _, base := range [][]string{members, reversed, interleaved} {
		for shift := range base {
			out = append(out, append(slices.Clone(base[shift:]), base[:shift]...))
		}
	}
	return out
}

func startOrders(members []string) [][]string {
	if len(members) <= 5 {
		return permutations(members)
	}
	return sampledOrders(members)
}

// startOrderFaults plays one order and describes everything wrong with it.
func startOrderFaults(t *testing.T, suite startOrderSuite, c startOrderCase, order []string) []string {
	t.Helper()
	p := newStartOrderPlay(t, suite, c)
	for _, label := range order {
		p.dispatch(label)
	}

	var faults []string
	if len(p.early) > 0 {
		faults = append(faults, fmt.Sprintf("finished before all members had started: %v", p.early))
	}
	if len(p.held) > 0 {
		faults = append(faults, fmt.Sprintf("replies never delivered: %v", p.held))
	}
	if peak := p.peak(c.group); peak != suite.required {
		faults = append(faults, fmt.Sprintf("peak %d, want %d", peak, suite.required))
	}
	if len(p.delivered) == 0 || p.delivered[0] != c.repliesFirst {
		faults = append(faults, fmt.Sprintf("delivery order %v, want %s first", p.delivered, c.repliesFirst))
	}
	return faults
}

func TestStartOrder_EveryOrderReachesTheRequiredConcurrency(t *testing.T) {
	for _, c := range startOrderCases {
		t.Run(c.name, func(t *testing.T) {
			suite := loadStartOrderSuite(t, c)
			orders := startOrders(suite.members)

			var bad []string
			for _, order := range orders {
				if faults := startOrderFaults(t, suite, c, order); len(faults) > 0 {
					bad = append(bad, fmt.Sprintf("start order %v: %s", order, strings.Join(faults, "; ")))
				}
			}

			if len(bad) > 0 {
				t.Errorf("%d of %d start orders are wrong, among them:\n%s",
					len(bad), len(orders), strings.Join(bad[:min(3, len(bad))], "\n"))
			}
		})
	}
}

func TestStartOrder_MixedDependenciesOrderThatOnceMeasuredTooLow(t *testing.T) {
	c := mixedDependenciesCase
	suite := loadStartOrderSuite(t, c)

	faults := startOrderFaults(t, suite, c, []string{"Billing", "Support", "Reviews", "Catalog", "Shipping"})

	if len(faults) > 0 {
		t.Errorf("%s", strings.Join(faults, "\n"))
	}
}

// Every member but one is started, in the declared order and in its reverse.
func TestStartOrder_MissingMemberKeepsEveryReplyAndIsNamed(t *testing.T) {
	for _, c := range startOrderCases {
		for _, absent := range loadStartOrderSuite(t, c).members {
			t.Run(c.name+"/without "+absent, func(t *testing.T) {
				suite := loadStartOrderSuite(t, c)
				others := slices.DeleteFunc(slices.Clone(suite.members), func(m string) bool { return m == absent })
				reversed := slices.Clone(others)
				slices.Reverse(reversed)

				for _, order := range [][]string{others, reversed} {
					assertMissingMemberNoticed(t, suite, c, order, absent)
				}
			})
		}
	}
}

// assertMissingMemberNoticed checks that nothing is delivered and that the
// reply meant to come first names the absent member. When that member is the
// absent one, every other reply names it.
func assertMissingMemberNoticed(t *testing.T, suite startOrderSuite, c startOrderCase, order []string, absent string) {
	t.Helper()
	p := newStartOrderPlay(t, suite, c)
	for _, label := range order {
		p.dispatch(label)
	}

	if len(p.delivered) > 0 {
		t.Errorf("start order %v: delivered %v, want no reply", order, p.delivered)
		return
	}
	waiting := order
	if absent != c.repliesFirst {
		waiting = []string{c.repliesFirst}
	}
	for _, label := range waiting {
		if got := p.awaitedBy(label); !slices.Equal(got, []string{absent}) {
			t.Errorf("start order %v: %s awaits %v, want only %s", order, label, got, absent)
		}
	}
}
