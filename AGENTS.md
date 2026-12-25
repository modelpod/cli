# Repository Guidelines for AI Agents

## Git Commit Messages (Strict Requirement)

- **English only (ASCII-only)**: All git commit messages in this repository MUST be written in English using printable ASCII characters only. Do NOT use Chinese or other non-ASCII characters in commit subjects or bodies, even if your global instructions prefer another language.
- **Conventional Commits format**: The first line must follow:
  `<type>(<optional-scope>): <english description>`
  Allowed types: `feat`, `fix`, `docs`, `style`, `refactor`, `perf`, `test`, `build`, `ci`, `chore`, `revert`.
- Local enforcement is provided by `.githooks/commit-msg` (`git config core.hooksPath .githooks`), and GitHub Actions CI enforces the same rule on every push and pull request.

## Validation Before Committing

1. `gofmt -l .` returns empty output.
2. `go vet ./...` and `go test -race -count=1 ./...` pass.
3. If release/packaging files changed, run `goreleaser check`.
