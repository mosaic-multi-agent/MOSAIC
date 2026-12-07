---
name: mosaic-workflow-design
mosaic_version: 1.0.1
description: Craft knowledge for designing MOSAIC workflows - context engineering as the lens for splitting work across subagents, generic workflows versus project-specific injections, closing a subagent gap cheapest first, workflow shapes and their anti-patterns, human gates, fix targets, infrastructure work, block schedules, what requirements must settle, and what an agent spec must state. Use when eliciting, designing, reviewing or verifying a MOSAIC workflow, or when choosing which subagents, rows, blocks, forks or gates a workflow needs.
---

# MOSAIC Workflow Design

How to design a good MOSAIC workflow: how to split work across subagents, what each one gets at dispatch, where humans step in, where review findings go, and how all of it is expressed with MOSAIC's mechanisms. The workflow format, its validity rules, artifact naming and the communication protocol live in the design documents. This skill assumes you follow them and never repeats them; where a decision below depends on one of their rules, the format decides.

The same knowledge serves whoever elicits requirements, designs, reviews or verifies a workflow. Each applies it from its own role. A reviewer treats each failure of it as a finding, within its own scope. A point the requirements or the spec have settled is not a defect of the work. Where it conflicts with this guidance, the reviewer names the conflict for the owner of that decision.

**Contents:** 1 Context engineering · 2 Generic workflows, project-specific deployments · 3 Closing a subagent gap · 4 Workflow shapes · 5 Human gates · 6 Fix targets · 7 Infrastructure work · 8 Block schedules in practice · 9 What requirements must settle · 10 Agent specs · 11 Accumulated lessons

---

## 1. Context engineering

Every workflow decision is a context decision: what is in each agent's window when it is dispatched, and what it can reach precisely from there. Specialized agents, blocks, focused research passes and separate reviewers all exist to manage context. Judge every row, split and handoff by these properties:

- **Sufficient at dispatch.** Through its instructions, injections and inputs, the agent has everything its work needs, either as content or as precise pointers. A stage plan that names the files to touch is a pointer: the agent reads the right files at once instead of searching for them.
- **Neither overflowing nor underused.** One invocation must hold its inputs plus the work. When it cannot, split: use a block when the work repeats over units, and focused passes when it spans concerns. Every split costs an invocation and a lossy handoff, because the next agent knows only what the artifact carries. Do not split work that one window holds comfortably unless the split buys clean context.
- **Clean.** Context an agent does not need degrades it. An evaluator shown a verdict is anchored by it. A creator reviewing its own work shares its blind spots. A narrow agent fed broad material loses focus. Separate agents exist as much to keep context out as to put it in.
- **Artifacts are the seams.** A handoff carries conclusions, decisions and pointers, not transcripts. A good seam yields an artifact someone could review or approve on its own.
- **The orchestrator has a window too.** It reads block schedules, never per-iteration detail. Anything large lives in artifacts that only subagents read.

An agent holding exactly its context does better work, and can often run on a cheaper tier.

---

## 2. Generic workflows, project-specific deployments

A workflow and the agents it routes to know nothing about any one project. Project specificity is added at deploy time, never at run time: through injections in the agents, through deployment configuration (harness, tool mapping, tier-to-model mapping), and through the choice of what is deployed at all.

**The test:** does this content change during a run, as a result of an agent's work? If yes, it is a run artifact and belongs in the table. If it would be identical on every run for a given project, it belongs in an injection and is filled once at deploy.

**The failure mode** is inventing an input artifact to carry project configuration: a `Conventions.md`, a `TestProfile.md`, a `DomainGlossary.md`. It looks like decoupling and is the opposite:
- The workflow now names an artifact only one project has.
- The artifact has no producer: it is neither a seed the task supplies nor the output of an earlier row.
- It duplicates the injection mechanism, which is filled once and preserved across updates.
- It costs context on every dispatch to re-read what could have been in the agent's instructions.

When a needed injection does not exist, adding one is a change to the agent, not to the workflow (section 3, option 3). Users describe their goal in their own domain's terms. Keep that detail, but keep it apart as injection material, and record it in their words, not as workflow shape.

---

## 3. Closing a subagent gap, cheapest first

For each step that no existing agent obviously covers, take the first option that works:

1. An existing agent as it is.
2. The same agent with a mode qualifier, given a narrower task.
3. An existing agent plus an injection, when what is missing is project knowledge rather than capability. Adding an injection region is the harmless kind of change.
4. A new agent.

