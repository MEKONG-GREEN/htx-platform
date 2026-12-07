package config_test

import (
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/MEKONG-GREEN/htx-platform/apps/backend/internal/platform/config"
)

func env(m map[string]string) config.Getenv {
	return func(k string) string { return m[k] }
}

const devDB = "postgresql://htx:htx@localhost:5432/htx"

func TestLoadAPIDefaultsForDevelopment(t *testing.T) {
	c, err := config.LoadAPI(env(map[string]string{"API_DATABASE_URL": devDB}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Env != config.EnvDevelopment || c.Port != 4000 || c.LogLevel != slog.LevelInfo {
		t.Errorf("mặc định sai: %+v", c)
	}
	if !slices.Equal(c.CORSOrigins, []string{"http://localhost:3000"}) {
		t.Errorf("CORSOrigins = %v", c.CORSOrigins)
	}
}

func TestLoadAPIReadsValues(t *testing.T) {
	c, err := config.LoadAPI(env(map[string]string{
		"APP_ENV":          "production",
		"API_DATABASE_URL": "postgresql://htx:pw@db:5432/htx",
		"API_PORT":         "8080",
		"API_CORS_ORIGINS": "https://a.example.vn, https://b.example.vn",
		"API_LOG_LEVEL":    "warn",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.Port != 8080 || c.LogLevel != slog.LevelWarn || len(c.CORSOrigins) != 2 {
		t.Errorf("đọc sai: %+v", c)
	}
}

func TestLoadAPIFailsClosed(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want []string
	}{
		{
			name: "production thiếu DB và CORS",
			env:  map[string]string{"APP_ENV": "production"},
			want: []string{"API_DATABASE_URL", "API_CORS_ORIGINS"},
		},
		{
			name: "development cũng phải có DB",
			env:  map[string]string{},
			want: []string{"API_DATABASE_URL"},
		},
		{
			name: "APP_ENV lạ",
			env:  map[string]string{"APP_ENV": "prod"},
			want: []string{"APP_ENV"},
		},
		{
			name: "cổng sai",
			env:  map[string]string{"API_PORT": "70000"},
			want: []string{"API_PORT"},
		},
		{
			name: "CORS dấu sao",
			env:  map[string]string{"API_CORS_ORIGINS": "*"},
			want: []string{"API_CORS_ORIGINS"},
		},
		{
			name: "mức log lạ",
			env:  map[string]string{"API_LOG_LEVEL": "verbose"},
			want: []string{"API_LOG_LEVEL"},
		},
		{
			name: "URL DB sai scheme",
			env:  map[string]string{"API_DATABASE_URL": "mysql://u:matkhau-db@h/db"},
			want: []string{"API_DATABASE_URL"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := config.LoadAPI(env(tt.env))
			if err == nil {
				t.Fatal("phải báo lỗi")
			}
			for _, w := range tt.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("lỗi %q thiếu %s", err, w)
				}
			}
			if strings.Contains(err.Error(), "matkhau-db") {
				t.Errorf("lỗi lộ mật khẩu DB: %q", err)
			}
		})
	}
}

func TestLoadBaseAcceptsPinoLevels(t *testing.T) {
	for in, want := range map[string]slog.Level{"trace": slog.LevelDebug, "fatal": slog.LevelError, "INFO": slog.LevelInfo} {
		b, err := config.LoadBase(env(map[string]string{"API_DATABASE_URL": devDB, "API_LOG_LEVEL": in}))
		if err != nil || b.LogLevel != want {
			t.Errorf("%s → %v, %v; muốn %v", in, b.LogLevel, err, want)
		}
	}
}
