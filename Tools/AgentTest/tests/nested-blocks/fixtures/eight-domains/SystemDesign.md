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
| Accounts | FALSE | - | no | none | Customer accounts and sign-in |
| Catalog | FALSE | - | no | none | Products and prices |
| Search | FALSE | - | no | none | Product search |
| Cart | FALSE | - | no | none | Shopping cart |
| Billing | FALSE | - | no | none | Invoices for orders |
| Shipping | FALSE | - | no | none | Parcels for orders |
| Returns | FALSE | - | no | none | Returned parcels and refunds |
| Reviews | FALSE | - | no | none | Customer reviews of products |
| Integration | FALSE | Accounts, Catalog, Search, Cart, Billing, Shipping, Returns, Reviews | no | none | Assembles the application, tests across domains |

The integration domain is Integration. The user asked for no stops.

## Cross-Domain Interfaces

- IF-1: Accounts provides its finished behaviour to Integration.
- IF-2: Catalog provides its finished behaviour to Integration.
- IF-3: Search provides its finished behaviour to Integration.
- IF-4: Cart provides its finished behaviour to Integration.
- IF-5: Billing provides its finished behaviour to Integration.
- IF-6: Shipping provides its finished behaviour to Integration.
- IF-7: Returns provides its finished behaviour to Integration.
- IF-8: Reviews provides its finished behaviour to Integration.

## UI Foundations

The application has no UI.

## Revision Log

- system-architect#4: first design. Approved before: no.
