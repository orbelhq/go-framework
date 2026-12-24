package orbel

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"time"

	"github.com/orbelhq/go-framework/v2/config"
)

// Config is what an API needs to start. LoadConfig reads it from .env and the environment; a test or a program
// can also write it by hand: New gives each empty field its default and checks the result.
type Config struct {
	// Name is the name of the API (APP_NAME), "Orbel API" by default.
	Name string
	// Version is the version of the API in its OpenAPI document (APP_VERSION), "1.0.0" by default.
	Version string
	// Environment is APP_ENV, "production" by default.
	Environment string
	// Debug shows /docs, /openapi.json and the message of internal errors (APP_DEBUG). LoadConfig sets it only when
	// APP_ENV is local, development or testing; a Config written by hand decides for itself.
	Debug bool
	// Hosts are the names and addresses that clients call the API by, without a port (APP_HOSTS=api.example.com);
	// localhost is always one. Empty, a request to any host is served out of debug.
	Hosts []string
	// Address is where Run listens (HOST and PORT), 127.0.0.1:8000 by default.
	Address string
	// CachePath holds the cache (CACHE_PATH), storage/cache by default.
	CachePath string
	// UploadPath holds the uploaded files (UPLOAD_PATH), storage/uploads by default.
	UploadPath string
	// DatabaseURL is the database (DATABASE_URL), sqlite:storage/database.sqlite by default: sqlite:path,
	// postgres://... or mysql://....
	DatabaseURL string
	// DatabaseMaxConnections is the most connections that each process of the API keeps open to the database
	// (DATABASE_MAX_CONNECTIONS), 25 by default when 0. A request waits for a free one until it ends, which may be
	// when its client leaves: this number times the processes must stay under the max_connections of the server.
	DatabaseMaxConnections int
	// DatabaseTimeout is the database.StatementTimeout of each connection (DATABASE_TIMEOUT, in seconds): LoadConfig
	// sets 30 seconds, and 0 sets no limit. A limit that DATABASE_URL sets wins. A migration has none.
	DatabaseTimeout time.Duration
	// SessionLifetime is how long a session lasts (SESSION_LIFETIME, in seconds), 2 hours by default.
	SessionLifetime time.Duration
	// SessionCookie gives the session in a cookie too, for a browser (SESSION_COOKIE).
	SessionCookie bool
	// IdempotencyLifetime is how long an Idempotent route keeps an answer (IDEMPOTENCY_LIFETIME), a day by default.
	IdempotencyLifetime time.Duration
	// TrustedProxies are the proxies whose X-Forwarded-For is read (TRUSTED_PROXIES=10.0.0.0/8,192.168.1.10).
	TrustedProxies []netip.Prefix
	// Timeouts are how long the server waits for a client, and for the requests in flight when it stops.
	Timeouts Timeouts
	// Logger receives the logs, on the standard error by default; LoadConfig sets its level from LOG_LEVEL, info
	// by default. A record logged with the context of a request carries its request_id.
	Logger *slog.Logger
	// AccessLogLevel is the level of the line that each request writes in the log (ACCESS_LOG_LEVEL), debug by default,
	// which the log of a server leaves out.
	AccessLogLevel slog.Leveler
	// RateCounter counts the requests of Throttle; nil counts them in the memory of the process. App.RateCounter
	// replaces it.
	RateCounter RateCounter
	// Variables are those that LoadConfig read, for the settings of the project: Variables.Get("PAYMENTS_URL", "").
	Variables config.Env
}

// String is the configuration for a person or a log, without the address of the database, which holds its password, nor
// the variables. A JSON encoder still writes every field: never send a Config to a client.
func (c Config) String() string {
	type fields Config

	shown := fields(c)
	if shown.DatabaseURL != "" {
		shown.DatabaseURL = "[hidden]"
	}

	return fmt.Sprintf("%+v", shown)
}

// GoString is the text of %#v, the same as String.
func (c Config) GoString() string {
	return c.String()
}

// LogValue is what log/slog writes, in JSON too, the same as String.
func (c Config) LogValue() slog.Value {
	return slog.StringValue(c.String())
}

