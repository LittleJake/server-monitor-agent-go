package utils

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

// GenerateUUID 生成 UUID（不带连字符）
func GenerateUUID() string {
	return strings.ReplaceAll(uuid.New().String(), "-", "")
}

// LoadUUID 从文件加载 UUID，如果不存在或为空则生成新的
func LoadUUID(execDir string) (string, error) {
	uuidFile := filepath.Join(execDir, ".uuid")

	data, err := os.ReadFile(uuidFile)
	if err == nil {
		if existing := strings.TrimSpace(string(data)); existing != "" {
			return existing, nil
		}
	}

	newUUID := GenerateUUID()

	if err := os.WriteFile(uuidFile, []byte(newUUID), 0600); err != nil {
		return "", err
	}

	return newUUID, nil
}
