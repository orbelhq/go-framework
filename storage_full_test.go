package orbel_test

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

func TestAFullJSONTableAnswers507AndLogsWhatToDo(t *testing.T) {
	log, folder := new(bytes.Buffer), t.TempDir()
	rows := []byte(`{"1": {"name": "` + strings.Repeat("a", 8<<20) + `"}}`)

	if err := os.WriteFile(filepath.Join(folder, "users.json"), rows, 0o600); err != nil {
		t.Fatal(err)
	}

	inFolder := configured(api, func(cfg *orbel.Config) { cfg.StoragePath = folder })
	client := orbeltest.New(t, logged(inFolder, log))

	want(
		t,
		client.Post("/v1/users", orbel.JSON{"email": "ada@example.com", "name": "Ada"}),
		http.StatusInsufficientStorage,
		body("detail", "The storage is full."),
	)
	holdsAll(t, log.String(), "users.json would exceed 8 MiB", "STORAGE_DRIVER=database")
}
