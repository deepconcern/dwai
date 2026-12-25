package ai

import (
	"cmp"
	"os"
	"path/filepath"
	"slices"
)

const SkillsDir = "skills"

type Role string

const (
	RoleGM     Role = "gm"
	RolePlayer Role = "player"
)

type Skill struct {
	Name string
	Role *Role
}

func ParseRole(value string) *Role {
	if value == string(RoleGM) {
		return new(RoleGM)
	}

	if value == string(RolePlayer) {
		return new(RolePlayer)
	}

	return nil
}

func FetchSkills(role Role) ([]Skill, error) {
	roleDirPath := filepath.Join(SkillsDir, string(role))

	skills := make([]Skill, 0)

	for _, baseDir := range []string{roleDirPath, filepath.Join(SkillsDir, "shared")} {
		skillDirs, err := os.ReadDir(baseDir)
		if err != nil {
			return nil, err
		}

		for _, skillDir := range skillDirs {
			var dirRole *Role = nil
			if baseDir == roleDirPath {
				dirRole = new(role)
			}

			skills = append(skills, Skill{
				Name: skillDir.Name(),
				Role: dirRole,
			})
		}
	}

	slices.SortFunc(skills, func(a, b Skill) int {
		return cmp.Compare(a.Name, b.Name)
	})

	return skills, nil
}
