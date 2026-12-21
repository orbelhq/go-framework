package config_test

import (
	"os"
	"path/filepath"
	"slices"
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

	if env.Get("APP_NAME", "") != "Shop API" || env.Get("PORT", "") != "8080" {
		t.Errorf("env = %v", env)
	}

	if env.Get("EMPTY", "fallback") != "fallback" {
		t.Error("an empty variable does not fall back")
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

	if lifetime, err := env.Int("SESSION_LIFETIME", 7200); lifetime != 60 || err != nil {
		t.Errorf("Int(SESSION_LIFETIME) = %d, %v", lifetime, err)
	}

	if missing, err := env.Int("MISSING", 7200); missing != 7200 || err != nil {
		t.Errorf("Int(MISSING) = %d, %v", missing, err)
	}

	t.Setenv("SESSION_LIFETIME", "soon")

	if _, err := env.Int("SESSION_LIFETIME", 7200); err == nil ||
		err.Error() != `config: SESSION_LIFETIME must be an integer, not "soon"` {
		t.Errorf("Int(soon) error = %v", err)
	}
}

func TestBoolReadsABooleanAndRefusesAnythingElse(t *testing.T) {
	env := config.Env{}

	for _, test := range []struct {
		value string
		want  bool
	}{
		{"true", true}, {"TRUE", true}, {"1", true}, {"yes", true}, {"On", true},
		{"false", false}, {"0", false}, {"no", false}, {"off", false}, {"", true},
	} {
		t.Setenv("FLAG", test.value)

		if got, err := env.Bool("FLAG", true); got != test.want || err != nil {
			t.Errorf("Bool(%q) = %v, %v, want %v", test.value, got, err, test.want)
		}
	}

	t.Setenv("FLAG", "ture")

	if got, err := env.Bool("FLAG", false); got || err == nil ||
		err.Error() != `config: FLAG must be true or false, not "ture"` {
		t.Errorf("Bool(ture) = %v, %v, want false and an error", got, err)
	}
}

func TestTheFileReadsQuotesAndSkipsComments(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".env")
	content := "#HIDDEN=1\nDOUBLE=\"Shop\"\nSINGLE='Shop'\nMIXED=\"Shop'\nQUOTES=\"\"\n"

	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	env, err := config.Load(file)
	if err != nil {
		t.Fatal(err)
	}

	got := []string{
		env.Get("#HIDDEN", "-"),
		env.Get("DOUBLE", ""),
		env.Get("SINGLE", ""),
		env.Get("MIXED", ""),
		env.Get("QUOTES", "fallback"),
	}
	want := []string{"-", "Shop", "Shop", `"Shop'`, "fallback"}

	if !slices.Equal(got, want) {
		t.Errorf("values = %q, want %q", got, want)
	}
}
