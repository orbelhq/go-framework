package config_test

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/orbelhq/go-framework/v3/config"
)

// loadFile loads a .env file of that content.
func loadFile(t *testing.T, content string) config.Env {
	t.Helper()

	file := filepath.Join(t.TempDir(), ".env")

	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	env, err := config.Load(file)
	if err != nil {
		t.Fatal(err)
	}

	return env
}

func TestTheEnvironmentWinsOverTheFile(t *testing.T) {
	t.Setenv("PORT", "8080")

	env := loadFile(t, "# comment\nAPP_NAME=\"Shop API\"\nAPP_DEBUG=true\nPORT=9000\nEMPTY=\n")
	got := []string{env.Get("APP_NAME", ""), env.Get("PORT", ""), env.Get("EMPTY", "fallback")}

	if want := []string{"Shop API", "8080", "fallback"}; !slices.Equal(got, want) {
		t.Errorf("APP_NAME, PORT, EMPTY = %q, want %q", got, want)
	}
}

func TestAnEmptyEnvReadsTheProcess(t *testing.T) {
	t.Setenv("PAYMENTS_URL", "http://127.0.0.1:9000")

	if got := (config.Env{}).Get("PAYMENTS_URL", ""); got != "http://127.0.0.1:9000" {
		t.Errorf("PAYMENTS_URL = %q", got)
	}
}

func TestTheTextOfAnEnvHidesItsVariables(t *testing.T) {
	holder := struct{ Variables config.Env }{loadFile(t, "PAYMENTS_KEY=secret")}

	for _, format := range []string{"%v", "%+v", "%#v"} {
		if text := fmt.Sprintf(format, holder); strings.Contains(text, "secret") || !strings.Contains(text, "[hidden]") {
			t.Errorf("%s writes %s", format, text)
		}
	}
}

func TestACommentIsNotPartOfTheValue(t *testing.T) {
	values := map[string]string{
		`production # live`: "production", ` # nothing`: "", `a#b`: "a#b", `#fff`: "#fff", "a \t# b # c": "a",
		`"a # b"`: "a # b", `'a # b' # c`: "a # b", `"a" # say "b"`: "a", `"it's"`: "it's",
		`"a" b`: `"a" b`, `"a" "b"`: `"a" "b"`, `"`: `"`,
	}

	got := map[string]string{}

	for text := range values {
		got[text] = loadFile(t, "NAME="+text+"\n").Get("NAME", "")
	}

	if !maps.Equal(got, values) {
		t.Errorf("the values are %q, want %q", got, values)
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

	lifetime, lifetimeErr := config.Env{}.Int("SESSION_LIFETIME", 7200)
	missing, missingErr := config.Env{}.Int("MISSING", 7200)

	t.Setenv("SESSION_LIFETIME", "soon")

	_, soonErr := config.Env{}.Int("SESSION_LIFETIME", 7200)
	got := fmt.Sprint(lifetime, lifetimeErr, missing, missingErr, soonErr)

	if want := `60 <nil> 7200 <nil> config: SESSION_LIFETIME must be an integer, not "soon"`; got != want {
		t.Errorf("Int of 60, of a missing variable, of soon = %s, want %s", got, want)
	}
}

func TestBoolReadsABooleanAndRefusesAnythingElse(t *testing.T) {
	yes, no := "true <nil>", "false <nil>"
	want := map[string]string{
		"true": yes, "TRUE": yes, "1": yes, "yes": yes, "On": yes, "": yes,
		"false": no, "0": no, "no": no, "off": no,
	}
	got := map[string]string{}

	for value := range want {
		got[value] = readFlag(t, value, true)
	}

	got["ture"], want["ture"] = readFlag(t, "ture", false), `false config: FLAG must be true or false, not "ture"`

	if !maps.Equal(got, want) {
		t.Errorf("Bool = %q, want %q", got, want)
	}
}

// readFlag reads the variable FLAG set to value, and writes the boolean and the error.
func readFlag(t *testing.T, value string, fallback bool) string {
	t.Helper()
	t.Setenv("FLAG", value)

	flag, err := config.Env{}.Bool("FLAG", fallback)

	return fmt.Sprint(flag, " ", err)
}

func TestTheFileReadsQuotesAndSkipsComments(t *testing.T) {
	env := loadFile(t, "#HIDDEN=1\nDOUBLE=\"Shop\"\nSINGLE='Shop'\nMIXED=\"Shop'\nQUOTES=\"\"\n")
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
