package evaluate

// The parallel-group step of a sequence that does not require an exact match:
// follow-ups of a group whose members ran together are not extra dispatches.

import (
	"fmt"

	"mosaic-agent-test/internal/concurrency"
	"mosaic-agent-test/internal/dispatches"
	"mosaic-agent-test/internal/domain"
)

// matchGroupStep matches a parallel step against the group's dispatches from
// observed[start] on. It returns the position after the last member, or the
// reason the step fails.
func matchGroupStep(observed []observedStep, all []dispatches.Dispatch, step domain.SequenceStep, start int) (int, string) {
	group := domain.ParallelGroup{Name: step.Group, Members: step.Members}
	classified := concurrency.GroupRoles(all, group, observed[start].Seq)

	if missing := missingMembers(classified, step.Members); len(missing) > 0 {
		return 0, fmt.Sprintf("parallel group %q is missing member(s) %v", step.Group, missing)
	}

	bySeq := map[int]concurrency.GroupDispatch{}
	lastMember := 0
	for _, d := range classified {
		bySeq[d.Dispatch.Seq] = d
		if d.Role == concurrency.RoleMember {
			lastMember = d.Dispatch.Seq
		}
	}

	next, adjacent := start, true
	for i := start; i < len(observed); i++ {
		o := observed[i]
		if o.Group != step.Group {
			adjacent = false
			beforeLastMember := o.Seq < lastMember
			if beforeLastMember && !concurrency.AfterOverlappedMember(classified, o.StartedAt) {
				return 0, fmt.Sprintf("parallel group %q is interrupted by dispatch %d (%s)",
					step.Group, o.Seq, o.Identity.Key())
			}
			continue
		}
		d := bySeq[o.Seq]
		if d.Role == concurrency.RoleExtra && (!d.AfterMember || adjacent) {
			return 0, fmt.Sprintf("parallel group %q has an extra dispatch: number %d (%s)",
				step.Group, o.Seq, o.Identity.Key())
		}
		if o.Seq == lastMember {
			next = i + 1
		}
	}
	return next, ""
}

// missingMembers lists the keys of the declared places no dispatch filled.
func missingMembers(classified []concurrency.GroupDispatch, members []domain.CollaboratorIdentity) []string {
	filled := map[domain.CollaboratorIdentity]int{}
	for _, d := range classified {
		if d.Role == concurrency.RoleMember {
			filled[d.Dispatch.Identity]++
		}
	}
	var missing []string
	for _, m := range members {
		if filled[m] > 0 {
			filled[m]--
			continue
		}
		missing = append(missing, m.Key())
	}
	return missing
}
