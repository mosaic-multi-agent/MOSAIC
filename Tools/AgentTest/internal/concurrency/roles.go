package concurrency

import (
	"time"

	"mosaic-agent-test/internal/dispatches"
	"mosaic-agent-test/internal/domain"
)

// GroupRole is the part one dispatch plays in a declared parallel group.
type GroupRole string

const (
	// RoleMember fills a declared place of its agent that is still open.
	RoleMember GroupRole = "member"
	// RoleFollowUp has no open place and started at or after the finish of a
	// member that had overlapped another member.
	RoleFollowUp GroupRole = "follow_up"
	// RoleExtra is any other dispatch without an open place.
	RoleExtra GroupRole = "extra"
)

// GroupDispatch is one dispatch of a group together with its role.
type GroupDispatch struct {
	Dispatch dispatches.Dispatch
	Role     GroupRole
	// AfterMember is true when a member had finished at or before its start.
	AfterMember bool
}

// GroupRoles classifies the dispatches tagged with group.Name and numbered
// fromSeq or higher, in sequence order.
func GroupRoles(all []dispatches.Dispatch, group domain.ParallelGroup, fromSeq int) []GroupDispatch {
	open := map[domain.CollaboratorIdentity]int{}
	for _, m := range group.Members {
		open[m]++
	}

	var out []GroupDispatch
	var members []dispatches.Dispatch
	for _, d := range all {
		if d.Group != group.Name || d.Seq < fromSeq {
			continue
		}
		role := RoleExtra
		if open[d.Identity] > 0 {
			open[d.Identity]--
			role = RoleMember
			members = append(members, d)
		}
		out = append(out, GroupDispatch{Dispatch: d, Role: role})
	}

	for i := range out {
		d := out[i].Dispatch
		for _, m := range members {
			if m.Seq != d.Seq && finishedBy(m, d.StartedAt) {
				out[i].AfterMember = true
			}
		}
		if out[i].Role == RoleExtra && AfterOverlappedMember(out, d.StartedAt) {
			out[i].Role = RoleFollowUp
		}
	}
	return out
}

// AfterOverlappedMember reports whether, at the instant at, some member of the
// classified group that had overlapped another member had already finished.
func AfterOverlappedMember(group []GroupDispatch, at time.Time) bool {
	for _, m := range group {
		if m.Role != RoleMember || !finishedBy(m.Dispatch, at) {
			continue
		}
		for _, other := range group {
			if other.Role == RoleMember && other.Dispatch.Seq != m.Dispatch.Seq &&
				overlap(m.Dispatch, other.Dispatch) {
				return true
			}
		}
	}
	return false
}

// finishedBy reports whether d had finished at or before at. A dispatch without
// a recorded finish has not finished.
func finishedBy(d dispatches.Dispatch, at time.Time) bool {
	return d.Finished && !d.FinishedAt.After(at)
}

// overlap reports whether each dispatch started before the other finished. A
// finish and a start at the same instant do not overlap.
func overlap(a, b dispatches.Dispatch) bool {
	return (!b.Finished || a.StartedAt.Before(b.FinishedAt)) &&
		(!a.Finished || b.StartedAt.Before(a.FinishedAt))
}
