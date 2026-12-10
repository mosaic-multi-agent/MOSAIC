package app

// conflict_decision.go decides every conflict item of a write flow (overwrite, skip, back up
// then overwrite) and records, for each item decided skip, a reason that states what is wrong
// with the file and how the skip was decided.

import (
	"context"
	"strings"

	"mosaic-deploy/internal/domain"
)

// File-problem phrases of a skip reason: exactly one describes the file at the target path.
const (
	skipProblemForeign    = "the file at the target path was not written by MOSAIC"
	skipProblemUnreadable = "the file could not be read"
	skipProblemModified   = "the file was locally modified"
	skipProblemNoRecord   = "Deploy has no record of writing the file at the target path"
)

// Cause phrases of a skip reason: exactly one names how the skip was decided. Only the two
// "you chose" phrases claim a choice, and they are used only for an answered question.
const (
	skipCauseAnsweredSkip    = "you chose Skip"
	skipCauseAnsweredSkipAll = "you chose Skip all remaining"
	skipCauseOption          = "--conflict skip was given"
	skipCausePromptClosed    = "the conflict prompt was closed without an answer"
	skipCauseCouldNotAsk     = "the run could not ask (non-interactive) and no --conflict was given; use --conflict overwrite or --conflict backup to replace the file"
	skipCauseDryRun          = "dry run: nothing is written, so nothing was decided; the real run asks, or follows --conflict"
)

// conflictDecisionInput carries what decideConflicts needs besides the items.
type conflictDecisionInput struct {
	Preset  map[string]domain.ConflictDecision      // decisions fixed before asking, keyed by TargetPath; nil = none
	Default domain.ConflictDecision                 // the request's ConflictDefault (--conflict); "" = none
	DryRun  bool                                    // the request's DryRun
	States  map[string]domain.DeployedArtifactState // probe result keyed by planned path; selects the file problem
}

// conflictOutcome is one conflict decision together with how it was reached.
type conflictOutcome struct {
	decision   domain.ConflictDecision
	applyToAll bool   // an answered "all:<decision>": use it for every later undecided item
	cause      string // cause phrase of the skip reason; meaningful only for DecisionSkip
}

// decideConflicts decides every ActionConflict item of items and returns the decisions keyed
// by TargetPath. Precedence per item: in.Preset, then in.Default, then the apply-to-all latch,
// then the local-modification question. For each item decided DecisionSkip it sets
// items[i].SkipReason (unless already non-empty), adds that reason to items[i].Reasons, and
// adds one GapSkippedFile{Subject: item.Ref.Key, Detail: item.SkipReason} to the TODO
// collector. Items are mutated in place; non-conflict items are untouched.
//
// A Preset skip whose SkipReason is empty gets no reason and no gap here: the executor's
// neutral fallback supplies both.
func (s *service) decideConflicts(ctx context.Context, items []domain.PlanItem, in conflictDecisionInput) map[string]domain.ConflictDecision {
	conflicts := map[string]domain.ConflictDecision{}
	var latched *conflictOutcome
	for i := range items {
		item := &items[i]
		if item.Action != domain.ActionConflict {
			continue
		}
		var out conflictOutcome
		preset, isPreset := in.Preset[item.TargetPath]
		switch {
		case isPreset:
			out = conflictOutcome{decision: preset}
		case in.Default != "":
			out = conflictOutcome{decision: in.Default, cause: skipCauseOption}
		case latched != nil:
			out = *latched
		default:
			out = s.askLocalModification(ctx, *item, in.DryRun)
			if out.applyToAll {
				latched = &out
			}
		}
		conflicts[item.TargetPath] = out.decision
		if out.decision != domain.DecisionSkip {
			continue
		}
		if item.SkipReason == "" && !isPreset {
			item.SkipReason = skipProblem(in.States[item.TargetPath]) + "; " + out.cause
		}
		if item.SkipReason == "" {
			continue
		}
		item.AddReason(item.SkipReason)
		s.deps.Todo.AddGap(domain.Gap{Kind: domain.GapSkippedFile, Subject: item.Ref.Key, Detail: item.SkipReason})
	}
	return conflicts
}

