package utils

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

// FirstNonEmpty 返回第一个非空值
func FirstNonEmpty(def any, vals ...any) any {
	for _, v := range vals {
		if v != nil {
			return v
		}
	}
	return def
}

// GenerateUUID 生成 UUID（不带连字符）
func GenerateUUID() string {
	return strings.ReplaceAll(uuid.New().String(), "-", "")
}

// LoadUUID 从文件加载 UUID，如果不存在则生成新的
func LoadUUID(execDir string) (string, error) {
	uuidFile := filepath.Join(execDir, ".uuid")

	data, err := os.ReadFile(uuidFile)
	if err == nil {
		return strings.TrimSpace(string(data)), nil
	}

	newUUID := GenerateUUID()

	if err := os.WriteFile(uuidFile, []byte(newUUID), 0644); err != nil {
		return "", err
	}

	return newUUID, nil
}
