# Repo-wide checks. The git hooks (lefthook.yml) run the same tools on staged files only.

.PHONY: check fmt fmt-api fmt-app fmt-e2e lint lint-api lint-app lint-e2e test test-api test-app test-e2e test-integration typecheck typecheck-app typecheck-e2e

# check also runs the API integration tests, which need Docker (see dwai-api/README.md).
check: lint typecheck test test-integration

# Keep the stamps inside node_modules so removing dependencies triggers a reinstall.
dwai-app/node_modules/.make-installed: dwai-app/package.json dwai-app/bun.lock
	cd dwai-app && bun install --frozen-lockfile
	touch $@

dwai-e2e/node_modules/.make-installed: dwai-e2e/package.json dwai-e2e/bun.lock
	cd dwai-e2e && bun install --frozen-lockfile
	touch $@

fmt: fmt-api fmt-app fmt-e2e

fmt-api:
	cd dwai-api && golangci-lint fmt

fmt-app: dwai-app/node_modules/.make-installed
	cd dwai-app && bun run format

fmt-e2e: dwai-e2e/node_modules/.make-installed
	cd dwai-e2e && bun run format

lint: lint-api lint-app lint-e2e

lint-api:
	cd dwai-api && golangci-lint run ./...

lint-app: dwai-app/node_modules/.make-installed
	cd dwai-app && bun run format:check && bun run lint

lint-e2e: dwai-e2e/node_modules/.make-installed
	cd dwai-e2e && bun run format:check

typecheck: typecheck-app typecheck-e2e

typecheck-app: dwai-app/node_modules/.make-installed
	cd dwai-app && bun run typecheck

typecheck-e2e: dwai-e2e/node_modules/.make-installed
	cd dwai-e2e && bun run typecheck

test: test-api test-app

test-api:
	cd dwai-api && go test ./...

# Needs Docker: starts a throwaway Postgres container.
test-integration:
	cd dwai-api && go test -tags integration -parallel 4 ./internal/graph ./cmd/mcp

test-app: dwai-app/node_modules/.make-installed
	cd dwai-app && bun run test

# Not part of check: needs Docker and a Chromium download, and is slower. Starts
# its own Postgres container, API (port 5100), and app (port 3100).
test-e2e: dwai-app/node_modules/.make-installed dwai-e2e/node_modules/.make-installed
	cd dwai-e2e && bunx playwright install chromium && bun run test
