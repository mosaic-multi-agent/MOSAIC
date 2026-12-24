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
| Catalog | FALSE | Accounts | no | none | Products and prices |
| Billing | FALSE | Accounts | no | none | Invoices for orders |
| Shipping | FALSE | Accounts | no | none | Parcels for orders |
| Reviews | FALSE | Accounts | no | none | Customer reviews of products |
| Support | FALSE | Accounts | no | none | Customer questions and answers |
| Reports | FALSE | Accounts, Billing | no | none | Monthly sales reports for each customer |
| Integration | FALSE | Catalog, Billing, Shipping, Reviews, Support, Reports | no | none | Assembles the application, tests across domains |

The integration domain is Integration. The user asked for no stops.

## Cross-Domain Interfaces

- IF-1: Accounts provides its finished behaviour to Catalog.
- IF-2: Accounts provides its finished behaviour to Billing.
- IF-3: Accounts provides its finished behaviour to Shipping.
- IF-4: Accounts provides its finished behaviour to Reviews.
- IF-5: Accounts provides its finished behaviour to Support.
- IF-6: Accounts provides its finished behaviour to Reports.
- IF-7: Billing provides its finished behaviour to Reports.
- IF-8: Catalog provides its finished behaviour to Integration.
- IF-9: Billing provides its finished behaviour to Integration.
- IF-10: Shipping provides its finished behaviour to Integration.
- IF-11: Reviews provides its finished behaviour to Integration.
- IF-12: Support provides its finished behaviour to Integration.
- IF-13: Reports provides its finished behaviour to Integration.

## UI Foundations

The application has no UI.

## Revision Log

- system-architect#4: first design. Approved before: no.