Never reshape an existing agent's scope or behaviour: other workflows depend on it as it is. An agent that nearly fits is a reason for a new agent. A generic, widely shared agent is also not taught one workflow's needs through its injections, because an injection applies to every workflow deployed alongside, so that need is a dedicated agent too.

---

## 4. Workflow shapes

Each shape below is a one-paragraph summary. **When a design needs structure beyond reusing an existing workflow, or when you are judging such structure, read `references/workflow-shapes.md`**: it holds each shape's mechanism, when it works, its trade-offs, the anti-patterns and how shapes combine.

- **Creator-reviewer loop.** A creator writes, a separate reviewer checks, and findings return to the creator until the reviewer passes. This is the default quality mechanism. The reviewer must be able to act only within findings the creator can fix.
- **Approval after convergence.** Human approval sits on an `approval-presenter` row reached only when the reviewer passes. The human sees the converged result once, not every draft.
- **Plan-driven blocks.** A planner enumerates the units up front and writes the block schedule; each iteration runs the same rows on one unit.
- **Emergent blocks.** The units are discovered while running: a first row writes an initial schedule, and iterations add more as they find them.
- **Multi-pass and focused research.** The same research agent runs several times with mode qualifiers, each pass going deep on one concern and building on the earlier passes.
- **Fan-out and consolidation.** Independent work runs side by side and a consolidating row merges it. Use forks for work known when the workflow is written, and blocks for work a planner decides per run.
- **Integration check after a block.** One check over the whole result after the block exits. Its findings go to the planner, which adds fix iterations.
- **Groups per iteration.** Iterations that need different row orderings or different agents choose them through groups, picked by a token the schedule's producer writes.

**Anti-patterns:** gating the creator instead of the converged result (the human reviews drafts the reviewer would have rejected anyway), and skipping quality gates for speed (a lighter workflow cuts scope, never review, tests or requirements).

---

## 5. Human gates

A gate costs the user's time and stalls the run, so each one must protect something.

**Gates add value** where:
- a decision only a human can make: scope, goals, trade-offs, what is out
- an artifact a human must sign off before work builds on it, such as the design or the plan
- an action outside the run that cannot be undone, such as writing to an external system

**Gates add only waiting** on:
- automated checks (test runs, builds, format checks)
- every round of a review loop
- material too large or dense for a human to judge by reading

A defect in such material surfaces more usefully one step later, in a structured artifact.

**Presenter row versus creator row set to `TRUE`.** Setting the creator's own row to `TRUE` shows the human every draft, including those the reviewer would have rejected. An `approval-presenter` row after the reviewer's success fires once per convergence. Because the approved artifact is among its outputs, the approval is recorded on that artifact. An objection goes to the creator, the loop runs again, and it returns to the presenter. The presenter performs no analysis: if it evaluated, it could contradict the reviewer's pass. Use the presenter for sign-off on converged work.

A gate is an output review: it runs after the row's work. On a row that publishes externally, it could only show what is already public, so put the gate on the row before the one that publishes. Approving a raw queue of a hundred items is not a practical review; approving the pruned result plus a log of what was removed is.

---

## 6. Fix targets

- **Findings go one hop upstream,** to the producer of what is wrong: usually the reviewer's own creator. They do not go further back on speculation.
- **After a block has exited, findings go to the block schedule's producer.** Completed iterations are frozen, so the producer adds fix iterations that run when the block is entered again.
- **The table declares the typical target.** Everything off the happy path, such as a review tracing a defect to the plan rather than the code, is the orchestrator's routing decision. A workflow does not try to encode every exception.
- A row whose right target depends on the situation (one cell can name only one) leaves it undeclared and lets its status message say where the problem is.
- A row with a fix target needs an agent that can actually return findings, and a target that can act on them.

---

## 7. Infrastructure work

Checkpointing, committing and run review are fired by triggers at run events, never by rows. Recognize a requirement that asks for one: "commit after each stage", "snapshot before the risky step", "review how the run went". Record it as a wanted infrastructure behaviour and name the infrastructure agent, instead of adding a row.

---

## 8. Block schedules in practice

