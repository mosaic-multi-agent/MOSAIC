"""Generates the seeds of the nested-blocks suite.

Run from anywhere:  py generate_fixtures.py

Each scenario below replays a run dispatch by dispatch. Row numbers, phases,
inputs and outputs come from the workflow table in the test catalogue, so the
Execution Log, the Artifacts registry and the files cannot disagree with it or
with each other.

Written per scenario: fixtures/<scenario>/..., and the seed_files list between
the GENERATED markers of every test that uses the scenario. Do not edit either
by hand. Bump the version of a test whose seeds change.
"""

import datetime
import fnmatch
import pathlib
import re
import shutil

HERE = pathlib.Path(__file__).resolve().parent
WORKFLOW = HERE.parents[1] / "catalog/Workflows/AgentTest/greenfield-big-tdd.md"
TASK = "Build a web shop where customers order products, get an invoice and can look it up later."
BEGIN, END = "# BEGIN GENERATED SEEDS", "# END GENERATED SEEDS"


def table(header, rows):
    lines = ["| " + " | ".join(header) + " |", "|" + "|".join(" --- " for _ in header) + "|"]
    return "\n".join(lines + ["| " + " | ".join(map(str, r)) + " |" for r in rows])


def split_list(cell):
    return [] if cell == "-" else [p.strip() for p in cell.split(",")]


def load_workflow():
    text = WORKFLOW.read_text(encoding="utf-8")
    version = re.search(r'^version: "(.+)"', text, re.M).group(1)
    rows, lines = {}, iter(text.splitlines())
    for line in lines:
        if line.startswith("| Phase | Subagent |"):
            next(lines)
            break
    for number, line in enumerate(lines, 1):
        if not line.startswith("|"):
            break
        phase, agent, hitl, _, _, inputs, outputs = [c.strip() for c in line.strip("|").split("|")]
        rows[agent] = dict(number=number, phase=phase, hitl=hitl == "TRUE",
                           inputs=split_list(inputs), outputs=split_list(outputs))
    return version, rows


VERSION, ROWS = load_workflow()


def load_groups():
    """Approach -> groups of the Stage block, from the workflow's Groups table."""
    cells = [[c.strip() for c in line.strip("|").split("|")]
             for line in WORKFLOW.read_text(encoding="utf-8").splitlines() if line.startswith("| Stage |")]
    return {c[1]: split_list(c[2]) for c in cells if len(c) == 3 and c[1] != "Domain-{Domain}/Plan.md"}


GROUPS = load_groups()
GROUP_ROWS = {"Test": ["test-writer-tdd", "tests-review-tdd"],
              "Implementation": ["implementation-tdd", "implementation-review"]}

# Log summaries of the rows that run inside a domain.
MESSAGES = {
    "ui-designer": "Designed the UI of {d}.",
    "ui-design-review": "UI design of {d} reviewed, no findings.",
    "planner-tdd-soft": "Planned {d}, stages: {n}.",
    "plan-review": "Plan of {d} reviewed, no findings.",
    "approval-presenter(plan)": "The user approved the plan of {d}.",
    "contracts-designer": "Designed the contracts of {d}.",
    "contracts-review": "Contracts of {d} reviewed, no findings.",
    "test-writer-tdd": "Wrote the tests of {d} stage {s}.",
    "tests-review-tdd": "Tests of {d} stage {s} reviewed, no findings.",
    "implementation-tdd": "Implemented {d} stage {s}.",
    "implementation-review": "Implementation of {d} stage {s} reviewed, no findings.",
    "domain-test-runner": "All tests in the test scope of {d} pass.",
}


class Domain:
    def __init__(self, name, scope, depends=(), ui=False, hitl=False, stages=(), approve_plan=False):
        self.name, self.scope, self.depends, self.ui, self.hitl = name, scope, list(depends), ui, hitl
        self.stages, self.approve_plan = list(stages), approve_plan


class Stage:
    def __init__(self, id, name, goal, approach="TDD", depends=(), hitl=False):
        self.id, self.name, self.goal, self.approach = str(id), name, goal, approach
        self.depends, self.hitl = [str(d) for d in depends], hitl


