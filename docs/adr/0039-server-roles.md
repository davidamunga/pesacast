# ADR-0039: Give people one of four roles, and only the businesses and numbers they need

- **Status:** Accepted
- **Date:** 2026-12-31

## Context

Only owners can sign in to the server, so anyone who has to check a payment needs an owner's password. PesaCast is used by shops, and could as well be used by a school, a church, a landlord or a savings group. They differ mostly in which money someone should see, not in what people do with it.

The first plan had an owner, a manager and a viewer. It did not say who sees totals, and gave a manager the webhooks and API keys.

## Decision

1. **There are four roles.** The *owner* runs the server and sees everything. The *manager* sees all figures of what they were given, and looks after it. *Finance* sees and exports the same figures, and changes nothing. The *viewer* checks that a payment came in.
2. **Everyone but an owner is given businesses, and in each one every number or only some.** A business they were not given looks like one that does not exist.
3. **A viewer sees money that came in, today and the 7 days before.** No money out, fees, balances, totals or exports. What is hidden is left out of the answer, never sent as zero.
4. **Webhooks and API keys are for owners only.** They go on working after the person who made them has left.
5. **What is about the whole business needs every number.** A manager of some numbers can change those and connect another phone, but cannot rename the business or add a number. Removing a number stops its phones for good, so only an owner can.
6. **One table in the code says what each role may do** (`server/internal/api/roles.go`). A test tries every route as every role, so a new route fails until somebody says who may use it.
7. **Queries for payments take a view, and an empty one sees nothing.** Forgetting to limit a query then shows too little, not too much.

## Alternatives considered

- **Roles named after jobs, like cashier or accountant.** Clear in a shop, and odd in a church.
- **Roles that owners put together themselves.** More freedom, but nobody can test every mix, and an invite could not say in one line what someone will see.
- **A viewer who sees everything, as in the first plan.** An auditor needs the figures and a receptionist does not.
- **Let a manager make keys and webhooks, and remove those when they leave.** Other systems depend on them, so removing them would stop payments from arriving there.
- **Filter in the pages.** The browser would still get what it hides.

## Consequences

- A viewer can add up the payments they see. Totals are kept out of sight, not secret.
- An open page is told that something arrived, also when it is a payment that its reader does not see. It is not told what.
- A manager who connects a phone sees its token and secret, and could keep them. Removing a manager has to say which phones to connect again.
- Nobody can be given a role yet. Invites, and changing or removing someone, come next, then their pages. Until then the server behaves as before.
- Adding a role, or moving something between them, needs a new ADR.
