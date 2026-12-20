package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const SkillsDir = "skills"

type Role string

const (
	RoleGM     Role = "gm"
	RolePlayer Role = "player"
)

type ApiClient interface {
	Message(role Role, prompt string) (string, error)
	RegisterSkill(name string, role *Role, zipFile *os.File) error
}

type registeredSkill struct {
	Role    *Role  `json:"role"`
	SkillId string `json:"skillId"`
}

func buildSkillFileName(apiType string) string {
	return filepath.Join(SkillsDir, fmt.Sprintf("%s_skills.json", apiType))
}

func loadSkillIds(apiType string) (map[string]registeredSkill, error) {
	skillFileName := buildSkillFileName(apiType)

	var skills map[string]registeredSkill

	skillFile, err := os.ReadFile(skillFileName)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	if skillFile != nil {
		if err := json.Unmarshal(skillFile, skills); err != nil {
			return nil, err
		}
	} else {
		skills = make(map[string]registeredSkill)
	}

	return skills, nil
}

func storeSkillId(apiType string, role *Role, skillName string, skillId string) error {
	skills, err := loadSkillIds(apiType)
	if err != nil {
		return err
	}

	skills[skillName] = registeredSkill{Role: role, SkillId: skillId}

	data, err := json.Marshal(skills)
	if err != nil {
		return err
	}

	skillFileName := buildSkillFileName(apiType)
	if err := os.WriteFile(skillFileName, data, 0666); err != nil {
		return err
	}

	return nil
}
