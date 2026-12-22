package orbel_test

import (
	"maps"
	"net/http"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

// hosted is the API with a host of its own.
func hosted(build func(orbel.Config) (*orbel.App, error)) func(orbel.Config) (*orbel.App, error) {
	return configured(build, func(cfg *orbel.Config) { cfg.Hosts = []string{"API.example.com", "2001:DB8::1"} })
}

// debugged is the API in debug.
func debugged(build func(orbel.Config) (*orbel.App, error)) func(orbel.Config) (*orbel.App, error) {
	return configured(build, func(cfg *orbel.Config) { cfg.Debug = true })
}

// answersHosts fails the test unless the API answers each host with its status.
func answersHosts(t *testing.T, client *orbeltest.Client, hosts map[string]int) {
	t.Helper()

	got := map[string]int{}

	for host := range hosts {
		got[host] = client.Get("/v1/users", "Host", host).Status
	}

	if !maps.Equal(got, hosts) {
		t.Errorf("the status for each Host = %v, want %v", got, hosts)
	}
}

func TestInDebugAnAPIAnswersThisComputerOnly(t *testing.T) {
	client := orbeltest.New(t, debugged(api))

	answersHosts(t, client, map[string]int{
		"localhost:8000": 200, "127.0.0.1:8000": 200, "[::1]:8000": 200, "[::1]": 200, "LOCALHOST": 200,
		"rebound.example:8000": 421, "10.0.0.2": 421, "localhost.example": 421,
	})
	want(t, client.Get("/docs", "Host", "rebound.example"), http.StatusMisdirectedRequest,
		body("detail", "This API does not answer this host."))
}

func TestAnAPIWithHostsAnswersThemAndThisComputer(t *testing.T) {
	hosts := map[string]int{
		"api.example.com": 200, "Api.Example.Com:443": 200, "[2001:db8::1]:8000": 200, "localhost": 200,
		"example.com": 421, "a.api.example.com": 421,
	}

	answersHosts(t, orbeltest.New(t, hosted(api)), hosts)
	answersHosts(t, orbeltest.New(t, debugged(hosted(api))), hosts)
}

func TestOutOfDebugAnAPIWithoutHostsAnswersAnyHost(t *testing.T) {
	answersHosts(t, orbeltest.New(t, api), map[string]int{"api.example.com": 200, "10.0.0.2:8000": 200})
}

func TestTheHealthCheckAnswersAnyHost(t *testing.T) {
	want(t, orbeltest.New(t, debugged(hosted(api))).Get("/health", "Host", "10.0.0.2:8000"), http.StatusOK)
}

func TestOnlyTheHealthCheckItselfAnswersAnyHost(t *testing.T) {
	client := orbeltest.New(t, debugged(func(cfg orbel.Config) (*orbel.App, error) {
		app, err := orbel.New(cfg)
		app.Version(1, func(r *orbel.Router, _ *orbel.App) { orbel.Post(r, "/health", named("health")) })

		return app, err
	}))

	want(t, client.Post("/health", nil, "Accept-Version", "1"), http.StatusOK)
	want(t, client.Post("/health", nil, "Accept-Version", "1", "Host", "rebound.example"), http.StatusMisdirectedRequest)
}
