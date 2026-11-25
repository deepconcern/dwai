package main

import (
	"context"
	"log/slog"

	"github.com/deepconcern/dwai/dwai-api/internal/config"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	// Load the environment
	if err := config.LoadEnv(); err != nil {
		config.Fatal("failed to load .env file", err)
	}

	slog.SetDefault(config.NewLogger())

	server := mcp.NewServer(&mcp.Implementation{
		Description: "DWAI API MCP Server",
		Name:        "dwai",
	}, nil)

	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		config.Fatal("server stopped", err)
	}
}
