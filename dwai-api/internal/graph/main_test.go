//go:build integration

package graph_test

import (
	"context"
	"log/slog"
	"os"
	"testing"

	"github.com/deepconcern/dwai/dwai-api/internal/testutil"
	containerlog "github.com/testcontainers/testcontainers-go/log"
)

// env is shared by every integration test in this package: one Postgres
// container, with a fresh database per test (see testutil.Env.NewClient).
var env *testutil.Env

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		AddSource: true,
		Level:     slog.LevelError,
	})))
	// Testcontainers reports setup and teardown errors through returned errors.
	containerlog.SetDefault(containerlog.NewNoopLogger())
	os.Exit(run(m))
}

// run is split out of TestMain so the deferred Close runs before os.Exit.
func run(m *testing.M) int {
	var err error

	env, err = testutil.NewEnv(context.Background())
	if err != nil {
		slog.Error("start integration test environment", "error", err)
		return 1
	}
	defer func() {
		if err := env.Close(); err != nil {
			slog.Error("stop integration test environment", "error", err)
		}
	}()

	return m.Run()
}
