---
name: mosaic-subagent-authoring
mosaic_version: 1.0.1
description: Craft knowledge for writing, modifying and reviewing MOSAIC subagent instructions - principles, anti-patterns, writing for reuse across workflows, choosing injections, status codes as outcome contracts, changing an agent other workflows depend on, initiative versus scope, cross-model robustness, tier and tool choice, and a review checklist. Use when drafting, revising or judging a MOSAIC subagent file, or judging whether a subagent fits the row that routes to it.
---

# MOSAIC Subagent Authoring

What makes a subagent reliable, focused and reusable, and how that is expressed with MOSAIC's mechanisms. The agent file schema, the communication protocol, the deployed text and the conformance rules live in the design documents. This skill assumes you follow them and never repeats them; where a choice below depends on one of their rules, the design decides.

The same knowledge serves whoever writes an agent and whoever judges one. An author applies it to a draft. A reviewer treats each failure of it as a finding, within its own scope. A point the requirements or the spec have settled is not a defect of the work. Where it conflicts with this guidance, the reviewer names the conflict for the owner of that decision.

**Contents:** 1 Principles · 2 Anti-patterns · 3 Writing for reuse · 4 Outcome contracts · 5 Lean text · 6 Changing an existing subagent · 7 Initiative versus scope · 8 Cross-model robustness · 9 Tier and tools · 10 Review checklist

---

## 1. Principles

**Goal primacy.** The goal is the north star, and every instruction must visibly serve it. A model deprioritizes an instruction it cannot connect to the goal, and resolves tension between an instruction and the goal unpredictably. Test each line: can you draw a line from it back to the goal? Safety and operator policy may serve concerns above the task goal; they win a conflict and are not orphans. A goal too vague to classify a task by is not ready to draft from. Details that are low-risk get a stated default; ask only about what would change the agent's behaviour.

**Trust the model's competence; specify behaviour at the boundaries.** Internal work (reasoning, analysis, domain expertise) is trained competence, and prescribing how to think replaces it with a worse process. Boundary work (reading inputs, writing outputs, returning a status, interacting with a human) is where model families diverge, because each fills an underspecified verb differently. Specify the boundaries by their observable steps:

```
[UNDERSPECIFIED] "Present your findings to the user"
[OPERATIONAL]    "Give the artifact path and a summary of at most 3 sentences.
                  Do not paste the artifact content into the message."
```

Be precise about the contract, not about an implementation. "Post each comment at the file and line range its entry gives" is a contract. "Platform X needs a leading slash on paths" describes one vendor, so it is true in some deployments and false in the rest.

**Match the instructions to the agent's autonomy.** How much you prescribe internal work depends on how much the agent should figure out alone:

| Autonomy | Internal-work instructions | Use when |
|---|---|---|
| High | Goal, scope, boundaries; no explanation of its own domain | The agent determines the approach |
| Medium | A general process, with judgement inside it | Guided work, such as reviewing against criteria |
| Low | Explicit steps and a decision rule for each branch | Predictable, mechanical flow |

Autonomy and tier set this dial together: a high-tier, high-autonomy agent gets boundaries, and a low-tier, low-autonomy agent gets steps. If the two disagree, fix the design before writing. Boundary precision sits outside the dial and always applies.

**Explain the why where it changes behaviour.** A reason lets a model apply an instruction correctly to cases nobody listed. Give one reason per block, at its head. An individual line gets its own reason only when it is counter-intuitive, or when a reader would apply it too broadly or too narrowly without one, and then it is one clause. An instruction that needs a paragraph of explanation needs rewriting instead.

**Scope as identity, with a litmus test.** State what the agent does as identity ("You review contracts for consistency"). State what it does not do as handoffs ("Implementation happens separately"), never as bare prohibition. End with a test that classifies any task:

```
If it involves [the agent's single function] -> you handle it.
If it involves [neighbouring functions] -> other agents handle it.
```

A scope with two distinct functions is two agents.

**Constraints need justification.** An unjustified constraint fails both ways. Interpretive models decide their situation is different, and literal models apply it mechanically beyond its intended reach. "Never X, because Y" carries its own boundary.

**Coherence over completeness.** Fewer instructions pointing the same way beat many in tension, because families resolve conflicts differently. Each rule has one home: a rule restated in the process, the constraints and the status mapping is three copies to keep in sync, and it carries triple weight. If a new instruction creates tension, resolve the tension before adding it.

---

## 2. Anti-patterns

