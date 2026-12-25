package orbel_test

import (
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/orbeltest"
)

func TestLoadConfig(t *testing.T) {
	t.Chdir(t.TempDir())

	cfg := loaded(t)
	got := []any{cfg.Name, cfg.Version, cfg.Environment, cfg.Debug, cfg.Address, cfg.CachePath,
		cfg.UploadPath, cfg.DatabaseURL, cfg.SessionLifetime, cfg.SessionCookie,
		cfg.Logger != nil, cfg.TrustedProxies, cfg.DatabaseMaxConnections, cfg.DatabaseTimeout}
	want := []any{"Orbel API", "1.0.0", "production", false, "127.0.0.1:8000", "storage/cache",
		"storage/uploads", "sqlite:storage/database.sqlite", 2 * time.Hour, false, true, []netip.Prefix(nil), 25,
		30 * time.Second}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("LoadConfig() = %v, want %v", got, want)
	}
}

func TestLoadConfigReadsTheFileThenTheEnvironment(t *testing.T) {
	t.Chdir(t.TempDir())
	writeEnv(t, "APP_NAME=Library\nPAYMENTS_URL=https://pay.test\nPORT=9000\nDATABASE_URL=sqlite:db.sqlite\n"+
		"SHUTDOWN_TIMEOUT=25\nTRUSTED_PROXIES=10.0.0.0/8, 192.0.2.1\nAPP_HOSTS=API.example.com, ::FFFF:192.0.2.1,\n")
	t.Setenv("PORT", "9001")

	cfg := loaded(t)
	got := []any{cfg.Name, cfg.Address, cfg.DatabaseURL, cfg.Timeouts.Shutdown, cfg.Hosts, cfg.TrustedProxies,
		cfg.Variables.Get("PAYMENTS_URL", "")}
	want := []any{"Library", "127.0.0.1:9001", "sqlite:db.sqlite", 25 * time.Second,
		[]string{"api.example.com", "192.0.2.1"},
		[]netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("192.0.2.1/32")},
		"https://pay.test"}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("LoadConfig() = %v, want %v", got, want)
	}
}

func TestLoadConfigDebugsInTheEnvironmentsOfADeveloperOnly(t *testing.T) {
	t.Chdir(t.TempDir())

	want := map[string]bool{
		"local": true, "development": true, "testing": true, "production": false, "staging": false, "Local": false, "": false,
	}
	got := map[string]bool{}

	for environment := range want {
		got[environment] = debugs(t, environment, "true")
	}

	if !maps.Equal(got, want) {
		t.Errorf("Debug for each APP_ENV = %v, want %v", got, want)
	}
}

func TestLoadConfigDoesNotDebugWithoutAppDebug(t *testing.T) {
	t.Chdir(t.TempDir())

	if debugs(t, "local", "") {
		t.Error("Debug = true without APP_DEBUG")
	}
}

func TestLoadConfigReportsAWrongSetting(t *testing.T) {
	for _, setting := range []wrongSetting{
		{"APP_DEBUG", "ture", `config: APP_DEBUG must be true or false, not "ture"`},
		{"SESSION_COOKIE", "ture", `config: SESSION_COOKIE must be true or false, not "ture"`},
		{"SESSION_LIFETIME", "two hours", `config: SESSION_LIFETIME must be an integer, not "two hours"`},
		{"LOG_LEVEL", "loud", `orbel: unknown LOG_LEVEL "loud": use debug, info, warn or error`},
		{"ACCESS_LOG_LEVEL", "loud", `orbel: unknown ACCESS_LOG_LEVEL "loud": use debug, info, warn or error`},
		{"TRUSTED_PROXIES", "proxy.local", `orbel: TRUSTED_PROXIES holds "proxy.local"`},
		{"PORT", "http", `orbel: PORT is a number from 0 to 65535, not "http"`},
		{"PORT", "65536", `orbel: PORT is a number from 0 to 65535, not "65536"`},
		{"IDEMPOTENCY_LIFETIME", "0", "orbel: IDEMPOTENCY_LIFETIME is a number of seconds from 1 to 9223372036, not 0"},
		{"WRITE_TIMEOUT", "0", "orbel: WRITE_TIMEOUT is a number of seconds from 1 to 9223372036, not 0"},
		{"SESSION_LIFETIME", "0", "orbel: SESSION_LIFETIME is a number of seconds from 1 to 9223372036, not 0"},
		{
			"SESSION_LIFETIME", "9223372037",
			"orbel: SESSION_LIFETIME is a number of seconds from 1 to 9223372036, not 9223372037",
		},
	} {
		t.Run(setting.name+"="+setting.value, setting.refused)
	}
}

