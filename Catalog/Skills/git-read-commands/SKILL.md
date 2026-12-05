---
name: git-read-commands
version: 1.0.1
description: Safe, read-only git commands for AI agents. Covers remote refs, staleness detection, diff/log/show commands, rename handling, and pitfalls. Use for any git-based analysis (PR audits, code reviews, branch comparisons). NOT FOR write operations (commit, push, merge, rebase, checkout, reset).
---

> **Read This Entire File** until you reach `END OF SKILL`.

# Git Read Commands for AI Agents

**Core insight: local branches go stale, remote refs are truth.** Always use `origin/<branch>`, never bare branch names.

---

## Core Principle: Always Use Remote Refs

Local branches are snapshots from the last pull/checkout. They silently diverge from the remote.

**Observed impact:** A stale local target branch showed roughly twice as many changed files and insertions as its remote-tracking ref — nearly 2× false scope.

```text
# WRONG                                    # CORRECT
git diff main...feature/x                  git diff origin/main...origin/feature/x
```

Applies to all ref-taking commands: `diff`, `log`, `merge-base`, `show`, etc.

---

## Pre-Flight Checklist

Run before any analysis:

```text
# 0. Detect CWD vs repo root offset
git rev-parse --show-prefix      # non-empty (e.g. "subdir/") = you're in a subdirectory

# 1. Verify remote refs exist
git rev-parse --verify origin/<target>
git rev-parse --verify origin/<source>

# 2. Detect staleness (if local branch exists)
git rev-parse <branch>           # local hash
git rev-parse origin/<branch>    # remote hash — if different, local is stale

# 3. Fetch if refs are missing or stale (safe — read-only for working tree)
git fetch origin                 # or: git fetch origin <branch1> <branch2>
```

---

## CWD ≠ Repo Root — Path Gotcha

When CWD is a subdirectory of the repo root, git commands use **different path formats**. Silent empty results or cryptic errors — never obvious failures.

```text
git rev-parse --show-prefix      # prints the prefix, e.g. "subdir/"
```

If the prefix is non-empty, consult this table:

| Command | Input `-- <path>` | Output paths | `<ref>:<path>` |
|---------|-------------------|--------------|-----------------|
| `git diff` | CWD-relative | **Repo-root-relative** | N/A |
| `git log` | CWD-relative | N/A | N/A |
| `git ls-tree` | CWD-relative | CWD-relative (scoped) | N/A |
| `git show` | N/A | N/A | **Repo-root-relative** |

**Conversions:**
- CWD-relative → repo-root-relative (for `git show`): prepend the prefix to the path.
- Repo-root-relative → CWD-relative (for `-- <path>`): strip the prefix from the start of the path.

---

## Command Reference

All commands below are read-only.

### git diff — Comparing Branches

```text
# Three-dot (always use for PRs) — changes on <source> since divergence from <target>
git diff origin/<target>...origin/<source>

# Two-dot — difference between two commits (includes changes on BOTH branches)
git diff origin/<target> origin/<source>
```

Two-dot and three-dot are identical when target hasn't diverged since source branched off, but this isn't guaranteed — **always use three-dot for PRs.**

### git diff — Key Flags

| Flag | Purpose | Notes |
|------|---------|-------|
| `-M` | Rename detection | **Always use** when renames are possible |
| `--name-status` | File list with change type (A/M/D/R) | PR file list |
| `--stat` | Insertion/deletion summary | Quick scope overview |
| `--diff-filter=R` | Only renamed files | Rename map |
| `-- <path>` | Limit to specific file | **Non-renamed files only** (see below) |

### Rename Detection with -M

Without `-M`, renames appear as delete+add — all lines look "new." Always use it.

```text
git diff -M --name-status origin/<target>...origin/<source>
# R088  old/path/a.ext  new/path/a.ext
# R100  old/path/b.ext  new/path/b.ext  (100% = pure rename)
```

**Per-file `-- <path>` silently fails for renamed files** — returns empty, no error. The file didn't exist at the merge-base under the new path.

**Solution:** Fetch the full `-M` diff once, search sections in memory for `rename to <new_path>`. See `pr-scope-filtering` skill for the workflow.

### git log — Commit History

```text
git log --oneline origin/<target>...origin/<source>              # PR commits
git log --oneline --stat origin/<target>...origin/<source>       # with file summary
git log --oneline origin/<target>...origin/<source> -- <path>    # specific file
```

### git show — File at Specific Ref

```text
git show origin/<branch>:"path/to/file.ext"
git show abc1234:"path/to/file.ext"
```

### git merge-base — Common Ancestor

```text
git merge-base origin/<target> origin/<source>
# If result == origin/<target>, then two-dot and three-dot diffs are identical
```

### git rev-parse / git branch

```text
git rev-parse origin/<branch>                 # resolve to commit hash
git rev-parse --verify origin/<branch>        # verify ref exists (exit code 0 = valid)
git branch -r                                 # list remote branches
git branch -a -v                              # all branches with last commit
```

---

## PR Analysis Pattern

```text
git fetch origin
git rev-parse --verify origin/<target>
git rev-parse --verify origin/<source>
git diff -M --name-status origin/<target>...origin/<source>    # file list
git diff -M origin/<target>...origin/<source>                  # full diff
```

Fetch the full diff once and reuse that output; do not re-run it per file.

For non-renamed files, per-file diff works: `git diff origin/<target>...origin/<source> -- "path/to/file.ext"`
For renamed files, search that full `-M` diff output by `rename to <path>`.

---

## Anti-Patterns

| Anti-Pattern | Consequence | Fix |
|-------------|-------------|-----|
| `git diff main...feature/x` (bare branch) | Stale → wrong diff | Use `origin/` refs |
| Two-dot for PR scope | Includes both-branch changes | Three-dot (`...`) |
| `-- <path>` on renamed file | Silent empty output | Full `-M` diff, search sections |
| Missing `-M` flag | Renames appear as delete+add | Always use `-M` |
| No fetch before analysis | Outdated remote refs | `git fetch origin` first |
| `git remote show origin` for validation | Slow network call | `git rev-parse` instead |
| Mixing path formats when CWD ≠ repo root | Silent empty diffs or `git show` failures | `git rev-parse --show-prefix`; see CWD ≠ Repo Root section |

---

## Never Run (Unless Explicitly Requested)

These modify repository state: `checkout`, `switch`, `commit`, `push`, `merge`, `rebase`, `reset`, `clean`, `stash drop`, `branch -d/-D`, `tag -d`.

**`git fetch` is safe** — only updates remote-tracking refs.

---

## When to Apply

Any time you use git commands to analyze a repository: PR audits, code reviews, branch comparisons, commit history, file retrieval at specific refs.

---

END OF SKILL