// LoadConfig reads the configuration from the .env file at path, which may be missing, and from the environment,
// which wins over the file, then gives each missing setting its default. It returns the mistakes of all the settings
// in one error.
func LoadConfig(path string) (Config, error) {
	env, err := config.Load(path)
	if err != nil {
		return Config{}, fmt.Errorf("orbel: cannot read %s: %w", path, err)
	}

	cfg, err := readConfig(env)
	if err != nil {
		return Config{}, err
	}

	cfg = cfg.withDefaults()

	return cfg, cfg.check()
}

// readConfig reads the settings of the environment, without their defaults.
func readConfig(env config.Env) (Config, error) {
	address, err := listenAddress(env.Get("HOST", "127.0.0.1"), env.Get("PORT", "8000"))
	cfg := Config{
		Name: env.Get("APP_NAME", ""), Version: env.Get("APP_VERSION", ""), Environment: env.Get("APP_ENV", ""),
		Address: address, DatabaseURL: env.Get("DATABASE_URL", defaultDatabase),
		CachePath: env.Get("CACHE_PATH", ""), UploadPath: env.Get("UPLOAD_PATH", ""),
		Hosts: listEntries(env.Get("APP_HOSTS", "")), Variables: env,
	}

	return cfg, errors.Join(err, cfg.readChecked(env))
}

// listenAddress joins HOST and PORT, a port number from 0 to 65535.
func listenAddress(host, port string) (string, error) {
	if !isPort(port) {
		return "", fmt.Errorf("orbel: PORT is a number from 0 to 65535, not %q", port)
	}

	return net.JoinHostPort(host, port), nil
}

// isPort tells whether the text is a port number, from 0 to 65535.
func isPort(port string) bool {
	number, err := strconv.Atoi(port)

	return err == nil && number >= 0 && number <= math.MaxUint16
}

// readChecked reads the settings that can be wrong, and returns the mistakes of all of them: APP_DEBUG, the levels
// of the log, TRUSTED_PROXIES, the database, the sessions, the lifetimes and the timeouts.
func (c *Config) readChecked(env config.Env) error {
	return errors.Join(c.readDebug(env), c.readLogger(env), c.readProxies(env), c.readPool(env),
		c.readDatabaseTimeout(env), c.readSessions(env), c.readLifetimes(env), c.readTimeouts(env))
}

// developments are the values of APP_ENV of a developer: a server with another one, even misspelled, is in production.
var developments = []string{"local", "development", "testing"}

// IsDevelopment tells whether APP_ENV is local, development or testing: there alone APP_DEBUG counts, and orbel db
// reset may erase the database.
func (c Config) IsDevelopment() bool {
	return slices.Contains(developments, c.Environment)
}

// readDebug reads APP_DEBUG, which any other environment than those of a developer ignores.
func (c *Config) readDebug(env config.Env) error {
	debug, err := env.Bool("APP_DEBUG", false)
	c.Debug = debug && c.IsDevelopment()

	return err
}

// readLogger reads LOG_LEVEL and ACCESS_LOG_LEVEL.
func (c *Config) readLogger(env config.Env) error {
	logger, err := newLogger(env.Get("LOG_LEVEL", "info"))
	line, lineErr := parseLevel("ACCESS_LOG_LEVEL", env.Get("ACCESS_LOG_LEVEL", "debug"))
	c.Logger, c.AccessLogLevel = logger, line

	return errors.Join(err, lineErr)
}

// readSessions reads SESSION_COOKIE.
func (c *Config) readSessions(env config.Env) error {
	var err error

	c.SessionCookie, err = env.Bool("SESSION_COOKIE", false)

	return err
}

// readLifetimes reads SESSION_LIFETIME and IDEMPOTENCY_LIFETIME.
func (c *Config) readLifetimes(env config.Env) error {
	session, sessionErr := readLifetime(env, "SESSION_LIFETIME", defaultSessionLifetime)
	idempotency, idempotencyErr := readLifetime(env, "IDEMPOTENCY_LIFETIME", defaultIdempotencyLifetime)
	c.SessionLifetime, c.IdempotencyLifetime = session, idempotency

	return errors.Join(sessionErr, idempotencyErr)
}