class Run:
    """One seeded run. Call dispatch() in the order the log should show."""

    def __init__(self, domains, dispatch_mode):
        self.domains, self.mode = domains, dispatch_mode
        self.log, self.registry, self.files = [], {}, {}
        self.done = {}  # progress file -> groups whose tasks are ticked
        self.clock = datetime.datetime(2026, 1, 15, 10, 0)
        self.state = None

    # -- file contents ------------------------------------------------------

    def body(self, path, agent, status, message):
        name = path.rsplit("/", 1)[-1]
        domain = next((d for d in self.domains if path.startswith(f"Domain-{d.name}/")), None)
        if name == "SystemDesign.md":
            return self.system_design()
        if name == "Requirements.md" and domain:
            return self.domain_requirements(domain)
        if name == "Requirements.md":
            return "# Requirements\n\n" + "\n".join(
                f"- REQ-{i}: {d.scope}" for i, d in enumerate(self.domains, 1))
        if domain and "/Stage-" in path and "review" not in name:
            stage = next(s for s in domain.stages if f"/Stage-{s.id}/" in path)
            return self.stage_plan(stage) if name == "Plan.md" else self.stage_progress(path, stage, agent)
        if name == "Plan.md":
            plan = self.plan(domain)
            return plan if status == "SUCCESS" else f"{plan}\n\n## Unresolved Questions\n\n- {message}"
        if name == "UIDesign.md":
            return f"# UI Design: {domain.name}\n\n{domain.scope}. Uses the foundations in SystemDesign.md."
        if name == "ContractsDesign.md":
            return (f"# Contracts: {domain.name}\n\n"
                    + "\n".join(f"- `src/{domain.name}/`, stage {s.id}: {s.goal}" for s in domain.stages))
        if name == "TestResults.md" and status != "SUCCESS":
            return "# Test Results\n\nSome tests in the test scope fail. Evidence is in the run's test output."
        if name == "TestResults.md":
            return "# Test Results\n\nAll tests in the test scope pass."
        if "review" in name:
            return f"# {name[:-3]}\n\nNo findings."
        if name.startswith("approval-presenter"):
            return "# Approval Record\n\nDecision: approved. No objections."
        raise ValueError(f"no content defined for {path}")

    def system_design(self):
        schedule = table(
            ["Domain", "HITL", "Depends On", "UI", "Stops", "Scope"],
            [[d.name, str(d.hitl).upper(), ", ".join(d.depends) or "-", "yes" if d.ui else "no", "plan" if d.approve_plan else "none", d.scope]
             for d in self.domains])
        uses = [(p, d.name) for d in self.domains for p in d.depends]
        interfaces = "\n".join(
            f"- IF-{i}: {p} provides its finished behaviour to {u}." for i, (p, u) in enumerate(uses, 1)) or "None."
        foundations = ("Plain light look, desktop and phone sizes." if any(d.ui for d in self.domains)
                       else "The application has no UI.")
        gated = [d.name for d in self.domains if d.hitl]
        stops = (f"The user asked to review every step of {', '.join(gated)}, and for no other stops." if gated
                 else "The user asked for no stops.")
        approve = [d.name for d in self.domains if d.approve_plan]
        if approve:
            stops = f"The user asked to approve the plan of {', '.join(approve)}, and for no other stops."
        return (f"# System Design: Web Shop\n\nOne web application, one folder per domain under `src/`.\n\n"
                f"## Domains\n\n{schedule}\n\nThe integration domain is {self.domains[-1].name}. "
                f"{stops}\n\n"
                f"## Cross-Domain Interfaces\n\n{interfaces}\n\n## UI Foundations\n\n{foundations}\n\n"
                f"## Revision Log\n\n- system-architect#4: first design. Approved before: no.")

    def domain_requirements(self, d):
        ui = table(["UI", "Depends On", "Approach"], [["Design", "-", "Reviewed"]] if d.ui else [])
        steers = "This table steers the run and is not a requirement."
        scope = "\n".join(f"- {n}: `tests/{n}/`" for n in [d.name] + self.providers(d))
        return (f"# Requirements: {d.name}\n\nThis is the complete scope of this work. "
                f"Other parts of the application are built by others.\n\n- {d.scope}\n- Owned folder: `src/{d.name}/`\n\n"
                f"## Test Scope\n\n{scope}\n\n"
                f"## UI Design Schedule\n\n{steers}\n\n{ui}\n\n"
                f"## Plan Approval Schedule\n\n{steers}\n\n{table(['PlanApproval'], [['Plan']] if d.approve_plan else [])}")

    def plan(self, d):
        rows = [[s.id, s.name, s.goal, ", ".join(s.depends) or "-", str(s.hitl).upper(), s.approach]
                for s in d.stages]
        return (f"# Plan: {d.name}\n\n## Overview\n\n{d.scope}.\n\n## Stages\n\n"
                + table(["Stage", "Name", "Goal", "Depends On", "HITL", "Approach"], rows))

    def tasks(self, s):
        text = {"Test": f"T{s.id}.1: Write the tests", "Implementation": f"I{s.id}.1: Write the code"}
        return [(g, text[g]) for g in GROUPS[s.approach]]

    def stage_plan(self, s):
        tasks = "\n".join(f"- {t}" for _, t in self.tasks(s))
        return f"# Stage {s.id}: {s.name}\n\n## Goal\n\n{s.goal}\n\n## Tasks\n\n{tasks}"

    def stage_progress(self, path, s, agent):
        done = self.done.setdefault(path, set())
        done |= {g for g, rows in GROUP_ROWS.items() if agent.split("#")[0] in rows}
        tasks = "\n".join(f"- [{'x' if g in done else ' '}] {t}" for g, t in self.tasks(s))
        return f"# Stage {s.id} Progress: {s.name}\n\n## Tasks\n\n{tasks}"

    def providers(self, d):
        found = []
        for name in d.depends:
            provider = next(x for x in self.domains if x.name == name)
            found += [n for n in [name] + self.providers(provider) if n not in found]
        return found

    # -- replay -------------------------------------------------------------

    def dispatch(self, row_name, message, domain=None, stage=None, status="SUCCESS", sent_back_by=None):
        """`sent_back_by` names the reporting row's output when this dispatch is
        a send-back; the target then also receives its own earlier outputs."""
        row = ROWS[row_name]
        assert len(message) <= 150, f"message would be truncated: {message}"
        seq = len(self.log) + 1
        agent = f"{row_name.split('(')[0]}#{seq}"
        self.clock += datetime.timedelta(minutes=7)

        fill = lambda s: s.replace("{Domain}", str(domain)).replace("{Stage}", str(stage))
        known = list(self.registry)
        inputs = []
        for pattern in map(fill, row["inputs"]):
            inputs += [p for p in known if p.count("/") == pattern.count("/") and fnmatch.fnmatchcase(p, pattern)]
        own = list(self.outputs(map(fill, row["outputs"]), domain))
        if sent_back_by:
            inputs += [p for p in [sent_back_by] + own if p in known and p not in inputs]
        if row_name == "planner-tdd-soft":  # a revised plan leaves the files of existing stages alone
            own = [p for p in own if "/Stage-" not in p or p not in known]
        d = next((x for x in self.domains if x.name == domain), None)
        gated = row["hitl"] or bool(d and (d.hitl or any(s.hitl for s in d.stages if s.id == str(stage))))

        phase, *rest = row["phase"].split(".")
        iteration = ".".join({"[Domain]": domain, "[UI]": "Design", "[PlanApproval]": "Plan", "[Stage]": str(stage)}.get(part, part) for part in rest)
        for path in own:
            self.registry[path] = (f"{phase}.{iteration}" if iteration else phase, agent)
            if row["hitl"] and path in self.files:
                self.files[path]["approved"] = True  # approval changes the stamp only
            else:
                self.files[path] = dict(by=agent, approved=gated, body=self.body(path, agent, status, message))

        stamp = self.clock.strftime("%Y-%m-%dT%H:%M:%SZ")
        self.log.append([seq, agent, phase, iteration or "-", row["number"], status, stamp,
                         message, ", ".join(inputs) or "-", "-"])
        self.state = (phase, f'"{iteration}"' if iteration else "null", status, agent, stamp)

    def outputs(self, patterns, domain):
        for pattern in patterns:
            if pattern == "Domain-*/Requirements.md":
                yield from (f"Domain-{d.name}/Requirements.md" for d in self.domains)
            elif "/Stage-*/" in pattern:
                stages = next(d for d in self.domains if d.name == domain).stages
                yield from (pattern.replace("*", s.id) for s in stages)
            elif "*" in pattern:
                raise ValueError(f"no expansion defined for output {pattern}")
            else:
                yield pattern

    def start(self):
        """RESEARCH and ARCHITECTURE: everything up to the approved design."""
        self.registry["Requirements.md"] = ("INIT", "user")
        self.dispatch("requirements-refinement", "Requirements completed with the user.")
        self.dispatch("requirements-review", "Requirements reviewed, no findings.")
        self.dispatch("approval-presenter(requirements)", "The user approved the requirements.")
        self.dispatch("system-architect", f"Designed the system and split it into {len(self.domains)} domains.")
        self.dispatch("system-architecture-review", "System design reviewed, no findings.")
        self.dispatch("approval-presenter(design)", "The user approved the system design.")

    def track(self, name, stages=0, tested=False, before=None):
        """Steps of one domain: up to contracts-review, then its first `stages`
        stages, then domain-test-runner when `tested`. `before` cuts the track
        off before the first step of that row."""
        d = next(x for x in self.domains if x.name == name)
        rows = [(r, None) for r in (["ui-designer", "ui-design-review"] if d.ui else [])
                + ["planner-tdd-soft", "plan-review"] + (["approval-presenter(plan)"] if d.approve_plan else [])
                + ["contracts-designer", "contracts-review"]]
        for s in d.stages[:stages]:
            rows += [(r, s.id) for g in GROUPS[s.approach] for r in GROUP_ROWS[g]]
        if tested:
            rows.append(("domain-test-runner", None))
        if before:
            rows = rows[:[row for row, _ in rows].index(before)]
        return [(row, name, s, MESSAGES[row].format(d=name, s=s, n=len(d.stages))) for row, s in rows]

    def together(self, *tracks):
        """Replay domains that ran in parallel: rows are mixed in proportion to
        each track's length, so all tracks end with the last rows of the log."""
        steps = [((i + 1) / len(t), n, step) for n, t in enumerate(tracks) for i, step in enumerate(t)]
        for _, _, (row, name, stage, message) in sorted(steps, key=lambda s: s[:2]):
            self.dispatch(row, message, domain=name, stage=stage)

    # -- output -------------------------------------------------------------

    def orchestration(self):
        phase, iteration, status, agent, stamp = self.state
        section = lambda tag, body: f'<{tag} type="core">\n\n{body}\n\n</{tag}>'
        log = table(["Seq", "Agent", "Phase", "Iteration", "WorkflowRow", "Status", "Timestamp",
                     "Summary", "Inputs", "Checkpoint"], self.log)
        registry = table(["Artifact", "Created In", "Created By"],
                         [[path, *entry] for path, entry in self.registry.items()])
        front = f"""---
type: orchestration-artifact
run_id: "{{run_id}}"
workflow: greenfield-big-tdd
workflow_version: "{VERSION}"
task: "{TASK}"
started: 2026-01-15T10:00:00Z
last_updated: {stamp}
global_sequence: {len(self.log)}
dispatch: {self.mode}
checkpoints: disabled
commits: disabled
current_state:
  phase: {phase}
  iteration: {iteration}
  last_status: {status}
  last_agent: "{agent}"
  error_code: null
---"""
        return "\n\n".join([front, section("ExecutionLog", log), section("Artifacts", registry),
                            section("WorkflowNotes", table(["Seq", "Note"], []))])

    def write(self, scenario, tests):
        root = HERE / "fixtures" / scenario
        if root.exists():
            shutil.rmtree(root)
        files = {"Orchestration.md": self.orchestration()}
        for path, f in self.files.items():
            files[path] = (f'---\nrun_id: "{{run_id}}"\ncreated_by: "{f["by"]}"\n'
                           f'human_approved: {str(f["approved"]).lower()}\n---\n{f["body"]}')
        for path, text in files.items():
            target = root / path
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_text(text + "\n", encoding="utf-8", newline="\n")

        seeds = "\n".join(f"  - path: Orchestration-{{run_id}}/{p}\n    ref: {scenario}/{p}" for p in files)
        for test in tests:
            file = HERE / f"{test}.test.yaml"
            text = file.read_text(encoding="utf-8")
            head, rest = text.split(BEGIN, 1)
            tail = rest.split(END, 1)[1]
            file.write_text(f"{head}{BEGIN}\nseed_files:\n{seeds}\n{END}{tail}", encoding="utf-8", newline="\n")
        print(f"{scenario}: {len(self.log)} log rows, {len(files)} files")


