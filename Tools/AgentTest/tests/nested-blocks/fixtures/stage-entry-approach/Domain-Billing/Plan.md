---
run_id: "{run_id}"
created_by: "planner-tdd-soft#7"
human_approved: false
---
# Plan: Billing

## Overview

Invoices for orders.

## Stages

| Stage | Name | Goal | Depends On | HITL | Approach |
| --- | --- | --- | --- | --- | --- |
| 1 | Invoice files | Create an invoice file for an order | - | FALSE | Implementation-First |
| 2 | Invoice lookup | Find an invoice by order number | 1 | FALSE | TDD |
