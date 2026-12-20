package orbel_test

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

// png is the smallest PNG header that content sniffing reads as image/png.
var png = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")

func avatars() (*orbel.App, error) {
	app, err := orbel.New()

	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, app *orbel.App) {
		r.Post("/avatars", func(r *orbel.Request) (any, error) {
			path, err := app.Upload(r.Input().File("avatar"), "avatars")

			return orbel.JSON{"name": r.Input().String("name"), "rank": r.Input().Int("rank"), "path": path}, err
		}).Rules(orbel.Rules{"name": "required|string", "rank": "integer", "avatar": "required|image|max:1"})
		r.Post("/files", func(r *orbel.Request) (any, error) {
			return app.Upload(r.Input().File("file"), "Bad Folder")
		}).Rules(orbel.Rules{"file": "required|file"})
	})

	return app, nil
}

func TestAnImageIsUploadedWithItsFields(t *testing.T) {
	client := orbeltest.New(t, avatars)
	form := orbeltest.Form{"name": "Ada", "rank": 2, "avatar": orbeltest.File("ada.PNG", png)}
	response := client.PostForm("/v1/avatars", form).
		AssertCreated().
		AssertJSONPath("data.name", "Ada").
		AssertJSONPath("data.rank", 2)
	path, _ := response.JSONPath("data.path").(string)

	if !strings.HasPrefix(path, "uploads/avatars/") || !strings.HasSuffix(path, ".png") || len(path) != 36 {
		t.Fatalf("path = %q", path)
	}

	root, err := os.OpenRoot(os.Getenv("UPLOAD_PATH"))

	if err != nil {
		t.Fatal(err)
	}

	content, err := root.ReadFile(strings.TrimPrefix(path, "uploads/"))

	if err != nil || string(content) != string(png) {
		t.Errorf("stored = %q, %v", content, err)
	}
}

func TestAnUploadIsValidated(t *testing.T) {
	client := orbeltest.New(t, avatars)

	client.PostForm("/v1/avatars", orbeltest.Form{"name": "Ada", "avatar": orbeltest.File("ada.png", []byte("<?php"))}).
		AssertUnprocessable().
		AssertJSONPath("errors.avatar", []string{"The avatar field must be a JPEG, PNG, GIF or WebP image."})
	large := slices.Concat(png, make([]byte, 2048))
	client.PostForm("/v1/avatars", orbeltest.Form{"name": "Ada", "avatar": orbeltest.File("ada.png", large)}).
		AssertJSONPath("errors.avatar", []string{"The avatar field must be at most 1 KB."})
	client.PostForm("/v1/avatars", orbeltest.Form{"name": "Ada", "avatar": "x"}).
		AssertJSONPath("errors.avatar", []string{"The avatar field must be a JPEG, PNG, GIF or WebP image."})
	client.PostForm("/v1/files", orbeltest.Form{"file": "text"}).
		AssertJSONPath("errors.file", []string{"The file field must be an uploaded file."})
	client.PostForm("/v1/files", orbeltest.Form{"file": orbeltest.File("a.txt", []byte("a"))}).AssertStatus(500)
	client.Post("/v1/avatars", orbel.JSON{}, "Content-Type", "text/plain").
		AssertStatus(415).
		AssertJSONPath("detail", "Send the body as application/json, or multipart/form-data with files.")
	client.Request("POST", "/v1/avatars", nil, "Content-Type", "multipart/form-data").
		AssertStatus(400).
		AssertJSONPath("detail", "The request body is not a valid multipart form.")
}

func TestARunnableExtensionIsNeverKept(t *testing.T) {
	client := orbeltest.New(t, avatars)

	for _, name := range []string{"ada.php", "ada.svg", "ada.html", "ada", "ada.verylongext"} {
		path, _ := client.PostForm("/v1/avatars", orbeltest.Form{"name": "Ada", "avatar": orbeltest.File(name, png)}).
			AssertCreated().
			JSONPath("data.path").(string)

		if strings.Contains(path[len("uploads/avatars/"):], ".") {
			t.Errorf("%s stored as %s", name, path)
		}
	}
}

func TestTheOpenAPIDocumentDescribesAnUpload(t *testing.T) {
	encoded, _ := json.Marshal(built(t, avatars).OpenAPI())
	want := `"multipart/form-data":{"schema":{"properties":{"avatar":{"description":"At most 1 KB","format":"binary",` +
		`"type":"string"}`

	if !strings.Contains(string(encoded), want) {
		t.Errorf("the document has no %s\n%s", want, encoded)
	}
}
