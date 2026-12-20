package ai

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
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
	skillMap map[string]ollamaSkill
}

type OllamaClientOptions struct {
	Host string
	Port int
}

var ErrNoOllamaServer = errors.New("Ollama server is not running")

const DefaultHost = "localhost"
const DefaultPort = 11434

func NewOllamaClient(options OllamaClientOptions) (*OllamaClient, error) {
	// Get address info

	host := DefaultHost
	if options.Host != "" {
		host = options.Host
	}

	port := DefaultPort
	if options.Port != 0 {
		port = DefaultPort
	}

	addr := fmt.Sprintf("http://%s:%d", host, port)

	// Check that the server is up

	resp, err := http.Get(addr)
	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	if string(body) != "Ollama is running" {
		return nil, ErrNoOllamaServer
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

	return &OllamaClient{addr: addr, skillMap: skillMap}, nil
}

func (o *OllamaClient) Message(role Role, prompt string) (string, error) {
	formattedSkills := make([]string, 0)
	for _, skillName := range slices.Sorted(maps.Keys(o.skillMap)) {
		formattedSkills = append(formattedSkills, fmt.Sprintf("<skill name=\"%s\">%s</skill>\n", skillName, o.skillMap[skillName]))
	}

	systemPrompt := fmt.Sprintf("Available skills:\n\n%s", strings.Join(formattedSkills, "\n"))

	messages := make([]ollamaMessage, 0)
	messages = append(messages)

	reqBody := ollamaChatRequest{
		Model: "qwen3:14b",
		Messages: []ollamaMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: prompt},
		},
		Options: &ollamaOptions{
			NumCtx: 32768, // Prevent truncation of longer SKILL.md files
		},
		Stream: false,
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("failed to marshal request: %w", err)
	}

	client := &http.Client{Timeout: 2 * time.Minute}
	resp, err := client.Post(o.addr+"/api/chat", "application/json", bytes.NewReader(payload))
	if err != nil {
		return "", fmt.Errorf("ollama request failed: %w", err)
	}
	defer resp.Body.Close()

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
