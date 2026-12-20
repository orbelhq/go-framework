//go:build unix

package orbel_test

import (
	"net"
	"net/http"
	"strconv"
	"syscall"
	"testing"
	"time"
)

func TestRunServesUntilSIGTERM(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")

	if err != nil {
		t.Fatal(err)
	}

	port := strconv.Itoa(listener.Addr().(*net.TCPAddr).Port)
	_ = listener.Close()
	t.Setenv("PORT", port)

	app := built(t, api)
	stopped := make(chan error, 1)

	go func() { stopped <- app.Run() }()

	if !answers(t, "http://127.0.0.1:"+port+"/health") {
		t.Fatal("the API does not answer /health")
	}

	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}

	select {
	case err := <-stopped:
		if err != nil {
			t.Errorf("Run() = %v after SIGTERM, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("Run() did not stop on SIGTERM")
	}
}

func TestRunReturnsTheErrorOfTheServer(t *testing.T) {
	t.Setenv("PORT", "-1")

	if err := built(t, api).Run(); err == nil {
		t.Error("Run() served on port -1")
	}
}

// answers waits up to two seconds for the server to answer 200 on the URL.
func answers(t *testing.T, url string) bool {
	request, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)

	for range 40 {
		if response, err := http.DefaultClient.Do(request); err == nil {
			_ = response.Body.Close()

			return response.StatusCode == http.StatusOK
		}

		time.Sleep(50 * time.Millisecond)
	}

	return false
}
