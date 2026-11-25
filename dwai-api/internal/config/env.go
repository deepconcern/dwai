package config

import (
	"errors"
	"io/fs"

	"github.com/joho/godotenv"
)

// Loads environment variables from given .env files (or ".env" for default)
func LoadEnv(filenames ...string) error {
	if err := godotenv.Load(filenames...); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}
