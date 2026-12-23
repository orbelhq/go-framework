package strictlint_test

import (
	"path/filepath"
	"testing"
)

const orbel = `"github.com/orbelhq/go-framework/v3`

// domainFiles are the files of a project by path, each followed by its findings as line:column: message.
var domainFiles = map[string][]string{
	"internal/users/routes.go": {
		"package users\n\nimport " + orbel + "\"\n\nfunc Routes(app *orbel.App) { NewHandler(NewService(app.Storage())) }\n",
	},
	"internal/users/handler.go": {
		"package users\n\nimport (\n\t\"net/http\"\n\t\"database/sql\"\n\t\"shop/internal/orders\"\n)\n\n" +
			"var show = orders.NewResponse\nvar list = orders.NewService\n",
		"5:2: database/sql is refused in the handler (roles)",
		"9:12: orders.NewResponse is the entry of another domain: call its service instead (roles)",
	},
	"internal/users/params.go": {
		"package users\n\nimport " + orbel + "/store\"\n\ntype CreateParams struct{ service Service }\n",
		"3:8: github.com/orbelhq/go-framework/v3/store is refused in the params (roles)",
		"5:35: Service is refused in the params (roles)",
	},
	"internal/users/response.go": {
		"package users\n\nfunc NewResponse(user User, service *Service) Response { return Response{} }\n",
		"3:38: Service is refused in the response (roles)",
	},
	"internal/users/service.go": {
		"package users\n\nimport (\n\tapi " + orbel + "\"\n\tsales \"shop/internal/orders\"\n)\n\n" +
			"var page = api.Response\nvar one = Response{}\nvar two = sales.Response{}\n",
		"4:2: github.com/orbelhq/go-framework/v3 is refused in the service (roles)",
		"9:11: Response is refused in the service (roles)",
		"10:11: sales.Response is the entry of another domain: call its service instead (roles)",
	},
	"internal/users/user.go": {
		"package users\n\nimport \"net/http\"\n\nvar status = http.StatusOK\n",
		"3:8: net/http is refused in the model (roles)",
	},
	"internal/users/client.go":       {"package users\n\nimport \"net/http\"\n\nvar one = http.DefaultClient\n"},
	"internal/users/service_test.go": {"package users_test\n\nimport \"net/http\"\n\nvar status = http.StatusOK\n"},
	"cmd/api/main.go":                {"package main\n\nimport \"shop/internal/users\"\n\nvar all = users.NewHandler\n"},
}

func TestEachFileOfADomainKeepsItsRole(t *testing.T) {
	expectRoles(t, domainFiles)
}

// expectRoles fails the test unless CheckDir finds what each of the files is followed by.
func expectRoles(t *testing.T, files map[string][]string) {
	t.Helper()

	folder := t.TempDir()

	var want []string

	for name, file := range files {
		path := filepath.Join(folder, filepath.FromSlash(name))
		writeFile(t, path, file[0])
		want = append(want, located(path, file[1:])...)
	}

	expectFindings(t, folder, want)
}
