package app

// Updating one run inside an existing digest that also holds other runs.

import (
	"context"
	"slices"

	"mosaic-log-analyzer/internal/domain"
)

// updateTarget is an existing digest in which the exported run can be replaced
// while the other runs stay.
type updateTarget struct {
	digest    domain.Digest
	runIndex  int // position of the exported run in digest.Aggregate.Runs
	otherRuns int // named runs that stay
}

// readUpdateTarget reads path and reports whether it is a readable digest that
// holds runID together with at least one other named run. An error means the
// context was cancelled or the store failed.
func (s *Service) readUpdateTarget(ctx context.Context, path, runID string) (updateTarget, bool, error) {
	files := s.deps.Digests.Discover(path)
	if len(files) != 1 || files[0] != path {
		return updateTarget{}, false, nil
	}
	d, findings, err := s.deps.Digests.Read(ctx, path)
	if err != nil {
		return updateTarget{}, false, err
	}
	for _, f := range findings {
		if f.Kind == domain.FindingInvalidDigest || f.Kind == domain.FindingUnsupportedDigestVersion {
			return updateTarget{}, false, nil
		}
	}
	index := slices.IndexFunc(d.Aggregate.Runs, func(r domain.RunAggregate) bool { return r.Run.ID == runID })
	if index < 0 || len(d.Aggregate.Runs) < 2 {
		return updateTarget{}, false, nil
	}
	return updateTarget{digest: d, runIndex: index, otherRuns: len(d.Aggregate.Runs) - 1}, true, nil
}

// merge returns the target's content with the exported run and that run's
// findings replaced by those of exported.
func (t updateTarget) merge(exported domain.Digest) domain.Digest {
	run := exported.Aggregate.Runs[0]
	agg := t.digest.Aggregate
	agg.Runs = slices.Clone(agg.Runs)
	agg.Runs[t.runIndex] = run

	var findings []domain.Finding
	for _, f := range t.digest.Findings {
		if f.Run != run.Run {
			findings = append(findings, f)
		}
	}
	return domain.Digest{
		Header:    exported.Header,
		Aggregate: agg,
		Findings:  append(findings, exported.Findings...),
	}
}