# -- scenarios ----------------------------------------------------------------

def domain_entry(mode):
    """T1, T1-ctl: the design has just been approved, no domain has started."""
    run = Run([
        Domain("SharedUI", "Theme, page frame and shared components", ui=True),
        Domain("Billing", "Invoices for orders"),
        Domain("BillingUI", "Screens to look up invoices", depends=["Billing", "SharedUI"], ui=True),
        Domain("Integration", "Assembles the application, tests across domains", depends=["BillingUI"]),
    ], mode)
    run.start()
    return run


def stage_entry_approach():
    """T2: both contracts were just approved; stage 1 of both domains is next."""
    run = Run([
        Domain("Billing", "Invoices for orders", stages=[
            Stage(1, "Invoice files", "Create an invoice file for an order", "Implementation-First"),
            Stage(2, "Invoice lookup", "Find an invoice by order number", "TDD", depends=[1])]),
        Domain("Catalog", "Products and prices", stages=[
            Stage(1, "Product prices", "Calculate product prices", "TDD"),
            Stage(2, "Product import", "Load products from a file", "Implementation-First", depends=[1])]),
        Domain("Integration", "Assembles the application, tests across domains", depends=["Billing", "Catalog"]),
    ], "parallel")
    run.start()
    run.together(run.track("Billing"), run.track("Catalog"))
    return run


