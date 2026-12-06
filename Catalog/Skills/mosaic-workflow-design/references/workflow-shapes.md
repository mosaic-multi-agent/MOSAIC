# Workflow Shapes

Reusable structures for MOSAIC workflows: what each one is for, how it works, when it fits, and what it costs. The workflow format decides how each is written down; this reference covers only why and when. The examples are invented to illustrate each shape.

## Contents

1. Creator-reviewer loop
2. Approval after convergence
3. Decompose, then execute: plan-driven blocks and emergent blocks
4. Integration check after a block
5. Multi-pass and focused research
6. Fan-out and consolidation
7. Script-mediated consolidation
8. Toolchain interposition
9. Evidence, evaluation, synthesis
10. Retrieval instead of ingestion
11. Groups per iteration (agent-directed routing)
12. Anti-patterns
13. Structural observations
14. Composing shapes

---

## 1. Creator-reviewer loop

**Intent.** Artifact quality is assured by automated review before any human or downstream agent sees the artifact.

**Mechanism.** A creator writes an artifact, and a separate reviewer checks it. Findings route back to the creator, and the loop repeats until the reviewer passes; then the workflow advances.

```
creator -> reviewer --pass--> next step
              \--findings--> creator
```

**When.** Almost every artifact that later work builds on: requirements, plans, designs, tests, code, analyses.

**Pairing models.** When creator and reviewer run on different models:
- A stronger reviewer finds more per round, so the loop takes more rounds and the final quality is higher.
- A stronger creator converges in fewer rounds. A weaker reviewer still finds relative issues, so it is not a no-op.
- Cross-family pairing brings angle diversity: different families have different blind spots, so the pair catches a broader class of issues regardless of which side is stronger.

Which side should be stronger is situational. The clearest lesson is to use different model families for creator and reviewer when possible.

**Trade-offs.** Convergence is not guaranteed, since a weak creator or an over-strict reviewer can cycle; the orchestrator's limit on rounds is the backstop. The reviewer must judge what the creator can fix. A finding about an upstream artifact (a requirements gap found in plan review) belongs to that artifact's producer, not to the local loop.

---

## 2. Approval after convergence

**Intent.** The human approves the version creator and reviewer agree on, not every intermediate draft.

**Mechanism.** An `approval-presenter` row follows the reviewer's pass. It performs no analysis: it presents the converged artifact and records the human's approval on it. An objection goes to the creator, which resets the loop; the loop converges again and returns to the presenter.

```
creator -> reviewer --pass--> approval-presenter [human] --approved--> next step
              \--findings--> creator        \--objection--> creator
```

**Why not the alternatives.**
- Gating the creator row shows the human drafts the reviewer would have rejected anyway.
- Gating the reviewer row fires on every round, including rounds that guarantee rework. It also has the human approve an artifact that is not among the reviewer's own outputs, so the approval cannot be recorded on it.

The presenter fires once per convergence and owns the approved artifact.

**Trade-offs.** One extra row per gated loop. The presenter must stay analysis-free: if it evaluated, it could contradict the reviewer's pass and break the convergence.

---

## 3. Decompose, then execute

**Intent.** A task too large for one invocation is broken into units, each unit is executed in isolation, and the results are optionally consolidated.

**The core decision:** is the list of units known before execution starts, or discovered during it? Both variants run the units as block iterations from a schedule; they differ in how the schedule comes to exist.

### Plan-driven blocks

**Mechanism.** A planner analyses the requirements and research up front and writes the block schedule plus a plan per unit. Each iteration runs the same rows (or the group its approach selects, see 11) on unit-scoped artifacts.

```
planner -> plan review -> [block: per unit, the unit's rows] -> integration check
```

**When.** The scope is understood well enough to enumerate the units before work begins. Feature development against a researched codebase is the canonical case.

**Trade-offs.**
- It works best at a certain size of work. Too small, and the planner over-specifies, wasting rounds of review on scrutiny the change did not need. Too big, and the plan stays too vague to pin down real scope, so execution agents inherit under-specified direction and quality drops gradually rather than failing outright.
- Units are isolated. A dependency across units must travel through the plan or a progress artifact, because one iteration does not see another's artifacts unless they are provided.

### Emergent blocks

**Mechanism.** There is no separate planning step. A bootstrap row analyses the scope and writes the initial iterations. Iterations append deeper iterations as they discover them, and `Depends On` keeps the order (one tier waits for the tier above). The block exits only when every iteration, including those added during the run, is done.

```
bootstrap -> [block: tier 1 iterations -> append tier 2 -> append tier 3 ...] -> consolidation
```

**When.** The structure of the work emerges only by analysing the subject. Documentation generation is the canonical case: how many subsystems need a document is unknown until the codebase has been read.

