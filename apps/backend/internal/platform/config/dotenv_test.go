package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseLine(t *testing.T) {
	tests := []struct {
		in, key, value string
		ok             bool
	}{
		{"API_PORT=4000", "API_PORT", "4000", true},
		{"  export APP_ENV = development ", "APP_ENV", "development", true},
		{`API_CORS_ORIGINS="http://a, http://b"`, "API_CORS_ORIGINS", "http://a, http://b", true},
		{"EMPTY=", "EMPTY", "", true},
		{"# API_PORT=1", "", "", false},
		{"", "", "", false},
		{"KHONG_CO_DAU_BANG", "", "", false},
		{"CO CACH=1", "", "", false},
	}
	for _, tt := range tests {
		k, v, ok := parseLine(tt.in)
		if k != tt.key || v != tt.value || ok != tt.ok {
			t.Errorf("parseLine(%q) = %q %q %v", tt.in, k, v, ok)
		}
	}
}

func TestLoadDotEnvFromRepoRoot(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "apps", "backend")
	if err := os.MkdirAll(sub, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, repoMarker), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("HTX_TEST_A=tu-file\nHTX_TEST_B=tu-file\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(sub)
	t.Setenv("HTX_TEST_B", "tu-shell")
	if err := os.Unsetenv("HTX_TEST_A"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Unsetenv("HTX_TEST_A") })

	path, err := LoadDotEnv()
	if err != nil || path == "" {
		t.Fatalf("path=%q err=%v", path, err)
	}
	if got := os.Getenv("HTX_TEST_A"); got != "tu-file" {
		t.Errorf("HTX_TEST_A = %q", got)
	}
	if got := os.Getenv("HTX_TEST_B"); got != "tu-shell" {
		t.Errorf("biến có sẵn bị ghi đè: HTX_TEST_B = %q", got)
	}
}

func TestLoadDotEnvOutsideRepoDoesNothing(t *testing.T) {
	t.Chdir(t.TempDir())
	path, err := LoadDotEnv()
	if err != nil || path != "" {
		t.Errorf("path=%q err=%v", path, err)
	}
}
