package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"

	"github.com/Khan/genqlient/graphql"
	"github.com/deepconcern/dwai/dwai-api/internal/ai"
	"github.com/deepconcern/dwai/dwai-api/internal/genqlient"
	"github.com/deepconcern/dwai/dwai-api/internal/workerauth"
)

type Worker struct {
	apiClient     ai.ApiClient
	graphqlClient graphql.Client
	key           string
}

type WorkerOptions struct {
	ApiClient       ai.ApiClient
	GraphqlEndpoint string
	Key             string
}

func New(o WorkerOptions) Worker {
	graphqlClient := graphql.NewClient(o.GraphqlEndpoint, &http.Client{Transport: &genqlient.AuthTransport{}})

	return Worker{apiClient: o.ApiClient, graphqlClient: graphqlClient, key: o.Key}
}

type turnsPayload struct {
	workerauth.WorkerAssignmentInput
	Message string `json:"message"`
}

type turnsResponse struct {
	Draft string `json:"draft"`
}

func decodePayload[T any](req *http.Request) (*T, error) {
	var payload T

	if err := json.NewDecoder(req.Body).Decode(&payload); err != nil {
		return nil, err
	}

	return &payload, nil
}

func respondError(w http.ResponseWriter, r *http.Request, status int, message string, err error) {
	if err != nil {
		slog.ErrorContext(r.Context(), message, "error", err, "status", status)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)

	if encodeErr := json.NewEncoder(w).Encode(map[string]string{
		"error": message,
	}); encodeErr != nil {
		slog.ErrorContext(r.Context(), "failed to encode error response", "error", encodeErr)
	}
}

func (worker *Worker) Turns(w http.ResponseWriter, req *http.Request) {
	payload, err := decodePayload[turnsPayload](req)
	if err != nil {
		respondError(w, req, http.StatusBadRequest, "failed to decode payload", err)
		return
	}

	// GraphQL headers
	headers := make(http.Header)
	headers.Set("Authorization", "Bearer "+worker.key)

	// Validate assignment

	role := ai.ParseRole(payload.Seat)
	if role == nil {
		respondError(w, req, http.StatusBadRequest, "seat is null", nil)
		return
	}

	assignment, err := json.Marshal(payload.WorkerAssignmentInput)
	if err != nil {
		respondError(w, req, http.StatusBadRequest, "unable to marshal assignment", err)
		return
	}
	headers.Set(workerauth.AssignmentHeader, string(assignment))

	skills, err := ai.FetchSkills(*role)
	if err != nil {
		respondError(w, req, http.StatusInternalServerError, "unable to fetch skills", err)
		return
	}

	data, err := os.ReadFile(filepath.Join("prompts", string(*role)+".md"))
	if err != nil {
		respondError(w, req, http.StatusInternalServerError, "unable to fetch prompt", err)
		return
	}
	systemPrompt := string(data)

	// Attach headers to context
	ctx := context.WithValue(req.Context(), genqlient.WorkerHeadersKey{}, headers)

	result, err := genqlient.GetSeat(ctx, worker.graphqlClient, payload.CampaignID)
	if err != nil {
		if httpErr, ok := errors.AsType[*graphql.HTTPError](err); ok {
			if httpErr.StatusCode == http.StatusUnauthorized {
				respondError(w, req, http.StatusUnauthorized, "unauthorized", err)
				return
			}

			if httpErr.StatusCode == http.StatusBadGateway {
				respondError(w, req, http.StatusBadGateway, "bad gateway", err)
				return
			}
		}

		respondError(w, req, http.StatusInternalServerError, fmt.Sprintf("failed to fetch campaign with ID '%s'", payload.CampaignID), err)
		return
	}

	if payload.CharacterID == "" {
		if !result.Campaigns.ById.IsGm {
			respondError(w, req, http.StatusBadRequest, "GM is not AI", nil)
			return
		}
	} else {
		is_validated := false

		for _, character := range result.Campaigns.ById.Characters {
			if character.Id == payload.CharacterID {
				is_validated = true

				if character.Owner != nil {
					respondError(w, req, http.StatusBadRequest, fmt.Sprintf("character with ID '%s' is not AI", payload.CharacterID), nil)
					return
				}
			}
		}

		if !is_validated {
			respondError(w, req, http.StatusBadRequest, fmt.Sprintf("character with ID '%s' does not exist", payload.CharacterID), nil)
			return
		}
	}

	// Send request to model

	draft, err := worker.apiClient.Message(ai.MessageRequest{
		Message:      payload.Message,
		Skills:       skills,
		SystemPrompt: systemPrompt,
	})
	if err != nil {
		respondError(w, req, http.StatusInternalServerError, "failed handling prompt", err)
		return
	}

	response := turnsResponse{Draft: draft}

	if err := json.NewEncoder(w).Encode(response); err != nil {
		respondError(w, req, http.StatusInternalServerError, "failed to encode response", err)
		return
	}
}