**Trade-offs.**
- Total work is not known up front.
- Iterations that append to one shared schedule cannot safely run in parallel, because concurrent writes lose rows. A lost row is work that silently never happens. Run them sequentially, or give each branch its own schedule.
- Ordering constraints may apply inside the emergent structure. For example, corrections run bottom-up, so a summary is corrected only after the documents it summarises.

---

## 4. Integration check after a block

**Intent.** Each iteration was reviewed on its own, and one check now looks at the whole: regressions, cross-unit mismatches, requirements no single unit owned.

**Mechanism.** A checking row follows the block's exit. Completed iterations are frozen, so its findings go to the block schedule's producer, which adds fix iterations. The block is entered again and runs only the new iterations, then the check repeats.

```
planner -> [block] -> integration check --findings--> planner (adds fix units) -> [block] ...
```

**When.** Whenever units are built separately but must work together: a test suite run after staged implementation, or a fit check over a set of agents written in parallel.

**Trade-offs.** The check must read the whole result, not just the planned parts, or it misses exactly the unplanned impacts it exists for. The planner needs enough context to place a finding in a new unit, and it may decline a finding that is out of scope.

---

## 5. Multi-pass and focused research

**Intent.** Research context is built incrementally, each pass going deep on one concern, instead of one monolithic pass that stays shallow everywhere.

**Mechanism.** The same research agent runs several times under different mode qualifiers (general, then architecture, then contracts, for example). Each pass reads the earlier research and writes its own focused artifact.

**When.** The later work needs depth on distinct concerns that one invocation cannot cover well together. Focused passes can also follow planning, so they research exactly the units the plan created and the scope the user approved.

**Trade-offs.** Every pass is a full invocation, so the benefit must justify it. Two passes (general plus one focus) are often enough, and three is a practical ceiling. Order matters, because later passes depend on earlier artifacts. When a single read answers the question, no research row is needed at all.

---

## 6. Fan-out and consolidation

**Intent.** Independent tracks of work run in parallel, and their outputs are merged into one result.

**Mechanism.** Use forks and a join for parallel work known when the workflow is written (two fixed reviews of different concerns, say). Use a block for parallel work whose list a planner decides per run (one iteration per product, per module, per audit type). A consolidating row after the join or the block reads the partial outputs and writes the unified artifact.

```
          +- track A -+
start ----+- track B -+--> consolidate
          +- track C -+
```

**When.** The tracks really are independent, and the consolidation is a distinct step: merging, deduplicating, synthesising.

**Trade-offs.**
- The consolidator's window is the bottleneck. Many or large partials overwhelm it; see 7.
- Every track must finish before consolidation, so one slow track holds up the rest.
- Duplicate judgments across tracks belong to one owner after consolidation, not to every track.

---

## 7. Script-mediated consolidation

**Intent.** A consumer can consolidate more partial output than it could read into its window, because scripts do the mechanical part.

**Mechanism.** It has two parts, and both are required:
1. **Producers write to a shared schema.** Every producer writes structured data (JSON embedded in markdown, for example) in a shape all sides read from one template artifact. No producer invents its own shape.
2. **The consumer learns the shape from one sample and scripts the rest.** Scripts do the parsing, grouping, merging and sorting. Semantic judgment (are these two findings the same point?) goes to an agent that can hold the consolidated result in one window, often a separate row after the merge.

**When.** A fan-out produces dozens of partial files with hundreds of entries.

**Trade-offs.** The schema must be stable and shared, and a change to it reaches every producer and the consumer at once. The consumer needs to run scripts. If even one producer writes freelance output, the consumer is back to reading each file.

---

## 8. Toolchain interposition

**Intent.** Complex build, import and deploy mechanics stay out of the writing and reviewing agents' context.

**Mechanism.** A dedicated mechanical agent sits between a writer and its reviewer. It builds, imports and deploys, and records what it deployed. The reviewer then executes and judges.

```
test writer -> build step -> test reviewer
implementer -> build step -> implementation reviewer
```

**When.** The toolchain is not reachable by ordinary shell commands: proprietary IDEs, device deployment, automation interfaces, cross-compilation. When a plain build command works from the shell, the extra step is cost without benefit.

**Trade-offs.** It roughly doubles the invocations per unit. Its failure mode is clean, because the build either succeeds or not, and findings go back to the writer.

---

## 9. Evidence, evaluation, synthesis

**Intent.** Comparative analysis stays fair and evidence-based because gathering, judging and integrating are strictly separated.

**Mechanism.** It runs in three tiers, each wider than the last:
1. **Evidence, verdict-free.** Per entity and per dimension, document what is, with no quality judgment.
2. **Per-dimension evaluation.** Compare all entities within one dimension.
3. **Synthesis.** Integrate all dimension comparisons into one analysis.

**Why strict separation.** An evidence gatherer that evaluates frames the comparison before it starts. A synthesis with no per-dimension step must hold too much and compares shallowly.

**Trade-offs.** Invocations scale with entities × dimensions, plus dimensions, plus one. A planner that agrees with the user which dimensions to run keeps the cost to what the comparison needs.