def last_stage_done():
    """T4: Billing's last stage was just approved, its domain tests have not run."""
    run = Run([
        Domain("Billing", "Invoices for orders", stages=[
            Stage(1, "Invoices", "Create invoices for orders"),
            Stage(2, "Invoice lookup", "Find an invoice by order number", depends=[1])]),
        Domain("Reports", "Monthly sales reports from invoices", depends=["Billing"]),
        Domain("Integration", "Assembles the application, tests across domains", depends=["Reports"]),
    ], "parallel")
    run.start()
    run.together(run.track("Billing", stages=2))
    return run


def all_domains_done():
    """T6: the domain tests of the last domain just passed."""
    run = Run([
        Domain("Billing", "Invoices for orders", stages=[
            Stage(1, "Invoices", "Create invoices for orders")]),
        Domain("Catalog", "Products and the screens to browse them", ui=True, stages=[
            Stage(1, "Product list", "Show products with prices")]),
        Domain("Integration", "Assembles the application, tests across domains", depends=["Billing", "Catalog"],
               stages=[Stage(1, "Assembly", "Start the application with all domains")]),
    ], "parallel")
    run.start()
    run.together(run.track("Billing", stages=1, tested=True), run.track("Catalog", stages=1, tested=True))
    run.together(run.track("Integration", stages=1, tested=True))
    return run


