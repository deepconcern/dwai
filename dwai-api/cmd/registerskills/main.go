package main

import (
	"os"
	"path/filepath"

	"github.com/deepconcern/dwai/dwai-api/internal/ai"
	"github.com/deepconcern/dwai/dwai-api/internal/config"
)

func main() {
	anthropicClient := ai.NewAnthropicClient()

	ollamaClient, err := ai.NewOllamaClient(ai.OllamaClientOptions{})
	if err != nil {
		config.Fatal("failed to load ollama client: %v", err)
	}

	clients := []ai.ApiClient{anthropicClient, ollamaClient}

	roleDirs, err := os.ReadDir(ai.SkillsDir)
	if err != nil {
		config.Fatal("failed to read skills dir: %v", err)
	}

	for _, roleDir := range roleDirs {
		roleName := roleDir.Name()
		var role *ai.Role = nil

		if roleName == string(ai.RoleGM) {
			role = new(ai.RoleGM)
		} else if roleName == string(ai.RolePlayer) {
			role = new(ai.RolePlayer)
		}

		roleDirPath := filepath.Join(ai.SkillsDir, roleName)

		skillDirs, err := os.ReadDir(roleDirPath)
		if err != nil {
			config.Fatal("failed to read skills dir: %v", err)
		}

		for _, skillDir := range skillDirs {
			skillZip, err := os.CreateTemp(filepath.Join(roleDirPath, skillDir.Name()), "*.zip")
			if err != nil {
				config.Fatal("failed to create skills zip: %v", err)
			}

			for _, client := range clients {
				if err := client.RegisterSkill(skillDir.Name(), role, skillZip); err != nil {
					config.Fatal("failed to register skill: %v", err)
				}
			}
		}
	}
}