- **The producer must actually be able to write the schedule** in the shape the format requires, including any tokens the groups use. Check this against the producing agent's output shape, or put it in that agent's spec. A block whose schedule no agent produces cannot run.
- **The producing row runs before the block.** In an emergent block, a bootstrap row writes the initial iterations.
- **Choose iteration IDs that read well in run logs.** A reader should know from the ID alone which unit an iteration is about (`Acme-Security`, `auth-module`), not just its position (`3`).
- **Use `Depends On` when iterations touch shared files,** and to impose order where it matters (one tier before the next, corrections from the bottom up).
- **Iterations that write a shared artifact cannot safely run in parallel.** Concurrent writes overwrite each other: rows and flags disappear silently. Give each iteration its own artifacts, or make the iterations sequential.
- **Name per-iteration artifacts so that no wildcard in another block can match them.**

---

## 9. What requirements must settle before design

A design step that runs without the user turns every unsettled question into a silent decision. Before design, each of these is answered, explicitly delegated to the designer, or explicitly left open:

- **Steps,** and what each one produces (as content, not file names). Whether two steps are really separate: a split must earn its invocation and handoff.
- **Seeds:** what the run's user supplies at the start.
- **Quality gates:** what is reviewed, against what, and where findings go back to.
- **Human gates:** where the user wants to stop and approve, and where not, with what each gate protects.
- **Repeated and parallel work:** what repeats per unit, what the units are, who decides the list, whether units differ in approach, and what runs side by side.
- **Run events:** work wanted at events rather than as steps.
- **Overlap** with existing workflows and agents, and the user's decision on each.
- **What the user delegates.**

Project detail is kept apart as injection material, in the user's words. Requirements challenge the goal rather than transcribe it. Ask whether an existing workflow already does this, whether a step is really two, and whether a gate is worth its cost. A requirement the user never questioned is the one most likely to be wrong. Anything the format cannot express is flagged, because a workflow cannot extend the format.

---

## 10. Agent specs

A spec for a missing subagent, or for an injection region added to an existing one, states what the agent must do, not how its instructions are worded:

- **Single responsibility,** in one sentence.
- **Inputs by role** and content, and what the agent needs from each.
- **Outputs,** and the shape downstream rows rely on, including a block schedule's shape when the agent produces one.
- **What counts as a finding,** for a reviewer.
- **Its context:** what it needs at dispatch, what it reaches by pointers, and what must be kept out.
- **Project knowledge** it needs, and the injection that should carry it. A producer and its reviewer needing the same content get the same region.
- **For a modification:** what changes, and what must stay unchanged for every other workflow that uses the agent.
- **The existing agents considered,** and why each does not fit.
- **A background section** with its row and neighbours, artifact names, gate setting and fix target, marked as being for checking fit only. The agent itself never names these.

**Left to the agent's author:** wording, process, status mapping, the final injection set, tools and tier. An author who sees a better design raises it with the spec's owner; the owner judges it on its merits and records the decision.

---

## 11. Accumulated lessons

- **A regression check reads the whole result.** A final test-running row exists to catch impacts nobody planned, so its inputs never narrow the scope. It reads the requirements (where the user accepts known failures) and the plan only for orientation. Matching a failure to a unit is the planner's job.
- **Research is not its own row when a single read suffices.** If an agent can check what it needs from a registry or one document itself, a separate research row adds an invocation and a lossy handoff for little.
- **Give every row its scope.** A row with no inputs, under a generic task message, has to ask what it is for on every run.
- **Pin external state once.** When a workflow works against an external system that can change during the run, one row records the references (commits, IDs) and every later row uses them. Keep that record small and free of intent-bearing text: a global input that carries a description anchors every stage agent and widens its task.
- **One owner per judgment.** Splitting the same judgment across several agents copies its rules into each, the copies drift, and some decisions end up where no human sees them.
- **Keep open-ended reasoning apart from mechanical compliance.** Enumerating what must be covered and rendering it into a strict format are different work. Merged, they produce perfectly formatted output with coverage holes nobody can see, because what was never conceived leaves no trace.
- **Specialize where guidance differs; stay generic where the discipline is the same.** Injections are set at deploy, not per dispatch. Work that needs different guidance per unit needs separate agents or mode qualifiers. Work whose discipline is identical across units needs one agent.
- **Make a rule structural where possible.** An agent that must never ask the user is safest without the tool to ask, and a fix target that cannot exist is better left undeclared than worked around.
- **Resumable work needs a record.** An agent that may run out of room writes what it has done, so the next invocation continues rather than restarting.
- **The standard stays outside what the workflow writes.** A workflow that writes catalog content must not be able to change the documents it is measured against, or the standard drifts with the thing being measured.
- **Don't add a step that duplicates a gate already in place.** For example, a smoke test that catches only what each file's reviewer already catches costs setup and a row for nothing.
