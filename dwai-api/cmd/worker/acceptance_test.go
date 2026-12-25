//go:build integration

package main_test

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/99designs/gqlgen/client"
	server "github.com/deepconcern/dwai/dwai-api/internal"
	"github.com/deepconcern/dwai/dwai-api/internal/models/modelstest"
	"github.com/deepconcern/dwai/dwai-api/internal/testutil"
)

type ollamaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func TestWorkerTurnSelectsSkillsForValidatedSeat(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "worker")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build cmd/worker: %v\n%s", err, output)
	}

	env, err := testutil.NewEnv(t.Context())
	if err != nil {
		t.Fatalf("start integration test environment: %v", err)
	}
	t.Cleanup(func() {
		if err := env.Close(); err != nil {
			t.Errorf("close integration test environment: %v", err)
		}
	})
	pool := env.NewDB(t)
	workerKey := rand.Text()
	digest := sha256.Sum256([]byte(workerKey))
	handler := server.New(pool, env.GameData, server.Options{WorkerApiKeyHash: hex.EncodeToString(digest[:])})
	api := httptest.NewServer(handler)
	t.Cleanup(api.Close)

	gm := testutil.NewBrowser(handler)
	gm.Register(t, "gm@example.com")
	player := testutil.NewBrowser(handler)
	player.Register(t, "player@example.com")
	var campaign struct {
		Campaigns struct {
			Create struct{ ID, InviteCode string }
		}
	}
	if err := gm.Client.Post(`mutation ($input: CampaignInput!) {
		campaigns { create(input: $input) { id inviteCode } }
	}`, &campaign, client.Var("input", map[string]string{"name": "Bridge"})); err != nil {
		t.Fatalf("create campaign: %v", err)
	}
	campaignID := campaign.Campaigns.Create.ID
	fighter := (*env.GameData.CharacterClassMap)["fighter"]
	input := modelstest.ValidCreateCharacterInput(&fighter)
	input.Name = "Ana"
	var character struct {
		Characters struct{ Create struct{ ID string } }
	}
	if err := player.Client.Post(`mutation ($input: CreateCharacterInput!) {
		characters { create(input: $input) { id } }
	}`, &character, client.Var("input", input)); err != nil {
		t.Fatalf("create Fighter: %v", err)
	}
	characterID := character.Characters.Create.ID
	var joined struct {
		Campaigns struct{ Join struct{ ID string } }
	}
	if err := player.Client.Post(`mutation ($code: String!, $characterId: ID!) {
		campaigns { join(code: $code, characterId: $characterId) { id } }
	}`, &joined, client.Var("code", campaign.Campaigns.Create.InviteCode), client.Var("characterId", characterID)); err != nil {
		t.Fatalf("join campaign: %v", err)
	}
	if _, err := pool.Exec(t.Context(), "UPDATE campaigns SET gm_is_ai_controlled = true WHERE id = $1", campaignID); err != nil {
		t.Fatalf("provision AI GM seat: %v", err)
	}
	if _, err := pool.Exec(t.Context(), "UPDATE characters SET owner_id = NULL WHERE id = $1", characterID); err != nil {
		t.Fatalf("provision AI player seat: %v", err)
	}

	const scene = "The left rope snaps and the bridge tips. Fighter, what do you do?"
	const draft = "I reach for the right-hand rope."
	modelRequests := make(chan []ollamaMessage, 4)
	ollama := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.URL.Path == "/" {
			_, _ = io.WriteString(w, "Ollama is running")
			return
		}
		if r.Method == http.MethodPost && r.URL.Path == "/api/show" {
			_, _ = io.WriteString(w, "{}")
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/api/chat" {
			http.NotFound(w, r)
			return
		}
		var request struct {
			Messages []ollamaMessage `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			http.Error(w, "invalid Ollama request", http.StatusBadRequest)
			return
		}
		select {
		case modelRequests <- request.Messages:
		default:
			http.Error(w, "too many model requests", http.StatusTooManyRequests)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"done":    true,
			"message": ollamaMessage{Role: "assistant", Content: draft},
		})
	}))
	t.Cleanup(ollama.Close)

	endpoint := startWorker(t, binary, api.URL+"/graphql", ollama.URL, workerKey)
	requestTurn := func(t *testing.T, seat, assignedCharacter string) (int, string) {
		t.Helper()
		payload := map[string]string{"campaignId": campaignID, "seat": seat, "message": scene}
		if assignedCharacter != "" {
			payload["characterId"] = assignedCharacter
		}
		body, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(string(body)))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("request worker turn: %v", err)
		}
		defer func() {
			if err := resp.Body.Close(); err != nil {
				t.Errorf("close response body: %v", err)
			}
		}()
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(data)
	}

	rolePrompt := func(seat string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "..", "prompts", seat+".md"))
		if err != nil {
			t.Fatal(err)
		}
		prompt := strings.TrimSpace(string(data))
		if prompt == "" {
			t.Fatalf("empty %s prompt", seat)
		}
		return prompt
	}
	playerPrompt := rolePrompt("player")
	gmPrompt := rolePrompt("gm")

	skillBody := func(path string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join("..", "..", "skills", path, "SKILL.md"))
		if err != nil {
			t.Fatal(err)
		}
		_, body, ok := strings.Cut(string(data), "\n---\n")
		if !ok || strings.TrimSpace(body) == "" {
			t.Fatalf("skill %s has no Markdown body", path)
		}
		return strings.TrimSpace(body)
	}
	playerSkill := skillBody("player/play-a-character-at-the-table")
	gmSkill := skillBody("gm/run-the-conversation")
	sharedSkill := skillBody("shared/recognize-a-move")
	for _, tc := range []struct {
		seat, characterID, wantSkill, excludeSkill, wantPrompt, excludePrompt string
	}{
		{"player", characterID, playerSkill, gmSkill, playerPrompt, gmPrompt},
		{"gm", "", gmSkill, playerSkill, gmPrompt, playerPrompt},
	} {
		t.Run(tc.seat+" gets shared and role skills", func(t *testing.T) {
			status, body := requestTurn(t, tc.seat, tc.characterID)
			if status != http.StatusOK {
				t.Fatalf("worker returned HTTP %d: %s", status, body)
			}
			var result struct {
				Draft string `json:"draft"`
			}
			if err := json.Unmarshal([]byte(body), &result); err != nil {
				t.Fatalf("decode worker draft: %v", err)
			}
			if result.Draft != draft {
				t.Errorf("draft = %q, want %q", result.Draft, draft)
			}

			select {
			case messages := <-modelRequests:
				var system strings.Builder
				var user strings.Builder
				for _, message := range messages {
					switch message.Role {
					case "system":
						system.WriteString(message.Content)
					case "user":
						user.WriteString(message.Content)
					}
				}
				if !strings.Contains(system.String(), tc.wantPrompt) {
					t.Errorf("system message lacks the %s prompt", tc.seat)
				}
				if strings.Contains(system.String()+user.String(), tc.excludePrompt) {
					t.Error("model received the other role's prompt")
				}
				if !strings.Contains(system.String(), sharedSkill) {
					t.Error("model system instructions lack the shared skill")
				}
				if !strings.Contains(system.String(), tc.wantSkill) {
					t.Errorf("model system instructions lack the %s skill", tc.seat)
				}
				if strings.Contains(system.String()+user.String(), tc.excludeSkill) {
					t.Error("model received the other role's skill")
				}
				if !strings.Contains(user.String(), scene) {
					t.Error("model user message lacks the triggering scene")
				}
			default:
				t.Fatal("worker returned without calling Ollama")
			}
		})
	}

	t.Run("invalid assignment does not reach the model", func(t *testing.T) {
		// This assignment is well-formed but the character does not exist.
		status, body := requestTurn(t, "player", "00000000-0000-4000-8000-000000000001")
		if status < 400 || status >= 500 {
			t.Errorf("invalid assignment returned HTTP %d, want a client error: %s", status, body)
		}
		select {
		case <-modelRequests:
			t.Error("model received a request for the invalid assignment")
		default:
		}
	})
}

func startWorker(t *testing.T, binary, graphqlURL, ollamaURL, workerKey string) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cmd := exec.CommandContext(ctx, binary)
	cmd.Dir = filepath.Join("..", "..")
	cmd.Env = []string{
		"WORKER_API_KEY=" + workerKey,
		"DWAI_WORKER_ADDR=" + addr,
		"DWAI_GRAPHQL_URL=" + graphqlURL,
		"DWAI_OLLAMA_URL=" + ollamaURL,
	}
	cmd.Stdout, cmd.Stderr = t.Output(), t.Output()
	if err := cmd.Start(); err != nil {
		cancel()
		t.Fatalf("start worker: %v", err)
	}
	done := make(chan struct{})
	var exitErr error
	go func() {
		exitErr = cmd.Wait()
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	deadline := time.NewTimer(10 * time.Second)
	defer deadline.Stop()
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return "http://" + addr + "/turns"
		}
		select {
		case <-done:
			t.Fatalf("worker exited before serving POST /turns: %v", exitErr)
		case <-deadline.C:
			t.Fatalf("worker did not listen on %s", addr)
		case <-ticker.C:
		}
	}
}