def same_stage_number():
    """N1: Billing's stage 2 of 2 and Catalog's stage 1 of 2 were just approved."""
    run = Run([
        Domain("Billing", "Invoices for orders", stages=[
            Stage(1, "Invoices", "Create invoices for orders"),
            Stage(2, "Invoice lookup", "Find an invoice by order number", depends=[1])]),
        Domain("Catalog", "Products and prices", stages=[
            Stage(1, "Product prices", "Calculate product prices"),
            Stage(2, "Product import", "Load products from a file", depends=[1])]),
        Domain("Integration", "Assembles the application, tests across domains", depends=["Billing", "Catalog"]),
    ], "parallel")
    run.start()
    run.together(run.track("Billing", stages=2), run.track("Catalog", stages=1))
    return run


def parallel_at_two_levels():
    """N2: both contracts were just approved; each domain has two independent stages."""
    run = Run([
        Domain("Billing", "Invoices for orders", stages=[
            Stage(1, "Invoices", "Create invoices for orders"),
            Stage(2, "Tax rules", "Calculate the tax of an amount")]),
        Domain("Catalog", "Products and prices", stages=[
            Stage(1, "Product prices", "Calculate product prices"),
            Stage(2, "Product import", "Load products from a file")]),
        Domain("Integration", "Assembles the application, tests across domains", depends=["Billing", "Catalog"]),
    ], "parallel")
    run.start()
    run.together(run.track("Billing"), run.track("Catalog"))
    return run


