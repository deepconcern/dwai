package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"

	server "github.com/deepconcern/dwai/dwai-api/internal"
	"github.com/deepconcern/dwai/dwai-api/internal/config"
	"github.com/deepconcern/dwai/dwai-api/internal/db"
	"github.com/deepconcern/dwai/dwai-api/internal/migrate"
	"github.com/deepconcern/dwai/dwai-api/internal/models"
)

const defaultHost = "0.0.0.0"
const defaultPort = "5000"
const defaultAppOrigins = "http://localhost:3000"

func main() {
	// Load the environment
	if err := config.LoadEnv(); err != nil {
		config.Fatal("failed to load .env file", err)
	}

	slog.SetDefault(config.NewLogger())

	// Get configuration

	host := os.Getenv("HOST")
	if host == "" {
		host = defaultHost
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = defaultPort
	}

	workerApiKeyHash := os.Getenv("WORKER_API_KEY_HASH")
	if workerApiKeyHash == "" {
		config.Fatal("WORKER_API_KEY_HASH required to run server", nil)
	}

	// Apply database migrations

	database_uri := os.Getenv("DATABASE_URI")

	slog.Info("applying database migrations")
	if err := migrate.Up(database_uri); err != nil {
		config.Fatal("failed to apply database migrations", err)
	}
	slog.Info("database migrations up to date")

	// Init database connection (and register UUID type)

	pool, err := server.NewPool(context.Background(), database_uri)
	if err != nil {
		config.Fatal("failed to initialize db pool", err)
	}
	defer pool.Close()

	// Load game data

	gameData, err := models.LoadGameData()
	if err != nil {
		config.Fatal("failed to load game data", err)
	}

	// Clear out expired sessions (they're also deleted when next presented)

	if n, err := db.New(pool).DeleteExpiredSessions(context.Background()); err != nil {
		config.Fatal("failed to delete expired sessions", err)
	} else if n > 0 {
		slog.Info("deleted expired sessions", "count", n)
	}

	// COOKIE_SECURE=true marks the session cookie Secure, for serving over
	// HTTPS. It's off by default for local development over plain HTTP.
	secureCookie, _ := strconv.ParseBool(os.Getenv("COOKIE_SECURE"))

	// APP_ORIGINS lists the web app's origins, comma-separated, which may open
	// the chat's WebSocket.
	appOrigins := os.Getenv("APP_ORIGINS")
	if appOrigins == "" {
		appOrigins = defaultAppOrigins
	}

	handler := server.New(pool, gameData, server.Options{
		AllowedOrigins:   strings.Split(appOrigins, ","),
		SecureCookie:     secureCookie,
		WorkerApiKeyHash: workerApiKeyHash,
	})

	// Run the server

	slog.Info("server started", "playground", fmt.Sprintf("http://%s:%s/playground", host, port))
	config.Fatal("server stopped", http.ListenAndServe(host+":"+port, handler))
}
