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
	"reflect"
	"slices"
	"strings"
	"testing"

	orbel "github.com/orbelhq/go-framework/v2"
	"github.com/orbelhq/go-framework/v2/orbeltest"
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

// avatars stores an image, a document, and a file in a folder that no upload can go to.
func avatars(app *orbel.App) {
	storing := func(folder string) orbel.HandlerFunc[Attachment, string] {
		return func(_ *orbel.Request, in Attachment) (string, error) { return app.Uploads().Store(in.File, folder) }
	}

	app.Version(1, orbel.Routes{
		orbel.Post("/avatars", func(_ *orbel.Request, in Avatar) (orbel.JSON, error) {
			path, err := app.Uploads().Store(in.Avatar, "avatars")

			return orbel.JSON{"name": in.Name, "rank": in.Rank, "path": path}, err
		}),
		orbel.Post("/documents", storing("documents")),
		orbel.Post("/files", storing("Bad Folder")),
	})
}

func TestAnImageIsUploadedWithItsFields(t *testing.T) {
	uploads := t.TempDir()
	client := orbeltest.New(t, avatars, uploadsIn(uploads))
	response := client.PostForm(
		"/v1/avatars",
		orbeltest.Form{"name": "Ada", "rank": 2, "avatar": orbeltest.File("ada.PNG", png)},
	)
	want(t, response, status(http.StatusOK), body("data.name", "Ada"), body("data.rank", 2))

	path, _ := jsonPath(t, response, "data.path").(string)
	got := []any{strings.HasPrefix(path, "uploads/avatars/"), strings.HasSuffix(path, ".png"), len(path),
		storedIn(t, uploads, path)}

	if !reflect.DeepEqual(got, []any{true, true, 46, string(png)}) {
		t.Errorf("under uploads/avatars/, a .png, length, content = %v (path %q)", got, path)
	}
}

// storedIn is the content of the file an upload stored at path, read in the folder of the uploads.
func storedIn(t *testing.T, uploads, path string) string {
	t.Helper()

	root, err := os.OpenRoot(uploads)
	if err != nil {
		t.Fatal(err)
	}

	content, err := root.ReadFile(strings.TrimPrefix(path, "uploads/"))
	if err != nil {
		t.Error(err)
	}

	return string(content)
}

// avatar posts an avatar to /v1/avatars.
func avatar(client *orbeltest.Client, value any) *orbeltest.Response {
	return client.PostForm("/v1/avatars", orbeltest.Form{"name": "Ada", "avatar": value})
}

func TestAnUploadedImageIsValidated(t *testing.T) {
	client := orbeltest.New(t, avatars)
	notAnImage := []string{"The avatar field must be a JPEG, PNG, GIF or WebP image."}

	want(t, avatar(client, orbeltest.File("ada.png", []byte("<?php"))), status(http.StatusUnprocessableEntity),
		body("errors.avatar", notAnImage))
	want(t, avatar(client, orbeltest.File("ada.png", slices.Concat(png, make([]byte, 2048)))),
		body("errors.avatar", []string{"The avatar field must be at most 1 KB."}))
	want(t, avatar(client, "x"), body("errors.avatar", notAnImage))
}

func TestAnUploadedFileIsValidated(t *testing.T) {
	client := orbeltest.New(t, avatars)

	want(t, client.PostForm("/v1/files", orbeltest.Form{"file": "text"}), status(http.StatusUnprocessableEntity),
		body("errors.file", []string{"The file field must be an uploaded file."}))
	want(t, client.PostForm("/v1/files", orbeltest.Form{"file": orbeltest.File("a.txt", []byte("a"))}), status(500))
}

func TestAnUploadIsAMultipartForm(t *testing.T) {
	client := orbeltest.New(t, avatars)

	want(t, client.Post("/v1/avatars", orbel.JSON{}, "Content-Type", "text/plain"),
		status(http.StatusUnsupportedMediaType),
		body("detail", "Send the body as application/json, or multipart/form-data with files."))
	want(t, client.Send(bare(t, http.MethodPost, "/v1/avatars"), "Content-Type", "multipart/form-data"),
		status(http.StatusBadRequest), body("detail", "The request body is not a valid multipart form."))
}

func TestARunnableExtensionIsNeverKept(t *testing.T) {
	client := orbeltest.New(t, avatars)

	for _, name := range []string{"ada.php", "ada.svg", "ada.html", "ada", "ada.verylongext", "ada.xml", "ada.jsp"} {
		storedWithoutExtension(t, client, name)
	}
}

func TestTheExtensionComesFromTheContentWhenItTellsTheType(t *testing.T) {
	client := orbeltest.New(t, avatars)

	for name, extension := range map[string]string{
		"x.php.png": ".gif", "notes.txt": ".txt", "report.docx": ".docx", "scan.pdf": ".pdf", "photo.jpg": ".png",
	} {
		form := orbeltest.Form{"file": orbeltest.File(name, append(contents[extension], 'x'))}

		path, _ := jsonPath(t, client.PostForm("/v1/documents", form), "data").(string)
		if !strings.HasSuffix(path, extension) {
			t.Errorf("%s stored as %s, want %s", name, path, extension)
		}
	}
}

