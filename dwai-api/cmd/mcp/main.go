package main

import (
	"log/slog"
	"net/http"
	"os"

	"github.com/deepconcern/dwai/dwai-api/internal/config"
	"github.com/deepconcern/dwai/dwai-api/internal/mcp"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	addr := os.Getenv("DWAI_MCP_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8080"
	}

	// Load the environment
	if err := config.LoadEnv(); err != nil {
		config.Fatal("failed to load .env file", err)
	}

	slog.SetDefault(config.NewLogger())

	server, err := mcp.NewServer()
	if err != nil {
		config.Fatal("failed to start MCP server", err)
	}
	handler := mcpsdk.NewStreamableHTTPHandler(func(*http.Request) *mcpsdk.Server { return server },
		&mcpsdk.StreamableHTTPOptions{Stateless: true},
	)

	mux := http.NewServeMux()
	mux.Handle("/mcp", handler)

	if err := http.ListenAndServe(addr, mux); err != nil {
		config.Fatal("MCP HTTP server stopped", err)
	}
}
