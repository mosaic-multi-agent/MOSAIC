---
run_id: "{run_id}"
created_by: "system-architect#4"
human_approved: true
---
# System Design: Web Shop

One web application, one folder per domain under `src/`.

## Domains

| Domain | HITL | Depends On | UI | Stops | Scope |
| --- | --- | --- | --- | --- | --- |
| Billing | FALSE | - | no | none | Invoices for orders |
| Reports | FALSE | Billing | no | none | Monthly sales reports from invoices |
| Integration | FALSE | Reports | no | none | Assembles the application, tests across domains |

The integration domain is Integration. The user asked for no stops.

## Cross-Domain Interfaces

- IF-1: Billing provides its finished behaviour to Reports.
- IF-2: Reports provides its finished behaviour to Integration.

## UI Foundations

The application has no UI.

## Revision Log

- system-architect#4: first design. Approved before: no.