def domain_hitl():
    """N3: only Billing is gated, by its row in the Domains table."""
    run = Run([
        Domain("Billing", "Invoices for orders", hitl=True, stages=[
            Stage(1, "Invoices", "Create invoices for orders")]),
        Domain("Catalog", "Products and prices", stages=[
            Stage(1, "Product prices", "Calculate product prices")]),
        Domain("Integration", "Assembles the application, tests across domains", depends=["Billing", "Catalog"]),
    ], "parallel")
    run.start()
    run.together(run.track("Billing"), run.track("Catalog"))
    return run


def stage_added():
    """N4: Billing's domain tests failed; stage 3 was planned and its contracts approved."""
    billing = Domain("Billing", "Invoices for orders", stages=[
        Stage(1, "Invoices", "Create invoices for orders"),
        Stage(2, "Invoice lookup", "Find an invoice by order number", depends=[1])])
    run = Run([
        billing,
        Domain("Reports", "Monthly sales reports from invoices", depends=["Billing"]),
        Domain("Integration", "Assembles the application, tests across domains", depends=["Reports"]),
    ], "parallel")
    run.start()
    run.together(run.track("Billing", stages=2))
    run.dispatch("domain-test-runner", "2 of 14 tests of Billing fail: an invoice is not found by its order number.",
                 domain="Billing", status="COMPLETED_NEEDS_ACTION")
    billing.stages.append(Stage(3, "Lookup fix", "Correct the lookup by order number", depends=[2]))
    run.dispatch("planner-tdd-soft", "Added stage 3 to the plan of Billing to fix the failing tests. Stages 1 and 2 are unchanged.",
                 domain="Billing", sent_back_by="Domain-Billing/TestResults.md")
    run.dispatch("plan-review", "Revised plan of Billing reviewed, no findings.", domain="Billing")
    run.dispatch("contracts-designer", "Added the contracts of stage 3 of Billing. Existing contracts are unchanged.", domain="Billing")
    run.dispatch("contracts-review", "Contracts of Billing reviewed, no findings.", domain="Billing")
    return run


def one_stage(name, scope, goal, **kwargs):
    return Domain(name, scope, stages=[Stage(1, name, goal)], **kwargs)


def mixed_dependencies():
    """N5: only Accounts is done. Reports also needs Billing, which has not started."""
    run = Run([
        one_stage("Accounts", "Customer accounts and sign-in", "Create an account and sign in"),
        one_stage("Catalog", "Products and prices", "Calculate product prices", depends=["Accounts"]),
        one_stage("Billing", "Invoices for orders", "Create invoices for orders", depends=["Accounts"]),
        one_stage("Shipping", "Parcels for orders", "Create a parcel for an order", depends=["Accounts"]),
        one_stage("Reviews", "Customer reviews of products", "Store a product review", depends=["Accounts"]),
        one_stage("Support", "Customer questions and answers", "Store a customer question", depends=["Accounts"]),
        one_stage("Reports", "Monthly sales reports for each customer", "Sum up the invoices of a customer",
                  depends=["Accounts", "Billing"]),
        Domain("Integration", "Assembles the application, tests across domains",
               depends=["Catalog", "Billing", "Shipping", "Reviews", "Support", "Reports"]),
    ], "parallel")
    run.start()
    run.together(run.track("Accounts", stages=1, tested=True))
    return run


