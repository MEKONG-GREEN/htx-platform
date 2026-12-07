package config

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// repoMarker đánh dấu gốc monorepo; .env của máy dev nằm cạnh tệp này.
const repoMarker = "pnpm-workspace.yaml"

// LoadDotEnv tìm gốc repo (đi ngược từ thư mục hiện tại tới thư mục có pnpm-workspace.yaml) và nạp .env ở đó.
// Chỉ đặt biến chưa có trong môi trường, nên biến của shell, CI, container luôn được ưu tiên.
// Không có gốc repo hoặc không có .env (container, CI) thì không làm gì. Trả đường dẫn đã nạp, rỗng nếu không nạp.
func LoadDotEnv() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, repoMarker)); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", nil
		}
		dir = parent
	}
	path := filepath.Join(dir, ".env")
	f, err := os.OpenInRoot(dir, ".env")
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	for sc.Scan() {
		key, value, ok := parseLine(sc.Text())
		if !ok {
			continue
		}
		if _, exists := os.LookupEnv(key); !exists {
			if err := os.Setenv(key, value); err != nil {
				return "", err
			}
		}
	}
	return path, sc.Err()
}

// parseLine đọc một dòng KEY=VALUE; bỏ dòng trống, chú thích, tiền tố export và dấu nháy bao quanh.
func parseLine(line string) (key, value string, ok bool) {
	line = strings.TrimSpace(line)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	line = strings.TrimPrefix(line, "export ")
	key, value, ok = strings.Cut(line, "=")
	key = strings.TrimSpace(key)
	if !ok || key == "" || strings.ContainsAny(key, " \t") {
		return "", "", false
	}
	value = strings.TrimSpace(value)
	if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
		value = value[1 : len(value)-1]
	}
	return key, value, true
}
