# Internal Summary: 9.0.0

<!-- generated:internal-overview -->
## Overview

- **Version:** 9.0.0
- **Reports:** 3
- **Suites:** nested-blocks
- **Models:** claude-opus-5-5, claude-sonnet-5-5
- **Harnesses:** claude-code

<!-- /generated:internal-overview -->

<!-- generated:problem-areas -->
## Problem Areas

| Suite | ID | Test | Best Rate | Best Combo | Worst Rate | Worst Combo | Spread |
|-------|----|------|-----------|------------|------------|-------------|--------|
| nested-blocks | 96 | mixed-dependencies | 100% (2) | claude-opus-5-5/claude-code | 50% (2/3) | claude-sonnet-5-5/claude-code | 50% |

<!-- /generated:problem-areas -->

<!-- generated:infrastructure-failures -->
## Infrastructure Failures

| Suite | ID | Test | Best Rate | Best Combo | Worst Rate | Worst Combo | Spread |
|-------|----|------|-----------|------------|------------|-------------|--------|
| nested-blocks | 97 | eight-domains | 0% (1) | claude-sonnet-5-5/claude-code | 0% (1) | claude-sonnet-5-5/claude-code | 0% |

<!-- /generated:infrastructure-failures -->

<!-- generated:exclusions-detail -->
## Exclusions Detail

| Suite | Test | Reason | Termination | Detail |
|-------|------|--------|-------------|--------|
| nested-blocks | mixed-dependencies | spawn_failed | error | the subject did not start |

<!-- /generated:exclusions-detail -->

<!-- analysis:internal-analysis -->
<!-- /analysis:internal-analysis -->
