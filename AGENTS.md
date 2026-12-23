# Paisa Agent Guide

Start with [.github/copilot-instructions.md](.github/copilot-instructions.md) for the project-specific architecture, workflows, and backend/frontend contract details.

## Quick Rules

- Prefer the owning package or route when making changes; avoid broad repo edits when a local fix is possible.
- For important behavior changes, add or update the nearest focused regression or unit test before considering the task complete.
- **Test Maintenance & Quality:** Always add, update, or remove tests when bugs are fixed or functionality is added, changed, or removed. Ensure every test verifies real behavior, edge cases, invariants, or failure modes—never write namesake or tautological tests.
- Always review and update corresponding tests (e.g., `make regen` for fixtures) when features or UI are updated to prevent regression failures.
- **Always run formatting and lint checks on all changed files before completing any task**:
  - **Go**: Always run `gofmt -w <file>` on touched `.go` files and verify with `gofmt -l .`.
  - **Frontend**: Always run `npx prettier --write <file>` on touched `src/**` files and verify with `npm run check`.
- **Automatically commit changes at the completion of each task** (without asking) after all verification checks pass.
- **Changelog:** Update [CHANGELOG.md](CHANGELOG.md) under `### Unreleased` for any non-minor change.
- **Documentation:** For sizeable feature additions or updates, review and update or add to the relevant documentation under `docs/` (and `mkdocs.yml` if adding new pages).
- Escalate to broader validation (`make lint`, `go test ./...`, regression tests) when the change spans multiple subsystems or the narrow check is insufficient.
- If repo-wide lint or formatting fails because of pre-existing unrelated issues, report that clearly and still ensure touched files pass scoped checks.

## Useful References

- Architecture and workflows: [.github/copilot-instructions.md](.github/copilot-instructions.md)
- User config behavior: [docs/reference/config.md](docs/reference/config.md)
- Pricing and multi-currency context: [docs/reference/multi-currency-prices-rfc.md](docs/reference/multi-currency-prices-rfc.md)
- Engineering review expectations: [docs/reference/engineering-review.md](docs/reference/engineering-review.md)

## Suggested Customizations

- Use the `test-selection` skill when deciding the smallest meaningful validation command for a change.
- Use the `pre-commit-validation` prompt before handoff or commit to run the expected touched-file checks in order.