// skipProblem returns the phrase describing what is wrong with the file at an item's target
// path, chosen from its probe state.
func skipProblem(state domain.DeployedArtifactState) string {
	switch {
	case state.Foreign:
		return skipProblemForeign
	case state.ParseFailed:
		if state.ParseProblem != "" {
			return skipProblemUnreadable + ": " + state.ParseProblem
		}
		return skipProblemUnreadable
	case state.HasVersionInfo():
		return skipProblemModified
	default:
		return skipProblemNoRecord
	}
}

// askLocalModification prompts for the per-file decision on a conflicting artifact and reports
// how the decision was reached.
//
// The question presents six options: three per-file decisions (Overwrite, Skip,
// Backup-then-overwrite) and three apply-to-all variants whose Option.ID carries the
// prefix "all:" (e.g., "all:overwrite"). When the user selects a compound option the answer
// arrives as Answered with the compound OptionID; the prefix is stripped to extract the
// ConflictDecision and applyToAll is set, so the caller uses the decision for all remaining
// conflict items without asking again.
//
// Any non-Answered outcome (SkippedOne, SkippedAll, Cancelled, error) defaults to DecisionSkip
// without applyToAll, the safest choice: it never discards local edits without explicit
// consent. Its cause names the dry run, a closed prompt, or a run that could not ask.
func (s *service) askLocalModification(ctx context.Context, item domain.PlanItem, dryRun bool) conflictOutcome {
	opts := []domain.Option{
		{ID: string(domain.DecisionOverwrite), Label: "Overwrite"},
		{ID: string(domain.DecisionSkip), Label: "Skip"},
		{ID: string(domain.DecisionBackupThenOverwrite), Label: "Back up then overwrite"},
		{ID: "all:overwrite", Label: "Overwrite all remaining", Group: "Apply to all"},
		{ID: "all:skip", Label: "Skip all remaining", Group: "Apply to all"},
		{ID: "all:backup-then-overwrite", Label: "Back up then overwrite all remaining", Group: "Apply to all"},
	}
	q := domain.ChoiceQuestion{
		Question: domain.Question{
			ID: domain.QLocalModification, Subject: item.PathOnDisk(),
			Title: localModificationTitle(item), AllowSkip: true,
		},
		Options: opts,
	}
	ans, err := s.deps.Interaction.SelectOne(ctx, q)
	if err != nil || ans.Status != domain.Answered {
		return conflictOutcome{decision: domain.DecisionSkip, cause: unansweredSkipCause(ans.Status, err, dryRun)}
	}
	optID := ans.OptionID
	if strings.HasPrefix(optID, "all:") {
		d := domain.ConflictDecision(strings.TrimPrefix(optID, "all:"))
		if d == "" {
			d = domain.DecisionSkip
		}
		return conflictOutcome{decision: d, applyToAll: true, cause: skipCauseAnsweredSkipAll}
	}
	if d := domain.ConflictDecision(optID); d != "" {
		return conflictOutcome{decision: d, cause: skipCauseAnsweredSkip}
	}
	return conflictOutcome{decision: domain.DecisionSkip, cause: unansweredSkipCause(ans.Status, nil, dryRun)}
}

// unansweredSkipCause names why a conflict question that got no answer ends skipped: a dry run
// decides nothing; a closed prompt is not a choice; anything else is a run that could not ask.
func unansweredSkipCause(status domain.AnswerStatus, err error, dryRun bool) string {
	switch {
	case dryRun:
		return skipCauseDryRun
	case err == nil && status == domain.Cancelled:
		return skipCausePromptClosed
	default:
		return skipCauseCouldNotAsk
	}
}
