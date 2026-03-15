package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type LogConfig struct {
	Level    string
	FilePath string
}

func (l *LogConfig) validate() error {
	validLevels := map[string]bool{
		"debug": true,
		"info":  true,
		"warn":  true,
		"error": true,
	}
	if !validLevels[l.Level] {
		return fmt.Errorf("invalid log level: %s", l.Level)
	}

	// If file path is provided, we could add additional validation here (e.g., check if the directory exists)

	filePath := strings.TrimSpace(l.FilePath)
	if filePath != "" {
		dir := filepath.Dir(filePath)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			return fmt.Errorf("log file directory does not exist: %s", dir)
		}
	}

	return nil
}
