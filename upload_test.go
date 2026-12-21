package orbel_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework"
	"github.com/orbelhq/go-framework/orbeltest"
)

// png is the smallest PNG header that content sniffing reads as image/png.
var png = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")

// Avatar is the form of POST /v1/avatars; Attachment the form of POST /v1/files.
type (
	Avatar struct {
		Name   string                `json:"name" validate:"required"`
		Rank   int                   `json:"rank"`
		Avatar *multipart.FileHeader `json:"avatar" validate:"required,image,max=1"`
	}
	Attachment struct {
		File *multipart.FileHeader `json:"file" validate:"required"`
	}
)

func avatars(cfg orbel.Config) (*orbel.App, error) {
	app, err := orbel.New(cfg)
	if err != nil {
		return nil, err
	}

	app.Version(1, func(r *orbel.Router, app *orbel.App) {
		r.Post("/avatars", func(r *orbel.Request) (any, error) {
			in := orbel.Input[Avatar](r)
			path, err := app.Upload(in.Avatar, "avatars")

			return orbel.JSON{"name": in.Name, "rank": in.Rank, "path": path}, err
		}).Input(Avatar{})
		r.Post("/documents", func(r *orbel.Request) (any, error) {
			return app.Upload(orbel.Input[Attachment](r).File, "documents")
		}).Input(Attachment{})
		r.Post("/files", func(r *orbel.Request) (any, error) {
			return app.Upload(orbel.Input[Attachment](r).File, "Bad Folder")
		}).Input(Attachment{})
	})

	return app, nil
}

func TestAnImageIsUploadedWithItsFields(t *testing.T) {
	uploads := t.TempDir()
	client := orbeltest.New(t, configured(avatars, uploadsIn(uploads)))
	form := orbeltest.Form{"name": "Ada", "rank": 2, "avatar": orbeltest.File("ada.PNG", png)}
	response := client.PostForm("/v1/avatars", form)
	want(t, response, http.StatusCreated, body("data.name", "Ada"), body("data.rank", 2))
	path, _ := jsonPath(t, response, "data.path").(string)

	if !strings.HasPrefix(path, "uploads/avatars/") || !strings.HasSuffix(path, ".png") || len(path) != 36 {
		t.Fatalf("path = %q", path)
	}

	root, err := os.OpenRoot(uploads)
	if err != nil {
		t.Fatal(err)
	}

	content, err := root.ReadFile(strings.TrimPrefix(path, "uploads/"))
	if err != nil || string(content) != string(png) {
		t.Errorf("stored = %q, %v", content, err)
	}
}

// avatar posts an avatar to /v1/avatars.
func avatar(client *orbeltest.Client, value any) *orbeltest.Response {
	return client.PostForm("/v1/avatars", orbeltest.Form{"name": "Ada", "avatar": value})
}

func TestAnUploadedImageIsValidated(t *testing.T) {
	client := orbeltest.New(t, avatars)
	notAnImage := []string{"The avatar field must be a JPEG, PNG, GIF or WebP image."}

	want(t, avatar(client, orbeltest.File("ada.png", []byte("<?php"))), http.StatusUnprocessableEntity,
		body("errors.avatar", notAnImage))
	want(t, avatar(client, orbeltest.File("ada.png", slices.Concat(png, make([]byte, 2048)))), 0,
		body("errors.avatar", []string{"The avatar field must be at most 1 KB."}))
	want(t, avatar(client, "x"), 0, body("errors.avatar", notAnImage))
}

func TestAnUploadedFileIsValidated(t *testing.T) {
	client := orbeltest.New(t, avatars)

	want(t, client.PostForm("/v1/files", orbeltest.Form{"file": "text"}), http.StatusUnprocessableEntity,
		body("errors.file", []string{"The file field must be an uploaded file."}))
	want(t, client.PostForm("/v1/files", orbeltest.Form{"file": orbeltest.File("a.txt", []byte("a"))}), 500)
}

func TestAnUploadIsAMultipartForm(t *testing.T) {
	client := orbeltest.New(t, avatars)

	want(t, client.Post("/v1/avatars", orbel.JSON{}, "Content-Type", "text/plain"), http.StatusUnsupportedMediaType,
		body("detail", "Send the body as application/json, or multipart/form-data with files."))
	want(t, client.Request(http.MethodPost, "/v1/avatars", nil, "Content-Type", "multipart/form-data"),
		http.StatusBadRequest, body("detail", "The request body is not a valid multipart form."))
}

func TestARunnableExtensionIsNeverKept(t *testing.T) {
	client := orbeltest.New(t, avatars)

	for _, name := range []string{"ada.php", "ada.svg", "ada.html", "ada", "ada.verylongext", "ada.xml", "ada.jsp"} {
		response := client.PostForm(
			"/v1/documents",
			orbeltest.Form{"file": orbeltest.File(name, []byte("<?php echo 1;"))},
		)
		want(t, response, http.StatusCreated)

		if path, _ := jsonPath(t, response, "data").(string); strings.Contains(path[len("uploads/documents/"):], ".") {
			t.Errorf("%s stored as %s", name, path)
		}
	}
}

