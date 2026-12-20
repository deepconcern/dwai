package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"

	"github.com/deepconcern/dwai/dwai-api/internal/config"
)

const defaultPort = "5000"

type turnsPayload struct {
	CampaignId  string  `json:"campaignId"`
	Seat        string  `json:"seat"`
	CharacterId *string `json:"characterId,omitempty"`
	Message     string  `json:"message"`
}

type turnsResponse struct {
	Draft string `json:"draft"`
}

func turns(w http.ResponseWriter, req *http.Request) {
	var payload turnsPayload

	if err := json.NewDecoder(req.Body).Decode(payload); err != nil {
		http.Error(w, "invalid payload", http.StatusBadRequest)
		return
	}

}

func main() {
	addr := os.Getenv("DWAI_WORKER_ADDR")
	if addr == "" {
		addr = "http://localhost:8081"
	}

	graphqlUrl := os.Getenv("DWAI_GRAPHQL_URL")
	if graphqlUrl == "" {
		graphqlUrl = "http://localhost:5000/graphql"
	}

	ollamaUrl := os.Getenv("DWAI_OLLAMA_URL")
	if ollamaUrl == "" {
		ollamaUrl = "http://127.0.0.1:11434"
	}

	apiKey := os.Getenv("WORKER_API_KEY")
	if apiKey == "" {
		config.Fatal("an API key is required", nil)
	}

	mux := http.NewServeMux()

	mux.HandleFunc("POST /turns", turns)

	log.Fatal(http.ListenAndServe(addr, mux))
}
