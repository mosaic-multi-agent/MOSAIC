# Getting Started

Your first MOSAIC run in about 15 minutes — from cloning to watching agents orchestrate across your codebase.

This guide walks you through the **golden path**: one minimal deployment, one zero-risk workflow run, then guidance on going deeper. It deliberately skips depth — the specialized guides linked at the end cover everything in detail.

---

## Prerequisites

You need an AI coding tool already installed, configured, and working with model access:

- **Claude Code**, **OpenCode**, **GitHub Copilot in VS Code**, **GitHub Copilot CLI**, **Codex** (experimental: workflows run on it through `mosaic-run` only, see the [Runner Guide](RunnerGuide.md#codex)), or **OpenCode V2** (experimental: everything is supported, but it is not yet tested in real use; read the [OpenCode V2 warnings](#opencode-v2-warnings) first)

MOSAIC deploys agents *into* these tools — it doesn't replace them. If you can already have a working conversation with your AI coding tool, you're ready.

---

## 1. Clone and Unpack Tools

Clone the repository:

```sh
git clone https://github.com/tomasgurtler21/MOSAIC.git
cd MOSAIC
```

Download the latest release archive for your platform from [Releases](https://github.com/tomasgurtler21/MOSAIC/releases) and unpack it into the repository root:

| Platform | Archive |
|----------|---------|
| Linux x64 | `mosaic-linux-amd64.tar.gz` |
| Windows x64 | `mosaic-windows-amd64.zip` |

After unpacking you should have `mosaic-deploy`, `mosaic-run`, and `mosaic-log-analyzer` in the repository root (`.exe` on Windows).

---

## 2. Meet mosaic-helper

Before you deploy anything, you already have a guide available. The `mosaic-helper` agent ships with the repository — it's pre-indexed for every harness at clone time (e.g. `.claude/agents/mosaic-helper.md`, `.github/agents/mosaic-helper.md`).

Open it in your AI coding tool and ask it anything:

- "What workflows are available?"
- "Walk me through deployment"
- "What does HITL mean in a workflow table?"

It's a lightweight agent — designed for a small, cheap model — that reads the docs for you and points you to the right resources. You can use it alongside this guide or instead of it.

> **Model configuration:** The pre-indexed `mosaic-helper` ships with a default model ID that works out of the box on some harnesses (e.g. Claude Code). On others (e.g. OpenCode, OpenCode V2), you may need to edit the model ID in the agent file to match a model available in your setup. The same applies to all deployed agents — `mosaic-deploy` lets you assign models during deployment, but if the defaults don't match your environment, update them.

---

## 3. Deploy to Your Project

Run the deploy tool **from the MOSAIC repository root**:

```sh
.\mosaic-deploy.exe
```

On Linux: `./mosaic-deploy`

The interactive TUI walks you through:

1. **Pick a harness** — which AI coding tool you use (Claude Code, OpenCode, "GHCP CLI / VS Code GHCP Copilot", "VS Code GHCP Local", Codex, which is marked Experimental and runs workflows through `mosaic-run` only, or "OpenCode V2", also marked Experimental; V1 and V2 are separate targets, see [OpenCode V1 vs V2](DeploymentGuide.md#opencode-v1-vs-v2-opencode-v2-is-experimental)). For GitHub Copilot, pick "GHCP CLI / VS Code GHCP Copilot" for the terminal CLI and for VS Code's default chat harness; pick "VS Code GHCP Local" only if your VS Code chat uses the Local harness, which is being retired. To check, look below the chat prompt input: the `Set session target` control on the left switches between Local and Copilot. A workspace holds one of the two GHCP targets at a time. See the [Deployment Guide](DeploymentGuide.md#choosing-a-ghcp-target).
2. **Pick workflows** — select **only `kb-generation`** for now (you'll add more later)
3. **Skip utility agents** — you don't need them for your first run
4. **Assign models** — the TUI asks you to map each model tier (HIGH, MEDIUM-HIGH, etc.) to a specific model ID available in your setup. If you have one strong model and one cheaper model, use the strong one for the upper tiers and the cheaper one for the lower tiers. If you only have one model available, use it for everything — you can always redeploy with different assignments later.
5. **Set target** — point the tool at **your project workspace** (the codebase you want agents to work on). This is where agent files get written — not the MOSAIC repo itself.
6. **Confirm** — the tool writes all agent files to your project workspace

> For CLI/scriptable usage, see the [Deployment Guide](DeploymentGuide.md).

---

## 4. Run Your First Workflow

Open your AI coding tool **in your project workspace** (where you deployed to) and start the orchestrator agent. Tell it which workflow and what task:

```
Use kb-generation workflow. Task: Generate knowledge base for this codebase.
Checkpoints disabled.
```

The orchestrator creates a run folder (`Orchestration-{run_id}/`), sets up tracking in `Orchestration.md`, and begins dispatching agents through the workflow.

> Add `Checkpoints disabled.` to your first run prompts. You can enable them later — see the [Orchestration Guide](OrchestrationGuide.md#checkpoints).

### Why kb-generation first?

- **Read-only** — it scans your codebase and produces documentation. Zero risk, no code changes.
- **No injections needed** — agents discover the codebase by reading it, so you don't need to teach them anything about your project upfront.
- **Fully autonomous** — all HITL (human-in-the-loop) checkpoints are off by default, so the workflow runs end-to-end without needing you to configure agent-to-user interaction tools.
- **Immediately useful** — the generated `KnowledgeBase.md` makes every subsequent workflow noticeably better, because research agents actively look for an existing KB.

### What success looks like

The orchestrator dispatches agents one by one through the workflow. You'll see each dispatch and response in your AI tool's conversation. Expect a research agent to scan your codebase and produce knowledge base artifacts in the run folder — typically 5-15 minutes depending on codebase size.

When the workflow completes, the orchestrator reports a summary and the run folder contains all artifacts and the full `Orchestration.md` audit trail. Open it to see exactly what happened at each step.

> **Something seem off?** Skim `HarnessKnowledge/KnownIssues/{your-harness}/index.md` — these document real quirks and limitations of each AI platform that can affect orchestration. A two-minute skim can save you from debugging a harness problem you'd otherwise mistake for a MOSAIC problem.

---

## 5. Go Deeper — Injections and Real Work

You've seen the system work. Now make it work *well* for your specific codebase.

### Add a workflow and fill project injections

Now add the `brownfield-tdd` workflow to your existing deployment. Run the deploy tool and choose **Change workflows** — this rewrites the orchestrator's workflow set and leaves the other agents, skills and hooks you've already deployed unchanged:

```sh
.\mosaic-deploy.exe
# → Select "Change workflows"
# → Select both kb-generation and brownfield-tdd
```

If the new workflow requires agents that aren't deployed yet, the tool deploys them automatically in the same run.

Next, add the `injections-helper` utility agent. Run the deploy tool again and choose **Deploy agents**:

```sh
.\mosaic-deploy.exe
# → Select "Deploy agents"
# → Find injections-helper under the Utility Agents category
```

After deployment, you'll find a `MOSAIC-DEPLOYMENT-TODO-<timestamp>.md` in your workspace root. This checklist tells you exactly what needs attention — most importantly, **project injection points** to fill.

Project injections are where you teach the agents about *your* codebase: conventions, folder structure, build commands, test patterns. Filling these is the single highest-impact thing you can do for agent quality.

**Use the `injections-helper` agent** to fill them collaboratively — it walks you through each region, asks about your project, and writes the content. This is much easier than editing injection points by hand. The [Agent Customization Guide](AgentCustomizationGuide.md) covers the full details of what each region type means.

For example, a project injection region starts empty and gets filled with your specifics:

```markdown
<!-- Before -->
<CodebaseContext type="project">
</CodebaseContext>

<!-- After (filled by injections-helper or by hand) -->
<CodebaseContext type="project">
Python 3.12, pytest. Source in src/, tests mirror source tree in tests/.
Build: `py -m pytest`. CI runs on GitHub Actions.
</CodebaseContext>
```

### Run brownfield-tdd

Pick a small, well-scoped feature for your first real run. This is the main workhorse workflow — it takes a requirement, researches the codebase, plans the implementation with TDD, and executes it. With injections filled, agents understand your conventions and produce code that fits your codebase.

Unlike kb-generation, brownfield-tdd uses **approval gates** — HITL (human-in-the-loop) steps where agents pause for your approval at key points (e.g. before starting implementation). These are different from orchestrator checkpoints (which pause between workflow stages). Approval gates require a **user interaction tool** that subagents can call. Not every harness provides this automatically — for example, Claude Code's built-in `AskUserQuestion` tool is only available to the primary agent, not to subagents dispatched via the task tool. If you hit this, check `HarnessKnowledge/KnownIssues/{your-harness}/` for harness-specific setup guidance.

For your first brownfield-tdd run, disable orchestrator checkpoints to keep things simple:

```
Use brownfield-tdd workflow. Task: <your feature description>.
Checkpoints disabled.
```

> **Runner mode** (`mosaic-run`) automates the orchestrator's mechanical work and is more cost-efficient for longer workflows. Try it once you're comfortable with how native mode works. See the [Runner Guide](RunnerGuide.md).

---

## See What Your Runs Cost

To log your runs, deploy the `mosaic-logger` hook: run the deploy tool and choose **Deploy hooks**. Runs then appear in `OrchestrationLogs/` in your project, and running `mosaic-log-analyzer` there shows their token usage, cost and context size.

What each harness needs:

| Harness | Needs |
|---------|-------|
| Claude Code | Python 3 |
| OpenCode | Nothing extra |
| OpenCode V2 (experimental) | The `opencode` command on the PATH, for transcripts in native mode. See the [logger README](../Catalog/Hooks/mosaic-logger/README.md) and its [known limitations](../Catalog/Hooks/mosaic-logger/opencode-v2/LIMITATIONS.md) |
| GHCP CLI / VS Code GHCP Copilot | Python 3. The GHCP CLI runs hooks only in a [trusted folder](../Catalog/Hooks/mosaic-logger/ghcp-cli/README.md); elsewhere it logs nothing and shows no warning |
| VS Code GHCP Local | Python 3 and [one environment variable](LogAnalyzerGuide.md#token-usage-on-vs-code-ghcp-local) for token usage |

The [LogAnalyzer Guide](LogAnalyzerGuide.md) explains the views, the pricing and how to share runs without their content.

---

## OpenCode V2 Warnings

OpenCode V2 is an **experimental** harness (`opencode-v2`): everything is supported, but the harness is not yet tested in real use. Expect rough edges, and read this before you install it.

| Topic | What to know |
|-------|--------------|
| Install | Install OpenCode V2 through **npm**. Windows package managers are not supported. |
| One OpenCode version per machine | OpenCode V1 and V2 do not coexist safely by default. Keeping both needs an isolated npm prefix **and** a separate `XDG_DATA_HOME`. Without both, V2 migrates V1's session database in place, and that migration can fail (upstream issue #63913). |
| Questions from subagents | In the TUI, a subagent's `question` appears in the **parent** session, not in the subagent's view. Answer it there. |
| Parallel load | In native mode, the shared OpenCode service can become fragile when many agents run in parallel (upstream issue #64274). `mosaic-run` starts every invocation with its own private server, which is why it is the more robust way to run long workflows. |
| Workspace target | A workspace holds one OpenCode target, V1 or V2, at a time. Move between them with `mosaic-deploy transform`. |
| Selecting the orchestrator | Deploy writes no `opencode.json`. In the V2 TUI you select the orchestrator agent yourself. |
| Human-in-the-loop in `mosaic-run` | Needs an ask-the-user MCP server you supply, plus a tool mapping; see the [Deployment Guide](DeploymentGuide.md#opencode-v1-vs-v2-opencode-v2-is-experimental). |

---

## Where to Go from Here

You've deployed, run workflows, and seen the orchestration in action. Here's what to explore next:

| Goal | Resource |
|------|----------|
| Understand deployment operations in depth | [Deployment Guide](DeploymentGuide.md) |
| Learn run configuration, checkpoints, parallel runs | [Orchestration Guide](OrchestrationGuide.md) |
| Automate workflows with the Runner | [Runner Guide](RunnerGuide.md) |
| Read token, cost, context and compaction views; configure pricing | [LogAnalyzer Guide](LogAnalyzerGuide.md) |
| Customize agents for your codebase | [Agent Customization Guide](AgentCustomizationGuide.md) |
| Browse available workflows | `Catalog/Workflows/Index.md` |
| Create your own subagents or workflows | Open your harness in the MOSAIC repository root (not your project workspace) and use `subagent-creator` to design agents or `workflow-creator` to author workflows — they ship there ready to use. For a larger piece of work, run the `workflow-build` workflow instead: it designs the workflow with you and builds every subagent it needs through review loops, at a higher cost. `workflow-audit` audits an existing workflow and writes the requirements for a `workflow-build` run that fixes it. Then deploy the result with `mosaic-deploy` |
| Understand the full architecture | `README.md` at the repository root |