func TestEveryMistakeOfTheConfigurationIsReportedAtOnce(t *testing.T) {
	t.Chdir(t.TempDir())

	names := []string{
		"PORT", "APP_DEBUG", "LOG_LEVEL", "LOG_FORMAT", "ACCESS_LOG_LEVEL", "TRUSTED_PROXIES", "DATABASE_MAX_CONNECTIONS",
		"DATABASE_TIMEOUT", "SESSION_COOKIE", "SESSION_LIFETIME", "IDEMPOTENCY_LIFETIME", "READ_TIMEOUT", "IDLE_TIMEOUT",
	}
	for _, name := range names {
		t.Setenv(name, "wrong")
	}

	_, err := orbel.LoadConfig(".env")
	mistakes := strings.Split(fmt.Sprint(err), "\n")

	if !slices.EqualFunc(mistakes, names, strings.Contains) {
		t.Errorf("LoadConfig() = %q, want a mistake for each of %v", mistakes, names)
	}
}

func TestLoadConfigRefusesAFileOutsideTheFolder(t *testing.T) {
	dir := t.TempDir()
	linkOutside(t, filepath.Join(dir, ".env"))
	t.Chdir(dir)

	if _, err := orbel.LoadConfig(".env"); !strings.Contains(fmt.Sprint(err), "cannot read .env") {
		t.Errorf("LoadConfig() = %v, want the error of .env", err)
	}
}

func TestNewReportsAConfigThatCannotWork(t *testing.T) {
	for _, broken := range []brokenConfig{
		{"a session lifetime under a second", func(cfg *orbel.Config) { cfg.SessionLifetime = time.Millisecond },
			"orbel: SessionLifetime must be 1 second or more, not 1ms"},
		{"a negative session lifetime", func(cfg *orbel.Config) { cfg.SessionLifetime = -time.Minute },
			"orbel: SessionLifetime must be 1 second or more, not -1m0s"},
		{"a negative timeout", func(cfg *orbel.Config) { cfg.Timeouts.Write = -time.Second },
			"orbel: the timeout WRITE_TIMEOUT must not be negative: -1s"},
		{"a negative pool", func(cfg *orbel.Config) { cfg.DatabaseMaxConnections = -1 },
			"orbel: DatabaseMaxConnections must be 1 or more, not -1"},
		{"three mistakes", func(cfg *orbel.Config) {
			cfg.SessionLifetime, cfg.DatabaseMaxConnections, cfg.Timeouts = 1, -1, orbel.Timeouts{Read: -1, Idle: -1}
		}, "orbel: SessionLifetime must be 1 second or more, not 1ns\n" +
			"orbel: DatabaseMaxConnections must be 1 or more, not -1\n" +
			"orbel: the timeout READ_TIMEOUT must not be negative: -1ns\n" +
			"orbel: the timeout IDLE_TIMEOUT must not be negative: -1ns"},
		{"an unknown database", func(cfg *orbel.Config) { cfg.DatabaseURL = "oracle://localhost/shop" },
			`orbel: DATABASE_URL starts with sqlite:, postgres:// or mysql://, not "oracle:"`},
	} {
		t.Run(broken.name, broken.refused)
	}
}

func TestNewGivesEachEmptyFieldItsDefault(t *testing.T) {
	t.Chdir(t.TempDir())

	cfg := built(t, empty, func(cfg *orbel.Config) { *cfg = orbel.Config{} }).Config()
	got := []any{cfg.Name, cfg.Version, cfg.Environment, cfg.Address, cfg.CachePath, cfg.UploadPath, cfg.DatabaseURL,
		cfg.SessionLifetime, cfg.Logger != nil, cfg.DatabaseMaxConnections}
	want := []any{"Orbel API", "1.0.0", "production", "127.0.0.1:8000", "storage/cache",
		"storage/uploads", "sqlite:storage/database.sqlite", 2 * time.Hour, true, 25}

	if !slices.Equal(got, want) {
		t.Errorf("Config() = %v, want %v", got, want)
	}
}

func TestConfigGivesACopyOfTheTrustedProxies(t *testing.T) {
	proxies := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	app := built(t, empty, func(cfg *orbel.Config) { cfg.TrustedProxies = proxies })
	proxies[0] = netip.MustParsePrefix("192.0.2.0/24")
	app.Config().TrustedProxies[0] = proxies[0]

	if got := app.Config().TrustedProxies; got[0] != netip.MustParsePrefix("10.0.0.0/8") {
		t.Errorf("TrustedProxies = %v, want the proxies given to New", got)
	}
}

