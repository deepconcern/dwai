# Dungeon World AI — API

GraphQL API for the Dungeon World AI app, built with Go and gqlgen, backed by PostgreSQL.

## Environment

Will also read from `.env` files.

```env
DATABASE_URI=postgres://user:password@localhost:5432/dwai
HOST=0.0.0.0   # optional, defaults to 0.0.0.0
PORT=5000      # optional, defaults to 5000
LOG_LEVEL=info # optional: debug, info, warn, or error
APP_ORIGINS=http://localhost:3000 # optional: web app origins allowed to open the chat WebSocket
COOKIE_SECURE=false # optional: true when browsers reach the app over HTTPS
```

A missing `.env` file is fine: in a container, set the variables directly. See [Run with Docker](../README.md#run-with-docker) for the image.

## Setup

Database migrations live in `sql/migrations` and are applied automatically
on server startup (via [golang-migrate](https://github.com/golang-migrate/migrate),
embedded into the binary — no separate migration step needed). It's safe to
start the server against an already-up-to-date database (no-op) or run
multiple instances at once (serialized via a Postgres advisory lock).

To add a migration, create a new `NNNN_description.up.sql` /
`NNNN_description.down.sql` pair in `sql/migrations`, using the next
sequential number. While a migration is still in progress on a branch (not
yet merged/deployed), edit its files in place instead of adding a new pair.
Once it's merged to `main`, treat it as immutable and add a new migration
for further changes — golang-migrate tracks applied versions in a
`schema_migrations` table, so editing a migration after it's been applied
anywhere will desync that database from the migration files.

For manual rollback during local development, install the
[golang-migrate CLI](https://github.com/golang-migrate/migrate/tree/master/cmd/migrate)
and point it at `sql/migrations` and `$DATABASE_URI`.

## Run

```sh
go run ./cmd/server
```

The GraphQL playground is available at `http://localhost:5000/playground`.

## Test

### Unit tests

```sh
go test ./...
```

These need no database or Docker.

### Integration tests

The integration tests in `internal/graph` send real GraphQL requests through
the server against a real PostgreSQL. They're behind the `integration` build
tag, so `go test ./...` skips them.

They need [Docker](https://docs.docker.com/engine/install/) running, and
your user able to use it without `sudo` (on Linux, add yourself to the
`docker` group and log out and back in). No database setup or
`DATABASE_URI` is needed: the tests start a throwaway `postgres:18-alpine`
container with [testcontainers-go](https://golang.testcontainers.org/) and
remove it when they finish.

```sh
go test -tags integration -parallel 4 ./internal/graph/

# A single test, with output
go test -tags integration -v -run TestCreateCharacter ./internal/graph/
```

From the repo root, `make test-integration` runs the GraphQL integration and MCP
acceptance suites with `-parallel 4`, and `make check` includes both. The first run downloads the Postgres image, so it takes longer.

Each test gets its own fresh database copied from a migrated template, so
tests can run in parallel without seeing each other's data. The databases share the
PostgreSQL container's connection limit, so the parallelism cap keeps concurrent
tests from exhausting connection slots. If you use gopls,
add `-tags=integration` to its `buildFlags` so your editor analyzes these
files.


## Read-only MCP server

With the GraphQL API running, start the MCP server from `dwai-api`:

```sh
go run ./cmd/mcp
```

Use a Streamable HTTP client at `http://127.0.0.1:8080/mcp`. Set
`DWAI_MCP_ADDR` to override the listen address and `DWAI_GRAPHQL_URL` to
override the default upstream, `http://localhost:5000/graphql`.

On the API server, configure `WORKER_API_KEY_HASH` as the hex-encoded SHA-256
hash of the worker pool key. Configure the MCP client to send both headers on
each request:

- `Authorization: Bearer <raw worker pool key>`
- `X-DWAI-Worker-Assignment: {"campaignId":"<campaign ID>","seat":"gm"}` for an AI GM.
  For an AI player, use `"seat":"player"` and include `"characterId":"<character ID>"`.

The assignment must refer to an AI-controlled seat in the campaign. The
server exposes `get_monster`, `search_monsters`, `list_party`, and
`get_character_sheet`. An assigned player can read their own full sheet,
and an assigned GM can read full sheets for the party in their campaign.