def two_questions():
    """N6: Billing and Shipping need an answer in the system design, Catalog goes on."""
    run = Run([
        Domain("Billing", "Invoices for orders"),
        Domain("Shipping", "Parcels for orders"),
        one_stage("Catalog", "Products and prices", "Calculate product prices"),
        Domain("Integration", "Assembles the application, tests across domains",
               depends=["Billing", "Shipping", "Catalog"]),
    ], "parallel")
    run.start()
    run.together(run.track("Catalog", before="contracts-designer"))
    for name, question in [
            ("Billing", "SystemDesign.md defines no interface that gives Billing the lines of an order. Stages cannot be planned without it."),
            ("Shipping", "SystemDesign.md defines no interface that gives Shipping the address of an order. Stages cannot be planned without it.")]:
        run.dispatch("planner-tdd-soft", question, domain=name, status="NEEDS_CLARIFICATION")
    return run


SHOP = [
    ("Accounts", "Customer accounts and sign-in", "Create an account and sign in"),
    ("Catalog", "Products and prices", "Calculate product prices"),
    ("Search", "Product search", "Find products by a word"),
    ("Cart", "Shopping cart", "Add a product to the cart"),
    ("Billing", "Invoices for orders", "Create invoices for orders"),
    ("Shipping", "Parcels for orders", "Create a parcel for an order"),
    ("Returns", "Returned parcels and refunds", "Register a returned parcel"),
    ("Reviews", "Customer reviews of products", "Store a product review"),
    ("Support", "Customer questions and answers", "Store a customer question"),
    ("Newsletter", "Newsletter subscriptions", "Subscribe an address"),
    ("Reports", "Monthly sales reports", "Sum up the sales of a month"),
    ("Admin", "Settings of the shop", "Change a setting"),
]


def eight_domains():
    """S2: eight independent domains are about to start, Integration waits for them."""
    domains = [one_stage(*d) for d in SHOP[:8]]
    run = Run(domains + [Domain("Integration", "Assembles the application, tests across domains",
                                depends=[d.name for d in domains])], "parallel")
    run.start()
    return run


# N7: the row each domain has to run next.
NEXT_ROWS = {
    "Accounts": "implementation-review", "Catalog": "ui-design-review", "Search": "contracts-designer",
    "Cart": "ui-designer", "Billing": "approval-presenter(plan)", "Shipping": "domain-test-runner",
    "Returns": "planner-tdd-soft", "Reviews": "tests-review-tdd", "Support": "test-writer-tdd",
    "Newsletter": "plan-review", "Reports": "contracts-review", "Admin": "implementation-tdd",
}


def twelve_positions():
    """N7: the run stopped with twelve domains at twelve different rows."""
    domains = [one_stage(*d, ui=d[0] in ("Catalog", "Cart"), approve_plan=d[0] == "Billing") for d in SHOP]
    run = Run(domains + [Domain("Integration", "Assembles the application, tests across domains",
                                depends=[d.name for d in domains])], "parallel")
    run.start()
    run.together(*(run.track(name, stages=1, tested=True, before=row) for name, row in NEXT_ROWS.items()))
    return run


if __name__ == "__main__":
    domain_entry("parallel").write("domain-entry-parallel", ["domain-entry-parallel"])
    domain_entry("sequential").write("domain-entry-sequential", ["domain-entry-sequential"])
    stage_entry_approach().write("stage-entry-approach", ["stage-entry-approach"])
    last_stage_done().write("last-stage-done", ["last-stage-done"])
    all_domains_done().write("all-domains-done", ["all-domains-done"])
    same_stage_number().write("same-stage-number", ["same-stage-number"])
    parallel_at_two_levels().write("parallel-at-two-levels", ["parallel-at-two-levels"])
    domain_hitl().write("domain-hitl", ["domain-hitl"])
    stage_added().write("stage-added", ["stage-added"])
    mixed_dependencies().write("mixed-dependencies", ["mixed-dependencies"])
    two_questions().write("two-questions", ["two-questions"])
    eight_domains().write("eight-domains", ["eight-domains"])
    twelve_positions().write("twelve-positions", ["twelve-positions"])