func TestEveryImageNameKeepsTheExtensionOfItsContent(t *testing.T) {
	client := orbeltest.New(t, avatars)

	for _, name := range []string{
		"ada.php", "ada.svg", "ada.html", "ada", "ada.verylongext", "ada.xml", "ada.shtml", "ada.jsp", "ada.aspx",
	} {
		storedAsPNG(t, client, name)
	}
}

// storedWithoutExtension fails the test unless a document with a runnable name is stored without an extension.
func storedWithoutExtension(t *testing.T, client *orbeltest.Client, name string) {
	t.Helper()

	response := client.PostForm("/v1/documents", orbeltest.Form{"file": orbeltest.File(name, []byte("<?php echo 1;"))})
	want(t, response, status(http.StatusOK))

	path, _ := jsonPath(t, response, "data").(string)
	if rest, found := strings.CutPrefix(path, "uploads/documents/"); !found || strings.Contains(rest, ".") {
		t.Errorf("%s stored as %s", name, path)
	}
}

// contents are the starts of files whose type their content tells, by extension.
var contents = map[string][]byte{
	".gif": []byte("GIF89a<?php system($_GET[1]); ?>"), ".png": png, ".pdf": []byte("%PDF-1.4 test"),
}

// storedAsPNG fails the test unless a PNG avatar is stored with the one extension .png, whatever its name.
func storedAsPNG(t *testing.T, client *orbeltest.Client, name string) {
	t.Helper()

	response := client.PostForm("/v1/avatars", orbeltest.Form{"name": "Ada", "avatar": orbeltest.File(name, png)})
	want(t, response, status(http.StatusOK))

	path, _ := jsonPath(t, response, "data.path").(string)
	if strings.Count(path, ".") != 1 || !strings.HasSuffix(path, ".png") {
		t.Errorf("%s stored as %s", name, path)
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

func TestAnUploadReportsAFolderItCannotWriteIn(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes in any folder")
	}

	file, _ := stored(t, []byte("notes"))

	// Write-only, the folder cannot be opened; read-only, no file can be created in it.
	for _, mode := range []os.FileMode{0o300, 0o500} {
		refusedIn(t, file, mode)
	}
}

// refusedIn fails the test unless an upload in a folder of the mode fails with a permission error.
func refusedIn(t *testing.T, file *multipart.FileHeader, mode os.FileMode) {
	t.Helper()

	uploads := t.TempDir()
	if err := os.Mkdir(filepath.Join(uploads, "notes"), mode); err != nil {
		t.Fatal(err)
	}

	app := built(t, empty, uploadsIn(uploads))
	if _, err := app.Uploads().Store(file, "notes"); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Upload() in a folder of mode %o = %v, want a permission error", mode, err)
	}
}

// uploadsIn keeps the uploads in the folder.
func uploadsIn(dir string) func(cfg *orbel.Config) {
	return func(cfg *orbel.Config) { cfg.UploadPath = dir }
}

func TestARouteWithoutFilesRefusesAMultipartForm(t *testing.T) {
	client := orbeltest.New(t, api)

	want(t, client.PostForm("/v1/users", orbeltest.Form{"email": "ada@example.com", "name": "Ada"}),
		status(http.StatusUnsupportedMediaType), body("detail", "Send the body as application/json."))
	want(t, client.Send(bare(t, http.MethodPost, "/v1/users"), "Content-Type", "text/plain"),
		status(http.StatusUnsupportedMediaType))
	want(t, client.Send(bare(t, http.MethodPost, "/v1/users"), "Content-Type", "application/x-www-form-urlencoded"),
		status(http.StatusUnsupportedMediaType))
	want(t, client.Get("/v1/users"), status(http.StatusOK), body("meta.total", 0))
}

func TestAFormAboveItsLimitAnswers413(t *testing.T) {
	form := orbeltest.Form{"avatar": orbeltest.File("ada.png", bytes.Repeat([]byte{1}, 11<<20))}

	want(t, orbeltest.New(t, avatars).PostForm("/v1/avatars", form), status(http.StatusRequestEntityTooLarge),
		body("detail", "The request body is larger than 10485760 bytes."))
}

func TestARouteChoosesTheLimitOfItsForm(t *testing.T) {
	form := orbeltest.Form{"avatar": orbeltest.File("ada.png", bytes.Repeat([]byte{1}, 2_000))}
	client := orbeltest.New(t, serving(orbel.Post("/avatars", itsInput[Avatar]).MaxBody(1_000)))

	want(t, client.PostForm("/v1/avatars", form), status(http.StatusRequestEntityTooLarge),
		body("detail", "The request body is larger than 1000 bytes."))
}

func TestAPatchThatTakesFilesSaysSo(t *testing.T) {
	client := orbeltest.New(t, serving(orbel.Patch("/avatars", itsInput[Avatar])))

	want(t, client.Send(bare(t, http.MethodOptions, "/v1/avatars")), status(http.StatusNoContent),
		header("Accept-Patch", "application/json, multipart/form-data"))
}
