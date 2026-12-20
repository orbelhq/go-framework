package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/orbelhq/go-framework/config"
)

func TestTheEnvironmentWinsOverTheFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".env")
	content := "# comment\nAPP_NAME=\"Shop API\"\nAPP_DEBUG=true\nPORT=9000\nEMPTY=\n"

	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("PORT", "8080")
	env, err := config.Load(file)

	if err != nil {
		t.Fatal(err)
	}

	if env.Get("APP_NAME", "") != "Shop API" || env.Get("PORT", "") != "8080" || !env.Bool("APP_DEBUG") {
		t.Errorf("env = %v", env)
	}

	if env.Get("EMPTY", "fallback") != "fallback" || env.Bool("MISSING") {
		t.Error("a missing variable does not fall back")
	}
}

func TestAMissingFileIsEmpty(t *testing.T) {
	env, err := config.Load(filepath.Join(t.TempDir(), ".env"))

	if err != nil || env.Get("APP_NAME", "Orbel API") != "Orbel API" {
		t.Errorf("env = %v, err = %v", env, err)
	}
}

func TestIntReadsAnInteger(t *testing.T) {
	t.Setenv("SESSION_LIFETIME", "60")

	env := config.Env{}

	if env.Int("SESSION_LIFETIME", 7200) != 60 || env.Int("MISSING", 7200) != 7200 {
		t.Error("Int does not read SESSION_LIFETIME")
	}

	t.Setenv("SESSION_LIFETIME", "soon")

	defer func() {
		if recover() == nil {
			t.Error("Int accepted soon")
		}
	}()

	env.Int("SESSION_LIFETIME", 7200)
}
