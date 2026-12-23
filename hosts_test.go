package orbel_test

import (
	"maps"
	"net/http"
	"testing"

	orbel "github.com/orbelhq/go-framework/v3"
	"github.com/orbelhq/go-framework/v3/orbeltest"
)

// hosted gives the API hosts of its own.
func hosted(cfg *orbel.Config) { cfg.Hosts = []string{"API.example.com", "2001:DB8::1"} }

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
	client := orbeltest.New(t, api, inDebug)

	answersHosts(t, client, map[string]int{
		"localhost:8000": 200, "127.0.0.1:8000": 200, "[::1]:8000": 200, "[::1]": 200, "LOCALHOST": 200,
		"rebound.example:8000": 421, "10.0.0.2": 421, "localhost.example": 421,
	})
	want(t, client.Get("/docs", "Host", "rebound.example"), status(http.StatusMisdirectedRequest),
		body("detail", "This API does not answer this host."))
}

func TestAnAPIWithHostsAnswersThemAndThisComputer(t *testing.T) {
	hosts := map[string]int{
		"api.example.com": 200, "Api.Example.Com:443": 200, "[2001:db8::1]:8000": 200, "localhost": 200,
		"example.com": 421, "a.api.example.com": 421,
	}

	answersHosts(t, orbeltest.New(t, api, hosted), hosts)
	answersHosts(t, orbeltest.New(t, api, inDebug, hosted), hosts)
}

func TestOutOfDebugAnAPIWithoutHostsAnswersAnyHost(t *testing.T) {
	answersHosts(t, orbeltest.New(t, api), map[string]int{"api.example.com": 200, "10.0.0.2:8000": 200})
}

func TestTheHealthCheckAnswersAnyHost(t *testing.T) {
	want(t, orbeltest.New(t, api, inDebug, hosted).Get("/health", "Host", "10.0.0.2:8000"), status(http.StatusOK))
}

func TestOnlyTheHealthCheckItselfAnswersAnyHost(t *testing.T) {
	client := orbeltest.New(t, serving(orbel.Post("/health", ok)), inDebug)

	want(t, client.Post("/health", nil, "Accept-Version", "1"), status(http.StatusOK))
	want(t, client.Post("/health", nil, "Accept-Version", "1", "Host", "rebound.example"),
		status(http.StatusMisdirectedRequest))
}
