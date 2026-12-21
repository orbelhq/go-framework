package orbel_test

import (
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func TestLoadConfig(t *testing.T) {
	t.Chdir(t.TempDir())

	cfg, err := orbel.LoadConfig(".env")
	if err != nil {
		t.Fatal(err)
	}

	got := []any{cfg.Name, cfg.Version, cfg.Environment, cfg.Debug, cfg.Address, cfg.StoragePath, cfg.CachePath,
		cfg.UploadPath, cfg.DatabaseURL, cfg.StoreInDatabase, cfg.SessionLifetime, cfg.SessionCookie}
	want := []any{"Orbel API", "1.0.0", "production", false, "127.0.0.1:8000", "storage/data", "storage/cache",
		"storage/uploads", "", false, 2 * time.Hour, false}

	if !slices.Equal(got, want) || cfg.Logger == nil || cfg.TrustedProxies != nil {
		t.Errorf("LoadConfig() = %v, want %v", got, want)
	}
}

func TestLoadConfigReadsTheFileThenTheEnvironment(t *testing.T) {
	t.Chdir(t.TempDir())
	writeEnv(t, "APP_NAME=Library\nPORT=9000\nSTORAGE_DRIVER=database\nDATABASE_URL=sqlite:db.sqlite\n"+
		"TRUSTED_PROXIES=10.0.0.0/8, 192.0.2.1\n")
	t.Setenv("PORT", "9001")

	cfg, err := orbel.LoadConfig(".env")
	if err != nil {
		t.Fatal(err)
	}

	proxies := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("192.0.2.1/32")}

	if cfg.Name != "Library" || cfg.Address != "127.0.0.1:9001" || !cfg.StoreInDatabase ||
		!slices.Equal(cfg.TrustedProxies, proxies) {
		t.Errorf("LoadConfig() = %+v", cfg)
	}
}

func TestLoadConfigNeverDebugsInProduction(t *testing.T) {
	for _, test := range []struct {
		name, environment, debug string
		want                     bool
	}{
		{"local with APP_DEBUG", "local", "true", true},
		{"local without APP_DEBUG", "local", "", false},
		{"production with APP_DEBUG", "production", "true", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Setenv("APP_ENV", test.environment)
			t.Setenv("APP_DEBUG", test.debug)

			if cfg, err := orbel.LoadConfig(".env"); err != nil || cfg.Debug != test.want {
				t.Errorf("Debug = %t, %v, want %t", cfg.Debug, err, test.want)
			}
		})
	}
}

func TestLoadConfigReportsAWrongSetting(t *testing.T) {
	for _, test := range []struct{ name, value, message string }{
		{"APP_DEBUG", "ture", `config: APP_DEBUG must be true or false, not "ture"`},
		{"SESSION_COOKIE", "ture", `config: SESSION_COOKIE must be true or false, not "ture"`},
		{"SESSION_LIFETIME", "two hours", `config: SESSION_LIFETIME must be an integer, not "two hours"`},
		{"LOG_LEVEL", "loud", `orbel: unknown LOG_LEVEL "loud": use debug, info, warn or error`},
		{"TRUSTED_PROXIES", "proxy.local", `orbel: TRUSTED_PROXIES holds "proxy.local"`},
		{"STORAGE_DRIVER", "memory", `orbel: STORAGE_DRIVER is json or database, not "memory"`},
		{"STORAGE_DRIVER", "database", "orbel: StoreInDatabase (STORAGE_DRIVER=database) needs a DatabaseURL"},
		{"PORT", "http", `orbel: PORT is a number from 0 to 65535, not "http"`},
		{"PORT", "65536", `orbel: PORT is a number from 0 to 65535, not "65536"`},
		{"SESSION_LIFETIME", "0", "orbel: SESSION_LIFETIME is a number of seconds from 1 to 9223372036, not 0"},
		{"SESSION_LIFETIME", "9223372037", "SESSION_LIFETIME"},
	} {
		t.Run(test.name+"="+test.value, func(t *testing.T) {
			t.Setenv(test.name, test.value)

			// Beyond 9223372036 seconds, a 32-bit int cannot even hold the value: only the variable is the same.
			if _, err := orbel.LoadConfig(".env"); err == nil || !strings.Contains(err.Error(), test.message) {
				t.Errorf("LoadConfig() = %v, want %s", err, test.message)
			}
		})
	}
}

func TestLoadConfigRefusesAFileOutsideTheFolder(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secrets.env")

	if err := os.WriteFile(outside, []byte("APP_KEY=x\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(outside, filepath.Join(dir, ".env")); err != nil {
		t.Fatal(err)
	}

	t.Chdir(dir)

	if _, err := orbel.LoadConfig(".env"); err == nil || !strings.Contains(err.Error(), "cannot read .env") {
		t.Errorf("LoadConfig() = %v, want the error of .env", err)
	}
}

func TestNewReportsAConfigThatCannotWork(t *testing.T) {
	for _, test := range []struct {
		name    string
		change  func(cfg *orbel.Config)
		message string
	}{
		{"a session lifetime under a second", func(cfg *orbel.Config) { cfg.SessionLifetime = time.Millisecond },
			"orbel: SessionLifetime must be 1 second or more, not 1ms"},
		{"a negative session lifetime", func(cfg *orbel.Config) { cfg.SessionLifetime = -time.Minute },
			"orbel: SessionLifetime must be 1 second or more, not -1m0s"},
		{"a database storage without a database", func(cfg *orbel.Config) { cfg.StoreInDatabase = true },
			"orbel: StoreInDatabase (STORAGE_DRIVER=database) needs a DatabaseURL (DATABASE_URL)"},
		{"an unknown database", func(cfg *orbel.Config) { cfg.DatabaseURL = "oracle://localhost/shop" },
			`orbel: DATABASE_URL starts with sqlite:, postgres:// or mysql://, not "oracle:"`},
	} {
		t.Run(test.name, func(t *testing.T) {
			app, err := configured(orbel.New, test.change)(orbeltest.Config(t))
			if app != nil || err == nil || err.Error() != test.message {
				t.Errorf("New() = %v, %v, want the error %q", app, err, test.message)
			}
		})
	}
}

func TestNewGivesEachEmptyFieldItsDefault(t *testing.T) {
	t.Chdir(t.TempDir())

	app, err := orbel.New(orbel.Config{})
	if err != nil {
		t.Fatal(err)
	}

	cfg := app.Config()
	got := []any{cfg.Name, cfg.Version, cfg.Environment, cfg.Address, cfg.StoragePath, cfg.CachePath, cfg.UploadPath,
		cfg.SessionLifetime}
	want := []any{"Orbel API", "1.0.0", "production", "127.0.0.1:8000", "storage/data", "storage/cache",
		"storage/uploads", 2 * time.Hour}

	if !slices.Equal(got, want) || cfg.Logger == nil {
		t.Errorf("Config() = %v, want %v", got, want)
	}
}

func TestConfigGivesACopyOfTheTrustedProxies(t *testing.T) {
	proxies := []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}
	app := built(t, configured(orbel.New, func(cfg *orbel.Config) { cfg.TrustedProxies = proxies }))
	proxies[0] = netip.MustParsePrefix("192.0.2.0/24")
	app.Config().TrustedProxies[0] = proxies[0]

	if got := app.Config().TrustedProxies; got[0] != netip.MustParsePrefix("10.0.0.0/8") {
		t.Errorf("TrustedProxies = %v, want the proxies given to New", got)
	}
}

// writeEnv writes the .env file of the working directory.
func writeEnv(t *testing.T, content string) {
	t.Helper()

	if err := os.WriteFile(".env", []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
