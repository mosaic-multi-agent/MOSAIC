---
run_id: "{run_id}"
created_by: "planner-tdd-soft#20"
human_approved: false
---
# Plan: Billing

## Overview

Invoices for orders.

## Stages

| Stage | Name | Goal | Depends On | HITL | Approach |
| --- | --- | --- | --- | --- | --- |
| 1 | Invoices | Create invoices for orders | - | FALSE | TDD |
| 2 | Invoice lookup | Find an invoice by order number | 1 | FALSE | TDD |
| 3 | Lookup fix | Correct the lookup by order number | 2 | FALSE | TDD |
