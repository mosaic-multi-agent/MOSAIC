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
| SharedUI | FALSE | - | yes | none | Theme, page frame and shared components |
| Billing | FALSE | - | no | none | Invoices for orders |
| BillingUI | FALSE | Billing, SharedUI | yes | none | Screens to look up invoices |
| Integration | FALSE | BillingUI | no | none | Assembles the application, tests across domains |

The integration domain is Integration. The user asked for no stops.

## Cross-Domain Interfaces

- IF-1: Billing provides its finished behaviour to BillingUI.
- IF-2: SharedUI provides its finished behaviour to BillingUI.
- IF-3: BillingUI provides its finished behaviour to Integration.

## UI Foundations

Plain light look, desktop and phone sizes.

## Revision Log

- system-architect#4: first design. Approved before: no.
