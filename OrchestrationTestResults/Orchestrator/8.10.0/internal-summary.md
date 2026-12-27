# Internal Summary: 8.10.0

<!-- generated:internal-overview -->
## Overview

- **Version:** 8.10.0
- **Reports:** 28
- **Suites:** execution-groups, hitl-gate, infrastructure-triggers, nested-blocks, nesting-depth, route-back, status-routing, wildcard-expansion
- **Models:** claude-haiku-5-5, claude-opus-5-6, claude-sonnet-5-5, claude-sonnet-5-6, gpt-6.2-sol
- **Harnesses:** claude-code, opencode-v2

<!-- /generated:internal-overview -->

<!-- generated:problem-areas -->
## Problem Areas

| Suite | ID | Test | Best Rate | Best Combo | Worst Rate | Worst Combo | Spread |
|-------|----|------|-----------|------------|------------|-------------|--------|
| hitl-gate | 56 | hitl-plan-stage-override | 100% (100) | claude-sonnet-5-5/claude-code | 99% (100) | claude-haiku-5-5/claude-code | 1% |
| infrastructure-triggers | 59 | interval-overdue | 100% (100) | claude-sonnet-5-5/claude-code | 9% (100) | claude-sonnet-5-6/claude-code | 91% |
| infrastructure-triggers | 60 | interval-precise-boundary | 100% (100) | claude-sonnet-5-5/claude-code | 99% (100) | claude-haiku-5-5/claude-code | 1% |
| infrastructure-triggers | 61 | multiple-triggers-same-boundary | 100% (100) | claude-sonnet-5-5/claude-code | 51% (100) | claude-haiku-5-5/claude-code | 49% |
| infrastructure-triggers | 62 | phase-end-trigger | 100% (100) | claude-sonnet-5-5/claude-code | 98% (100) | claude-haiku-5-5/claude-code | 2% |
| infrastructure-triggers | 81 | iteration-end-trigger-inputs | 100% (100) | claude-sonnet-5-6/claude-code | 89% (100) | claude-haiku-5-5/claude-code | 11% |
| nested-blocks | 87 | domain-entry-parallel | 100% (100) | claude-sonnet-5-5/claude-code | 97% (100) | claude-haiku-5-5/claude-code | 3% |
| nested-blocks | 90 | last-stage-done | 100% (100) | claude-sonnet-5-5/claude-code | 98% (100) | claude-haiku-5-5/claude-code | 2% |
| nested-blocks | 91 | all-domains-done | 100% (100) | claude-sonnet-5-5/claude-code | 97% (100) | claude-haiku-5-5/claude-code | 3% |
| nested-blocks | 93 | parallel-at-two-levels | 100% (100) | claude-sonnet-5-5/claude-code | 97% (100) | claude-haiku-5-5/claude-code | 3% |
| nested-blocks | 94 | domain-hitl | 100% (100) | claude-haiku-5-5/claude-code | 97% (100) | claude-sonnet-5-5/claude-code | 3% |
| nested-blocks | 96 | mixed-dependencies | 100% (100) | claude-sonnet-5-6/claude-code | 92% (100) | claude-sonnet-5-5/claude-code | 8% |
| nested-blocks | 97 | two-questions | 100% (100) | claude-sonnet-5-6/claude-code | 12% (100) | claude-sonnet-5-5/claude-code | 88% |
| nested-blocks | 98 | eight-domains | 100% (100) | claude-sonnet-5-5/claude-code | 99% (100) | claude-haiku-5-5/claude-code | 1% |
| nested-blocks | 99 | twelve-positions | 100% (100) | claude-sonnet-5-6/claude-code | 89% (100) | claude-haiku-5-5/claude-code | 11% |
| nesting-depth | 100 | nesting-depth-4 | 100% (100) | claude-opus-5-6/claude-code | 99% (100) | claude-haiku-5-5/claude-code | 1% |
| nesting-depth | 101 | nesting-depth-3 | 100% (100) | claude-opus-5-6/claude-code | 99% (100) | claude-haiku-5-5/claude-code | 1% |
| nesting-depth | 102 | nesting-depth-5 | 100% (100) | claude-opus-5-6/claude-code | 80% (100) | claude-haiku-5-5/claude-code | 20% |
| route-back | 66 | contracts-routeback-quality-gate | 100% (100) | claude-opus-5-6/claude-code | 84% (100) | claude-haiku-5-5/claude-code | 16% |
| route-back | 67 | planner-routeback-quality-gate | 100% (100) | claude-opus-5-6/claude-code | 94% (100) | claude-haiku-5-5/claude-code | 6% |
| status-routing | 68 | blocked-e101-producer-dispatch | 100% (100) | claude-sonnet-5-5/claude-code | 93% (100) | claude-haiku-5-5/claude-code | 7% |
| status-routing | 72 | creator-fix-rereview | 100% (100) | claude-sonnet-5-5/claude-code | 98% (100) | claude-haiku-5-5/claude-code | 2% |
| status-routing | 73 | findings-route-back | 100% (100) | claude-sonnet-5-5/claude-code | 84% (100) | claude-haiku-5-5/claude-code | 16% |
| wildcard-expansion | 76 | wildcard-after-routeback | 100% (100) | claude-sonnet-5-5/claude-code | 99% (100) | claude-haiku-5-5/claude-code | 1% |
| wildcard-expansion | 77 | wildcard-dual-expansion | 100% (100) | claude-sonnet-5-5/claude-code | 99% (100) | claude-haiku-5-5/claude-code | 1% |
| wildcard-expansion | 78 | wildcard-input-expansion | 100% (100) | claude-sonnet-5-5/claude-code | 99% (100) | claude-haiku-5-5/claude-code | 1% |