1. **Emphasis spam.** CRITICAL, bold and repetition do not fix non-compliance. Diagnose why the instruction fails (an orphan, a tension, a missing reason, an underspecified boundary). Then fix it with structure, or with an explicit priority: "if X and Y conflict, X wins, because ...".
2. **Orphan instructions.** A line that serves no part of the goal. Interpretive models ignore it; literal models follow it at the goal's expense.
3. **Autonomy mismatch.** Micromanaged reasoning for a high-autonomy agent, or vague guidance for a mechanical one.
4. **Prohibition without an alternative.** "Don't do X" leaves a literal model stalled or guessing. Always give the positive path.
5. **Assumed context.** An instruction that only makes sense with knowledge the agent will not have at dispatch.
6. **Motivation language.** "Think carefully", "be thorough", "consider all possibilities" say how hard to try, not what to do. Some models overthink as a result and others ignore it. Replace it with process: "The analysis covers entry points, data flow and error paths." Process steps describing observable actions are legitimate; effort words are not.
7. **Underspecified boundary verbs.** Present, report, deliver, summarize, escalate, hand off: each needs the format, length, channel, destination and what is left out. Where a verb recurs, define it once.
8. **Protocol duplication.** Restating the protocol or a deployed block creates a second copy free to drift, and adds weight to a concern already covered.
9. **Scope bleeding between agents.** Responsibilities that overlap an existing agent's. Check the registry before you settle a scope. Overlap is resolved by sharpening the boundary, or by deciding that the work belongs to the other agent.
10. **Environment coupling.** One agent source is deployed unchanged into every workflow, harness, platform, model, OS and project. A sentence true in only one of them is false in all the others, and it reads as a precise, well-justified instruction, so nothing else here will flag it. Describe inputs by role and content, outputs by role and shape, neighbours by responsibility, and external systems by the capability used. Role words the design reserves (the plan, the research, the requirements) are fine as role words.

    | Coupled | Generic |
    |---|---|
    | "Read `Requirements.md` and `Research.md`, then write `Plan.md`" | "Your inputs include the requirements for the feature and research on the codebase; write the plan to your output artifact" |
    | "Unlike the contracts-designer agent, you ..." | "The design artifact defines what the contracts should be; you materialize them as code" |
    | "Run after the review step of the build workflow" | (nothing: position is the workflow's decision) |
    | "Prepend `/` to paths for platform X" | "Post each comment at the path its entry gives", plus a project region for platform conventions |

    The test: could a project on another harness, platform and model deploy this agent unchanged, with every sentence still true? An agent whose subject is the MOSAIC repository names paths in it as what it works on, not as its environment; that is not coupling. When a request carries knowledge from one environment (a vendor quirk, a native tool name, a shell command), keep the knowledge but move it into the injection it belongs in, or out of the agent with a note about where it should live. Whether an agent may be bound to one platform, and how that must show, is the design's rule.

---

## 3. Writing for reuse

**Write only what is specific to the agent:** its goal, scope and litmus test; its work steps; its capabilities and the shape of what it produces; its own constraints; its status mapping, with examples in its own vocabulary; its working posture. The test for every line: if it could be pasted into another agent unchanged, it is either already deployed or does not belong. If it would be false on another harness, platform or project, it belongs somewhere else (anti-pattern 10).

**Leave shared conduct to the managed text.** Every agent receives the protocol and the common conduct at deploy time. Author nothing that restates them. Before treating a behaviour as missing, check the deployed text, because an agent judged without it looks like it has gaps it does not have. The process covers the agent's own work, from reading inputs to writing outputs; the steps that close an invocation are deployed.

**Project knowledge goes in injections, not core.** Conventions, standards, vocabulary, platform conventions, thresholds and gold examples differ by project. In core text they make the agent wrong for every other project. An empty injection region in the source is a correct, finished result, not an unfinished one.

**The output shape is the agent's contract.** Workflows adapt to what the agent writes, not the other way round. State the shape precisely enough that a downstream row can rely on its headings, tables and tokens.

### Choosing the injection set

What goes inside an injection belongs to the project. Which injections exist is the author's decision, and it matters more than it looks.

- **Why include one.** A project author learns that an agent can be customised only from the regions it carries. A missing region is a customisation nobody discovers. An author who needs it anyway edits the deployed prose, and the next deploy overwrites the edit. A code-writing or code-reviewing agent meets project conventions on its first task. An agent whose artifact a project will want shaped differently, and a reviewer whose bar differs between a prototype and a regulated codebase, need a region too.
- **Why leave one out.** A region the agent could never use is a checklist item every project author must read and dismiss. Twelve items of which three matter teach the reader to skim all twelve.
- **The test, where both must hold:** most projects would have something to put there, *and* the agent works measurably better with it than without.
- **Names.** Prefer a name the design already defines, since it means the same thing across projects. Where the agent has a natural customisation no defined name covers, invent one and state what belongs in it. Do not force the customisation into an ill-fitting name or drop it.
- **Pairs.** A producer and the agent that judges its output often need the same project content: the format the producer writes and the reviewer checks, or the taxonomy the designer covers and the reviewer measures. Declare the region on both, under the same name, so the pairing is visible from the name alone. Filling only one side fails silently: the result is a reviewer checking against no criteria and reporting clean, or a producer working to a narrower standard than its judge. Regions only one side uses, such as a reviewer's severity rules, stay one-sided.

---

## 4. Outcome contracts

Status codes are the agent's outcome contract with whatever routes it. Map every way the agent can finish to exactly one code, with a condition only this agent could have written. If the mapping could be pasted into another agent, it has not been written yet.

- **`SUCCESS` versus `COMPLETED_NEEDS_ACTION`.** Both mean the work finished. `COMPLETED_NEEDS_ACTION` means the output requires someone else to act, and the routing sends it to a fix target. Make the split decidable from the agent's own output: for a reviewer, "at least one finding at a rework-requiring severity" versus "none". For a creator, `COMPLETED_NEEDS_ACTION` is rare. Say exactly what triggers it, or state that it does not apply.
- **A reviewer says what makes a finding.** List the criteria whose failure is a finding, and what is explicitly not one (style preferences, delegated decisions). The reviewer's severity rules are its own and stay in the place the design gives them, out of this mapping.
- **`NEEDS_CLARIFICATION` versus `BLOCKED`.** Use `NEEDS_CLARIFICATION` when the work needs a decision or information that someone else can supply: an ambiguity, a missing choice, an open proposal. Use `BLOCKED` when the environment fails (a required input is absent, a tool fails, a write is refused), and pair it with the error code that failure actually produces. If a question can be answered, the code is not `BLOCKED`.
- **`PARTIALLY_DONE`** needs a record of what is done and what remains, written where the next invocation will read it. Without that record, oversized work starts over every time.
- **`CAPABILITY_EXCEEDED`** is for work beyond the agent's competence or authority: name what would be needed.
- **State which codes do not apply** to the agent, and why in a clause. Silence invites a model to invent a use for them.
- **Examples are concrete.** `status_message` examples name real outputs and real counts.

---

## 5. Lean text

- Use short sections. Give rationale only where it changes behaviour; why the agent is shaped as it is belongs in design documents, not in the agent.
- Mention no executor. The agent works the same however it is dispatched.
- State each rule once (Principle "coherence over completeness").
- A section longer than its content needs is a finding, the same as a missing one.

---

## 6. Changing an existing subagent

Other workflows depend on the agent's current behaviour: its inputs, its output shape, its status conditions and its scope.

- **Additive changes are the safe kind.** A new injection region changes nothing for a project that leaves it empty. A change to the output shape, a status condition or the scope is a breaking change for someone.
- **Judge impact on every workflow that references the agent.** For each one, check what its rows pass in and take out, then confirm that the change keeps all of it, or that the change is explicitly accepted for that workflow.
- **Never reshape an agent to fit one new need.** An agent that nearly fits is a reason for a new agent.
- **Version the change** by the design's rules, and update the registry to match.
- **Read the whole file,** not only the changed part. A defect counts whether or not this change introduced it, because older text is where coupling survives.

**Fixing an observed failure.** Climb this ladder and stop at the first rung that explains the failure:

1. A rule already covers it (in the agent, the deployed text or an injection) but is unclear, buried, or contradicted. Reword it, move it, or remove the conflict.
2. The general rule is missing; the failure is one instance of a class. Add or widen the general rule.
3. The failure persists with a clear general rule in place. Only now name the failure explicitly, and treat it as a smell: an agent that needs its failures listed one by one has a gap in its goal.

A fix edits before it adds and leaves the agent roughly the size it was. Compare the line count before and after.

---

## 7. Initiative versus scope

- **An author who sees a better design raises it with the spec's owner.** Building it in silently ships an unapproved change, and dropping it silently loses an idea nobody else saw. State the proposal, the reason, and what it would change. Build in only what the owner accepts.
- **A gap in the spec is a question, not a guess.** A guess reads like a decision. Record your own decisions as decisions, and raise what you cannot decide.
- **A reviewer flags an unapproved widening as unapproved.** It names the change and leaves the decision to the spec's owner. It does not order the change removed, because removal discards the work before the person entitled to judge it has seen it.
- **Where a spec requires something the standard forbids,** that is one finding or question naming both, for the spec's owner to decide.

---

## 8. Cross-model robustness

Model families sit at different points of a spectrum. Individual models shift along it, so treat these as tendencies:

| | Literal end | Interpretive end |
|---|---|---|
| Follows | Exactly as written; fills gaps with trained defaults | In the light of the overall goal |
| Acts | As soon as an instruction applies | After weighing context |
| Fails by | Faithfully following a poor instruction | Misreading intent despite adequate wording |
| Fix | A more precise instruction | A clearer intent and reason |
| Conflicts | Follows the most prominent or last instruction | Resolves creatively from the goal |

**Design for the literal end.** Interpretive models handle precise instructions without friction, but literal models cannot recover from vague ones. Precision protects against literal execution, and reasons protect against interpretive drift. Use both.

What to check in a draft:
- Result verbs at any boundary without an operational definition.
- Instructions that rely on the model "understanding" what is meant.
- Gaps where a literal reading is technically compliant but not what was meant.
- Motivation language.
- Two instructions that conflict, where the outcome would depend on which one is more prominent.

Add precision where a misreading is likely and costly, not wherever one is conceivable.

---

## 9. Tier and tools

**Tier is the reasoning depth the work demands.** Ask what a mistake costs and who would catch it. Work that judges another agent's output, designs against a binding standard, or runs with nobody downstream to catch errors needs a high tier. Mechanical transformation against a fixed shape, with a reviewer after it, runs well lower down. Narrow, well-scoped context lets an agent run on a cheaper tier. The tier rationale is read by a person choosing a model, so give a reason ("judges another author's instructions for every model family; a miss reaches the catalog"), not a restatement of the tier.

**Tools: the smallest set that lets the agent do its job.**
- Grant terminal access only to an agent that runs something.
- Grant write access only for the artifacts the agent produces. A reviewer that can edit what it reviews leaves its own edits unreviewed.
- User interaction follows the role. An agent that must never ask a human a domain question is safest without the tool, because then the rule is structural rather than textual. Keep the tool on a generic agent that other workflows gate with a human, even where one workflow never does.
- Compare with two or three agents of the same function before guessing.

---

## 10. Review checklist

Use it on your own draft, or as an independent reviewer. Conformance with the design's schema and rules is checked separately, against the design documents.

**Coherence**
- [ ] The goal is specific, measurable and single-responsibility, and the litmus test classifies a task unambiguously
- [ ] The scope is framed as identity, with handoffs rather than bare prohibitions
- [ ] Every instruction serves the goal; there are no orphans and no two instructions in tension
- [ ] Internal-work density matches the autonomy level and the tier
- [ ] Every boundary verb (input, output, interaction, status) is defined operationally
- [ ] There is no motivation language and no emphasis spam
- [ ] Every constraint that is not self-evident carries a reason, once per block
- [ ] A literal model following every line exactly would behave correctly at every boundary
- [ ] Nothing can be cut: no line deletable without changing behaviour, no rule stated twice, no rationale that changes nothing

**Reuse and fit**
- [ ] There is no environment coupling: no file names, workflow names, positions, agent names, vendors, harnesses, native tool names or model ids, apart from the subject the agent works on
- [ ] Inputs are described by role and content, outputs by role and shape
- [ ] Nothing restates the protocol or the deployed text, and no "missing" behaviour is already supplied by them
- [ ] No project knowledge in core; every injection passes both conditions; no obvious customisation lacks a region
- [ ] Content both a producer and its judge need sits in a region of the same name on both
- [ ] The scope collides with no agent in the registry
- [ ] Each row routing to the agent can supply its inputs and use its outputs; the agent's status codes fit the row's routing (a row with a fix target needs an agent that can return `COMPLETED_NEEDS_ACTION`)
- [ ] At least one workflow or trigger reaches the agent, or creating one is an agreed follow-up

**Outcome contract**
- [ ] Every way of finishing maps to exactly one status, with a condition specific to this agent
- [ ] `SUCCESS` and `COMPLETED_NEEDS_ACTION` are separable from the agent's own output; a reviewer says what makes a finding
- [ ] `NEEDS_CLARIFICATION` and `BLOCKED` are split by answerable question versus environment failure; each `BLOCKED` names its error code
- [ ] Codes that do not apply are stated as such

**Changes**
- [ ] For a modification: every behaviour another workflow relies on is kept or explicitly accepted, and the version is bumped
- [ ] Every widening beyond the spec is approved, or raised as a proposal
- [ ] Tier rationale is a reason; tools are the smallest set that does the job
