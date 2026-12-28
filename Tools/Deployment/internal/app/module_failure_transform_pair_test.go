package app_test

// module_failure_transform_pair_test.go specifies that a failed request of either module stops
// a transform between the two GHCP targets or the two OpenCode targets, which are planned apart
// from other transforms.

import (
	"testing"

	"mosaic-deploy/internal/app"
	"mosaic-deploy/internal/domain"
)

// prepareGhcpPairFailure is a GHCP pair transform over two recorded agents and hook files.
func prepareGhcpPairFailure(src, tgt string) func(*testing.T, func(*app.Deps)) (*trRun, app.TransformHarnessRequest) {
	return func(t *testing.T, wrap func(*app.Deps)) (*trRun, app.TransformHarnessRequest) {
		t.Helper()
		const second = ".github/agents/second.agent.md"
		r, first := trPairHookRunWithAgent(t, src, tgt, trPairInPlaceAgent, wrap)
		trWrite(t, r.ws, second, trFixture(t, "utility"))
		trSaveManifest(t, r.ws, src, first, second)
		return r, r.request()
	}
}

// prepareOpenCodePairFailure is an OpenCode pair transform over two recorded agents, a skill
// and hook files.
func prepareOpenCodePairFailure(src, tgt string) func(*testing.T, func(*app.Deps)) (*trRun, app.TransformHarnessRequest) {
	return func(t *testing.T, wrap func(*app.Deps)) (*trRun, app.TransformHarnessRequest) {
		t.Helper()
		const second = ocAgentsDir + "/second.md"
		r := ocPairRun(t, src, tgt, []string{hOpen, hOpenV2}, wrap)
		trWrite(t, r.ws, second, trFixture(t, "utility"))
		trAppendEntry(t, r.ws, domain.ManifestEntry{
			Harness: src, Ref: domain.ArtifactRef{Kind: domain.ArtifactAgent, Key: "second"}, TargetPath: second,
		})
		return r, r.request()
	}
}

func pairFailureCases(directions [][2]string,
	prepare func(src, tgt string) func(*testing.T, func(*app.Deps)) (*trRun, app.TransformHarnessRequest),
) []faultingTransform {
	var cases []faultingTransform
	for _, pair := range directions {
		src, tgt := pair[0], pair[1]
		name := src + "->" + tgt
		cases = append(cases,
			faultingTransform{name: name + " source", src: src, tgt: tgt, onSource: true,
				methods: []string{"hook_plan"}, prepare: prepare(src, tgt)},
			faultingTransform{name: name + " target", src: src, tgt: tgt,
				methods: []string{"target_path", "hook_plan", "tools", "frontmatter"}, prepare: prepare(src, tgt)},
		)
	}
	return cases
}

func TestModuleFailureTransform_GhcpPair_AnyRequestFailsTheRun(t *testing.T) {
	for _, f := range pairFailureCases(trPairDirections, prepareGhcpPairFailure) {
		t.Run(f.name, func(t *testing.T) { assertEveryRequestFails(t, f) })
	}
}

func TestModuleFailureTransform_OpenCodePair_AnyRequestFailsTheRun(t *testing.T) {
	for _, f := range pairFailureCases(ocDirections, prepareOpenCodePairFailure) {
		t.Run(f.name, func(t *testing.T) { assertEveryRequestFails(t, f) })
	}
}