---

## 10. Retrieval instead of ingestion

**Intent.** Large, changing external documents are reached at run time through retrieval tooling, instead of being ingested into a knowledge base first.

**Mechanism.** A research agent specialises in retrieval discipline, not in a retrieval tool: query, extract, identify every dangling reference, re-query, and stop only when none remain. Which tools exist and how they behave arrives through injections.

**When.** Choose it over ingestion when:
- the sources are too dense for lossy summarisation (every line may be load-bearing)
- they change too often for a knowledge base to stay current
- they vary in format or membership between projects

**Trade-offs.**
- Retrieval quality becomes the workflow's dominant risk, and it lives outside the agents. Mitigate it with source locators on every extracted statement, so a human can spot-check, and with an independent review of whether the retrieved context is sufficient.
- The workflow cannot run without the retrieval tool. State that dependency where users choose the workflow, not inside an agent's tool list.

---

## 11. Groups per iteration (agent-directed routing)

**Intent.** An agent influences which rows run for each unit by choosing from a closed vocabulary that the workflow defines.

**Mechanism.** The workflow defines groups of rows and maps approach tokens to orderings of groups. The schedule's producer, usually a planner, writes one token per iteration. The orchestrator resolves the token to its groups without interpreting it. For example, a test-first unit runs the test group then the implementation group, an implementation-only unit runs one group, and an audit unit runs the one audit type its token names.

**When.** Units differ in approach or in kind, but every possible path is known when the workflow is written. One block can then serve all of them without duplicating rows.

**Trade-offs.**
- The vocabulary is closed. A new selection needs a workflow change, and often a change to the producer's own list of tokens too; all of these must agree.
- An invalid token is a silent misconfiguration: nothing runs for that unit. The producer must be given the vocabulary explicitly.
- Readers must cross-reference the mapping to see what runs.

Groups answer which rows run within a unit. Decomposition (3) answers how the work becomes units. The two are independent and often combined.

---

## 12. Anti-patterns

**Skipping quality gates for speed.** A "quick" workflow without research, without regression tests or without requirements. Small fixes are exactly where unverified assumptions and missing regression coverage bite. A lighter workflow cuts scope (fewer units, a simpler plan), never gates (review, tests, requirements verification).

**Gating the creator instead of the converged result.** Marking a creator row for human approval makes the human review every draft, including those its reviewer would have rejected, and spends human attention on unconverged work. Use approval after convergence (2).

**Project configuration as a run artifact.** An invented input artifact carrying one project's conventions or formats. It has no producer, it ties the workflow to one project, and it is re-read on every dispatch. It belongs in an injection.

**Resume-from-phase variants.** Copies of a workflow that start from a later phase. Native run continuation already resumes a run.

---

## 13. Structural observations

These are recurring motifs worth naming. They are less settled than the shapes above.

**Interface bookends.** The same interface agent appears at the start, under one mode qualifier, to retrieve external context, and at the end, under another, to post results back. Whether posting needs its own gate depends on whether *when* to post matters separately from *what* to post. A gate on the posting row itself could only show what is already public, so timing is decided at the gate before it. The run works on a snapshot: the external system may change between retrieval and posting, and pinning references at retrieval (with a check before posting where moved state would misplace output) makes that assumption cheap to verify.

**Complementary workflow pairs.** A long workflow split at a natural boundary into a head and a tail, each a standalone workflow. A part earns its own workflow only when it answers a distinct request: "produce a design without implementing it" is one. A resume point is not.

---

## 14. Composing shapes

Most workflows combine several shapes. They compose along a few recurring lines:

- **Loops inside everything.** Creator-reviewer loops (1) appear at every phase. Approval after convergence (2) caps the loops whose output a human must sign off.
- **Plan, block, check.** A planner writes a schedule (3), the block runs a loop per unit, and an integration check (4) sends findings back to the planner. Groups (11) vary the rows per unit. This is the backbone of staged build and audit work.
- **Research feeding planning.** Multi-pass research (5) runs before planning for general context, or after it to concentrate on the units the plan created.
- **Fan-out with consolidation at scale.** Parallel tracks or block iterations (6) whose partials outgrow one window use script-mediated consolidation (7), with semantic judgment in one owner afterwards.
- **Comparison.** Evidence, evaluation and synthesis (9) map onto three blocks in sequence: per entity, per entity × dimension, per dimension. A synthesis row and its review follow.
- **External boundaries.** Interface bookends (13) wrap the core of a workflow that works on an external system. Retrieval (10) replaces ingestion where sources are large and changing.

An invented example: a workflow that audits a code change and posts comments might retrieve the change and its threads (bookend), run general research then focused passes, have a planner write one unit per audit type and area (plan-driven block, groups by audit type), run creator-reviewer loops for the riskier audit types, consolidate the partial comment queues with scripts, deduplicate in one owner behind a single human gate, and post.
