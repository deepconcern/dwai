package main

import (
	"log"
	"net/http"
	"os"

	"github.com/deepconcern/dwai/dwai-api/internal/ai"
	"github.com/deepconcern/dwai/dwai-api/internal/config"
	"github.com/deepconcern/dwai/dwai-api/internal/worker"
)

func main() {
	addr := os.Getenv("DWAI_WORKER_ADDR")
	if addr == "" {
		addr = "http://localhost:8081"
	}

	apiKey := os.Getenv("WORKER_API_KEY")
	if apiKey == "" {
		config.Fatal("an API key is required", nil)
	}

	graphqlEndpoint := os.Getenv("DWAI_GRAPHQL_URL")
	if graphqlEndpoint == "" {
		graphqlEndpoint = "http://localhost:5000/graphql"
	}

	model := os.Getenv("MODEL")

	ollamaUrl := os.Getenv("DWAI_OLLAMA_URL")
	if ollamaUrl == "" {
		ollamaUrl = "http://127.0.0.1:11434"
	}

	ollamaClient, err := ai.NewOllamaClient(ai.OllamaClientOptions{
		Addr:  ollamaUrl,
		Model: model,
	})
	if err != nil {
		config.Fatal("unable to initialize Ollama client", err)
	}

	worker := worker.New(worker.WorkerOptions{
		ApiClient:       ollamaClient,
		GraphqlEndpoint: graphqlEndpoint,
		Key:             apiKey,
	})

	mux := http.NewServeMux()

	mux.HandleFunc("POST /turns", worker.Turns)

	log.Fatal(http.ListenAndServe(addr, mux))
}
