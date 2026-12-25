package ai

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Ollama API request/response structs
type ollamaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaOptions struct {
	NumCtx int `json:"num_ctx,omitempty"`
}

type ollamaChatRequest struct {
	Model    string          `json:"model"`
	Messages []ollamaMessage `json:"messages"`
	Options  *ollamaOptions  `json:"options,omitempty"`
	Stream   bool            `json:"stream"`
	Think    bool            `json:"think"`
}

type ollamaChatResponse struct {
	Model   string        `json:"model"`
	Message ollamaMessage `json:"message"`
	Done    bool          `json:"done"`
	Error   string        `json:"error,omitempty"`
}

type ollamaSkill struct {
	fullBody string
	name     string
	role     *Role
}

type OllamaClient struct {
	addr     string
	model    string
	skillMap map[string]ollamaSkill
}

type OllamaClientOptions struct {
	Addr  string
	Model string
}

var ErrNoOllamaServer = errors.New("ollama server is not running")

const DefaultModel = "qwen3:14b"
const DefaultHost = "localhost"
const DefaultPort = 11434

func NewOllamaClient(options OllamaClientOptions) (*OllamaClient, error) {
	addr := options.Addr
	if addr == "" {
		addr = fmt.Sprintf("http://%s:%d", DefaultHost, DefaultPort)
	}

	model := options.Model
	if model == "" {
		model = DefaultModel
	}

	// Check that the server is up

	resp, err := http.Get(addr)
	if err != nil {
		return nil, err
	}

	defer func() {
		_ = resp.Body.Close()
	}()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if string(body) != "Ollama is running" {
		return nil, ErrNoOllamaServer
	}

	// Check that the model exists

	payload := strings.NewReader("{\"model\":\"" + model + "\"}")
	resp, err = http.Post(addr+"/api/show", "application/json", payload)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("model '%s' doesn't exist", model)
	}

	// Load skills

	skillMap := make(map[string]ollamaSkill, 0)

	entries, err := os.ReadDir(SkillsDir)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		var role *Role = nil

		if !entry.IsDir() {
			continue
		}

		if entry.Name() == string(RoleGM) {
			role = new(RoleGM)
		}

		if entry.Name() == string(RolePlayer) {
			role = new(RolePlayer)
		}

		entryPath := filepath.Join(SkillsDir, entry.Name())

		subentries, err := os.ReadDir(entryPath)
		if err != nil {
			return nil, err
		}

		for _, subentry := range subentries {
			skillName := subentry.Name()

			data, err := os.ReadFile(filepath.Join(entryPath, skillName, "SKILL.md"))
			if err != nil {
				return nil, err
			}

			skillMap[skillName] = ollamaSkill{
				fullBody: string(data),
				name:     skillName,
				role:     role,
			}
		}
	}

	return &OllamaClient{addr: addr, model: model, skillMap: skillMap}, nil
}

func (o *OllamaClient) Message(request MessageRequest) (string, error) {
	formattedSkills := make([]string, 0)
	for _, skill := range request.Skills {
		formattedSkills = append(formattedSkills, fmt.Sprintf("<skill name=\"%s\">%s</skill>\n", skill.Name, o.skillMap[skill.Name].fullBody))
	}

	systemPrompt := fmt.Sprintf("%s\n\nAvailable skills:\n\n%s", request.SystemPrompt, strings.Join(formattedSkills, "\n"))

	reqBody := ollamaChatRequest{
		Model: o.model,
		Messages: []ollamaMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: request.Message},
		},
		Options: &ollamaOptions{
			NumCtx: 32768, // Prevent truncation of longer SKILL.md files
		},
		Stream: false,
		Think:  false,
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	client := &http.Client{Timeout: 10 * time.Minute}
	resp, err := client.Post(o.addr+"/api/chat", "application/json", bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("ollama request failed: %w", err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()

	respBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read response: %w", err)
	}

	var chatResp ollamaChatResponse
	if err := json.Unmarshal(respBytes, &chatResp); err != nil {
		return "", fmt.Errorf("failed to unmarshal response: %w", err)
	}

	if chatResp.Error != "" {
		return "", fmt.Errorf("ollama error: %s", chatResp.Error)
	}

	return chatResp.Message.Content, nil
}

func (o *OllamaClient) RegisterSkill(name string, role *Role, zipFile *os.File) error {
	return nil // noop
}