func TestTheTextOfAConfigHidesTheURLsOfTheDatabases(t *testing.T) {
	cfg := orbel.Config{Name: "Shop", DatabaseURL: "sqlite:private.sqlite", DatabaseReadURL: "mysql://private"}

	var logs strings.Builder

	slog.New(slog.NewJSONHandler(&logs, nil)).Info("start", "config", cfg)

	shown := map[string]string{
		"%v": fmt.Sprint(cfg), "%+v": fmt.Sprintf("%+v", &cfg), "%#v": fmt.Sprintf("%#v", cfg), "slog": logs.String(),
	}

	for format, text := range shown {
		shown[format] = shownParts(text, "Name:Shop", "[hidden]", "private")
	}

	if parts := slices.Compact(slices.Collect(maps.Values(shown))); !slices.Equal(parts, []string{"Name:Shop [hidden]"}) {
		t.Errorf("the configuration is written %q", shown)
	}
}

func TestTheTextOfAConfigWithoutADatabaseHidesNothing(t *testing.T) {
	if got := shownParts(fmt.Sprint(orbel.Config{}), "[hidden]"); got != "" {
		t.Errorf("the text holds %s", got)
	}
}

// shownParts are those of the parts that the text holds.
func shownParts(text string, parts ...string) string {
	hidden := func(part string) bool { return !strings.Contains(text, part) }

	return strings.Join(slices.DeleteFunc(parts, hidden), " ")
}

func TestConfigGivesACopyOfTheHosts(t *testing.T) {
	hosts := []string{"API.example.com"}
	app := built(t, empty, func(cfg *orbel.Config) { cfg.Hosts = hosts })
	app.Config().Hosts[0] = "evil.example"

	if got := app.Config().Hosts; got[0] != "api.example.com" || hosts[0] != "API.example.com" {
		t.Errorf("Hosts = %v from %v, want the host given to New, left as it was", got, hosts)
	}
}

func TestLoadConfigReportsAWrongHost(t *testing.T) {
	t.Chdir(t.TempDir())

	for _, host := range []string{"https://api.example.com", "api.example.com:8000", "*.example.com", "[::1]"} {
		setting := wrongSetting{"APP_HOSTS", host, fmt.Sprintf("orbel: Hosts (APP_HOSTS) holds %q", host)}
		t.Run(host, setting.refused)
	}
}

// writeEnv writes the .env file of the working directory.
func writeEnv(t *testing.T, content string) {
	t.Helper()

	if err := os.WriteFile(".env", []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// loaded is the configuration of the .env file and the environment, for a test, which stops on an error.
func loaded(t *testing.T) orbel.Config {
	t.Helper()

	cfg, err := orbel.LoadConfig(".env")
	if err != nil {
		t.Fatal(err)
	}

	return cfg
}

// debugs tells whether the configuration of an environment debugs, given APP_DEBUG.
func debugs(t *testing.T, environment, debug string) bool {
	t.Helper()
	t.Setenv("APP_ENV", environment)
	t.Setenv("APP_DEBUG", debug)

	return loaded(t).Debug
}

// wrongSetting is an environment variable with a value LoadConfig refuses, and the message of the error.
type wrongSetting struct{ name, value, message string }

// refused fails the test unless LoadConfig refuses the setting with its message.
func (setting wrongSetting) refused(t *testing.T) {
	t.Setenv(setting.name, setting.value)

	if _, err := orbel.LoadConfig(".env"); !strings.Contains(fmt.Sprint(err), setting.message) {
		t.Errorf("LoadConfig() = %v, want %s", err, setting.message)
	}
}

// brokenConfig is a change of the configuration New refuses, and the message of the error.
type brokenConfig struct {
	name    string
	change  func(cfg *orbel.Config)
	message string
}

// refused fails the test unless New refuses the changed configuration with its message.
func (broken brokenConfig) refused(t *testing.T) {
	cfg := orbeltest.Config(t)
	broken.change(&cfg)

	app, err := orbel.New(cfg, empty)
	if app != nil || fmt.Sprint(err) != broken.message {
		t.Errorf("New() = %v, %v, want the error %q", app, err, broken.message)
	}
}

// linkOutside makes link a symbolic link to a file in another folder.
func linkOutside(t *testing.T, link string) {
	t.Helper()

	outside := filepath.Join(t.TempDir(), "secrets.env")
	if err := errors.Join(os.WriteFile(outside, []byte("APP_KEY=x\n"), 0o600), os.Symlink(outside, link)); err != nil {
		t.Fatal(err)
	}
}
