# ADR-0051: Test the server's pages in five browser projects instead of seven

- **Status:** Accepted
- **Date:** 2027-01-01

## Context

After [ADR-0049](0049-ci-by-part.md), the tests of the server's pages ran in seven jobs, one for each browser project, and each ran every test. In the run of 1 January 2027 on `main` they took 22 of the 34 minutes of work, and the two dark Chromium projects took 5.9 of those.

The projects repeated each other. Chromium ran both sizes in both colors, and Safari's engine then ran a wide light and a small dark screen again. Few tests depend on the browser, and the size and the color matter to the layout and the contrast, which every project checks on every screen.

## Decision

Five projects, chosen so that each size is tested in each color, and Chromium in both colors:

| Project | Engine | Size | Color |
|---|---|---|---|
| `wide` | Chromium | wide | light |
| `phone` | Chromium | phone | dark |
| `firefox` | Firefox | wide | light |
| `safari` | WebKit | wide | dark |
| `iphone` | WebKit | phone | light |

Every test still runs in every project. This changes the number of projects in ADR-0049, and nothing else in it.

## Alternatives considered

- **Keep seven** — pays about a quarter of the browser time for combinations that have not found a problem of their own that we know of.
- **Remove the two dark Chromium projects and change nothing else** — the passkey screens, which only Chromium can test, would never be checked in dark, and a wide dark screen would not be checked at all.
- **Run all seven only on `main`** — finds a problem after the merge, and `main` then costs as much as before.
- **Run only some tests in some projects** — saves more, but someone has to decide for every new test where it belongs.

## Consequences

- Not tested any more: Chromium wide in dark and small in light, and WebKit wide in light and small in dark. A problem that needs exactly one of these engines, sizes and colors together is not found.
- A new browser project needs a reason that the table does not cover.