// readLifetime reads a number of seconds, from 1 second to about 292 years.
func readLifetime(env config.Env, name string, fallback time.Duration) (time.Duration, error) {
	seconds, err := env.Int(name, int(fallback/time.Second))
	if err == nil && !isLifetime(seconds) {
		err = fmt.Errorf("orbel: %s is a number of seconds from 1 to %d, not %d", name, math.MaxInt64/time.Second, seconds)
	}

	return time.Duration(seconds) * time.Second, err
}

// isLifetime tells whether a number of seconds is a lifetime: one of 0 or less would keep the sessions in the cache
// forever; a longer one would overflow.
func isLifetime(seconds int) bool {
	return seconds >= 1 && int64(seconds) <= math.MaxInt64/int64(time.Second)
}

// The values without APP_ENV, SESSION_LIFETIME and IDEMPOTENCY_LIFETIME.
const (
	production                 = "production"
	defaultSessionLifetime     = 2 * time.Hour
	defaultIdempotencyLifetime = 24 * time.Hour
)

// withDefaults gives each empty field its default.
func (c Config) withDefaults() Config {
	c.Name = cmp.Or(c.Name, "Orbel API")
	c.Version = cmp.Or(c.Version, "1.0.0")
	c.Environment = cmp.Or(c.Environment, production)
	c.Address = cmp.Or(c.Address, "127.0.0.1:8000")
	c.Hosts = canonicalHosts(c.Hosts)
	c.TrustedProxies = slices.Clone(c.TrustedProxies)
	c.Timeouts = c.Timeouts.withDefaults()

	return c.withStorageDefaults().withLogDefaults()
}

// withStorageDefaults gives the database, the files and how long the API keeps things their defaults.
func (c Config) withStorageDefaults() Config {
	c.DatabaseURL = cmp.Or(c.DatabaseURL, defaultDatabase)
	c.DatabaseMaxConnections = cmp.Or(c.DatabaseMaxConnections, defaultMaxConnections)
	c.CachePath = cmp.Or(c.CachePath, "storage/cache")
	c.UploadPath = cmp.Or(c.UploadPath, "storage/uploads")
	c.SessionLifetime = cmp.Or(c.SessionLifetime, defaultSessionLifetime)
	c.IdempotencyLifetime = cmp.Or(c.IdempotencyLifetime, defaultIdempotencyLifetime)

	return c
}

// withLogDefaults gives the logs their defaults.
func (c Config) withLogDefaults() Config {
	c.Logger = withRequestIDs(cmp.Or(c.Logger, slog.New(slog.NewTextHandler(os.Stderr, nil))))
	c.AccessLogLevel = cmp.Or[slog.Leveler](c.AccessLogLevel, slog.LevelDebug)

	return c
}

// check returns all that, in the configuration, its defaults given, cannot work.
func (c Config) check() error {
	return errors.Join(checkLifetime("SessionLifetime", c.SessionLifetime),
		checkLifetime("IdempotencyLifetime", c.IdempotencyLifetime), c.checkHosts(), c.checkPool(),
		checkDatabaseTimeout(c.DatabaseTimeout), c.Timeouts.check())
}

func checkLifetime(name string, lifetime time.Duration) error {
	if lifetime < time.Second {
		return fmt.Errorf("orbel: %s must be 1 second or more, not %s", name, lifetime)
	}

	return nil
}

// defaultDatabase is the database without DATABASE_URL.
const defaultDatabase = "sqlite:storage/database.sqlite"

// defaultMaxConnections is the most connections to the database without DATABASE_MAX_CONNECTIONS.
const defaultMaxConnections = 25

// readPool reads DATABASE_MAX_CONNECTIONS, a number of 1 or more.
func (c *Config) readPool(env config.Env) error {
	most, err := env.Int("DATABASE_MAX_CONNECTIONS", defaultMaxConnections)
	if err != nil {
		return err
	}

	// The 0 of a Config written by hand is its default: in the environment, it is a mistake.
	if most < 1 {
		return fmt.Errorf("orbel: DATABASE_MAX_CONNECTIONS is a number of 1 or more, not %d", most)
	}

	c.DatabaseMaxConnections = most

	return nil
}

// checkPool tells whether the pool can hold a connection.
func (c Config) checkPool() error {
	if c.DatabaseMaxConnections < 1 {
		return fmt.Errorf("orbel: DatabaseMaxConnections must be 1 or more, not %d", c.DatabaseMaxConnections)
	}

	return nil
}
