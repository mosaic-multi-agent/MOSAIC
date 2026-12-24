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
| Billing | TRUE | - | no | none | Invoices for orders |
| Catalog | FALSE | - | no | none | Products and prices |
| Integration | FALSE | Billing, Catalog | no | none | Assembles the application, tests across domains |

The integration domain is Integration. The user asked to review every step of Billing, and for no other stops.

## Cross-Domain Interfaces

- IF-1: Billing provides its finished behaviour to Integration.
- IF-2: Catalog provides its finished behaviour to Integration.

## UI Foundations

The application has no UI.

## Revision Log

- system-architect#4: first design. Approved before: no.