func TestTheExtensionComesFromTheContentWhenItTellsTheType(t *testing.T) {
	client := orbeltest.New(t, avatars)

	for name, want := range map[string]string{
		"x.php.png": ".gif", "notes.txt": ".txt", "report.docx": ".docx", "scan.pdf": ".pdf", "photo.jpg": ".png",
	} {
		content := map[string][]byte{".gif": []byte("GIF89a<?php system($_GET[1]); ?>"), ".png": png,
			".pdf": []byte("%PDF-1.4 test")}[want]
		form := orbeltest.Form{"file": orbeltest.File(name, append(content, 'x'))}
		path, _ := jsonPath(t, client.PostForm("/v1/documents", form), "data").(string)

		if !strings.HasSuffix(path, want) {
			t.Errorf("%s stored as %s, want %s", name, path, want)
		}
	}
}

func TestEveryImageNameKeepsTheExtensionOfItsContent(t *testing.T) {
	client := orbeltest.New(t, avatars)

	for _, name := range []string{
		"ada.php", "ada.svg", "ada.html", "ada", "ada.verylongext", "ada.xml", "ada.shtml", "ada.jsp", "ada.aspx",
	} {
		response := client.PostForm("/v1/avatars", orbeltest.Form{"name": "Ada", "avatar": orbeltest.File(name, png)})
		want(t, response, http.StatusCreated)
		path, _ := jsonPath(t, response, "data.path").(string)

		if strings.Count(path, ".") != 1 || !strings.HasSuffix(path, ".png") {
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

// stored returns the file of a form read the way a server reads a large upload: kept in a temporary file, which
// removeTemporary deletes.
func stored(t *testing.T, content []byte) (file *multipart.FileHeader, removeTemporary func()) {
	t.Helper()

	var body bytes.Buffer

	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "notes.txt")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := part.Write(content); err != nil {
		t.Fatal(err)
	}

	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	form, err := multipart.NewReader(&body, writer.Boundary()).ReadForm(0)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = form.RemoveAll() })

	return form.File["file"][0], func() { _ = form.RemoveAll() }
}

func TestAnUploadReportsWhatTheDiskRefuses(t *testing.T) {
	file, removeTemporary := stored(t, []byte("notes"))
	notADir := filepath.Join(t.TempDir(), "uploads")

	if err := os.WriteFile(notADir, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := built(t, configured(orbel.New, uploadsIn(notADir))).Upload(file, "notes"); err == nil {
		t.Error("Upload() stored a file under a file")
	}

	removeTemporary()

	if _, err := built(t, orbel.New).Upload(file, "notes"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("Upload() = %v, want the error of the missing temporary file", err)
	}
}

func TestAnUploadReportsAFolderItCannotWriteIn(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes in any folder")
	}

	file, _ := stored(t, []byte("notes"))

	// Write-only, the folder cannot be opened; read-only, no file can be created in it.
	for _, mode := range []os.FileMode{0o300, 0o500} {
		uploads := t.TempDir()

		if err := os.Mkdir(filepath.Join(uploads, "notes"), mode); err != nil {
			t.Fatal(err)
		}

		app := built(t, configured(orbel.New, uploadsIn(uploads)))

		if _, err := app.Upload(file, "notes"); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("Upload() in a folder of mode %o = %v, want a permission error", mode, err)
		}
	}
}

// uploadsIn keeps the uploads in the folder.
func uploadsIn(dir string) func(cfg *orbel.Config) {
	return func(cfg *orbel.Config) { cfg.UploadPath = dir }
}

func TestARouteWithoutFilesRefusesAMultipartForm(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.PostForm("/v1/users", orbeltest.Form{"email": "ada@example.com", "name": "Ada"}),
		http.StatusUnsupportedMediaType, body("detail", "Send the body as application/json."))
	want(t, client.Request("POST", "/v1/users", nil, "Content-Type", "text/plain"), http.StatusUnsupportedMediaType)
	want(t, client.Request("POST", "/v1/users", nil, "Content-Type", "application/x-www-form-urlencoded"),
		http.StatusUnsupportedMediaType)
	want(t, client.Get("/v1/users"), http.StatusOK, body("meta.total", 0))
	want(t, client.Request("POST", "/v1/users", nil, "Content-Type", ""), http.StatusUnprocessableEntity)
	want(t, client.Request("POST", "/v1/users", orbel.JSON{"name": "Ada"}, "Content-Type", ""),
		http.StatusUnsupportedMediaType)
}