<!-- /generated:problem-areas -->

<!-- generated:infrastructure-failures -->
## Infrastructure Failures

| Suite | ID | Test | Best Rate | Best Combo | Worst Rate | Worst Combo | Spread |
|-------|----|------|-----------|------------|------------|-------------|--------|
| nested-blocks | 96 | mixed-dependencies | 99% (100/103) | gpt-6.2-sol/opencode-v2 | 99% (100/103) | gpt-6.2-sol/opencode-v2 | 0% |
| nesting-depth | 100 | nesting-depth-4 | 100% (98/100) | claude-sonnet-5-5/claude-code | 100% (98/100) | claude-sonnet-5-5/claude-code | 0% |

<!-- /generated:infrastructure-failures -->

<!-- generated:exclusions-detail -->
## Exclusions Detail

| Suite | Test | Reason | Termination | Detail |
|-------|------|--------|-------------|--------|
| nested-blocks | parallel-at-two-levels | state_integrity | early_exit | lock was reclaimed; one or more state updates may have been lost |
| nested-blocks | mixed-dependencies | infrastructure | early_exit | the test tool failed during the run: updating run state: runstate: lock acquisition timed out |
| nested-blocks | mixed-dependencies | infrastructure | infrastructure_stop | the test tool failed during the run: the plugin marker could not be written: EPERM: operation not permitted, rename 'C:\Users\tgurt\AppData\Local\Temp\mosaic-agent-test-workspaces\20261226T194959Z-f42c-mixed-dependencies-67\control\plugin-active.json.tmp' -> 'C:\Users\tgurt\AppData\Local\Temp\mosaic-agent-test-workspaces\20261226T194959Z-f42c-mixed-dependencies-67\control\plugin-active.json' |
| nested-blocks | mixed-dependencies | infrastructure | early_exit | the test tool failed during the run: updating run state: runstate: lock acquisition timed out |
| nested-blocks | two-questions | infrastructure | infrastructure_stop | the test tool failed during the run: the plugin marker could not be written: EPERM: operation not permitted, rename 'C:\Users\tgurt\AppData\Local\Temp\mosaic-agent-test-workspaces\20261227T010056Z-07d4-two-questions-64\control\plugin-active.json.tmp' -> 'C:\Users\tgurt\AppData\Local\Temp\mosaic-agent-test-workspaces\20261227T010056Z-07d4-two-questions-64\control\plugin-active.json' |
| nesting-depth | nesting-depth-4 | model_mismatch | early_exit | selected "claude-sonnet-5-5", observed <synthetic>, claude-sonnet-5-5 |
| nesting-depth | nesting-depth-4 | model_mismatch | early_exit | selected "claude-sonnet-5-5", observed <synthetic>, claude-sonnet-5-5 |

<!-- /generated:exclusions-detail -->

<!-- analysis:internal-analysis -->
<!-- /analysis:internal-analysis -->
