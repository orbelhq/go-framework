package console

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// majorVersion is the last element of the path of a module from its version 2 on: example.com/clock/v2.
var majorVersion = regexp.MustCompile(`/v\d+$`)

// nextVersionCode is the code of version N+1: the function VN of routes/vN.go and its list of domains, renamed. The
// functions of the domains stay in the file of the last version, where the new version calls them until it breaks one:
// a package declares a function once.
func (p project) nextVersionCode(last int) ([]byte, error) {
	source, err := p.readSource(versionRoutesFile(last))
	if err != nil {
		return nil, err
	}

	return renamedCode(source, last)
}

// renamedCode is the code of the version renamed from last to the next.
func renamedCode(source *goSource, last int) ([]byte, error) {
	if err := source.renameVersion(last); err != nil {
		return nil, err
	}

	return source.source()
}

// renameVersion keeps the function VN alone, renames it and every use of it VN+1, and in its documentation the words
// VN, version N and /vN.
func (s *goSource) renameVersion(last int) error {
	function := s.function(versionFunction(last))
	if function == nil {
		return fmt.Errorf("%s has no func V%d", s.name, last)
	}

	s.removeFunctionsBut(function)
	s.removeUnusedImports()
	s.renameFunction(function, last)
	s.renameList(last)

	return nil
}

// renameFunction renames the function VN and every use of it VN+1, and the words of its documentation.
func (s *goSource) renameFunction(function *ast.FuncDecl, last int) {
	s.renameAll(function.Name.Name, versionFunction(last+1))
	s.renameDoc(function.Doc, last)
}

// renameList renames the list of the routes of the domains of version N, if any, and the words of its documentation.
func (s *goSource) renameList(last int) {
	spec, decl := s.variable(domainList(last))
	if spec == nil {
		return
	}

	s.renameAll(domainList(last), domainList(last+1))
	s.renameDoc(cmp.Or(spec.Doc, decl.Doc), last)
}

// removeFunctionsBut removes the functions of the file and their documentation, except this one.
func (s *goSource) removeFunctionsBut(kept *ast.FuncDecl) {
	s.file.Decls = slices.DeleteFunc(s.file.Decls, func(decl ast.Decl) bool {
		function, ok := decl.(*ast.FuncDecl)
		if !ok || function == kept {
			return false
		}

		s.remove(function.Doc, function)

		return true
	})
}

// remove removes the node and its documentation, if any.
func (s *goSource) remove(doc *ast.CommentGroup, node ast.Node) {
	start := node.Pos()
	if doc != nil {
		start = doc.Pos()
	}

	s.edits = append(s.edits, edit{start: s.offset(start), end: s.offset(node.End())})
}

// removeUnusedImports removes the imports whose name the code does not use, which Go refuses.
func (s *goSource) removeUnusedImports() {
	for _, spec := range s.unusedImports() {
		s.remove(spec.Doc, s.importNode(spec))
	}
}

// unusedImports are the imports whose name the code does not use. A path that gives no name, such as go-sqlite, stays.
func (s *goSource) unusedImports() []*ast.ImportSpec {
	used := s.usedPackages()

	return slices.DeleteFunc(slices.Clone(s.file.Imports), func(spec *ast.ImportSpec) bool {
		name := importName(spec)

		return used[name] || !token.IsIdentifier(name)
	})
}

// usedPackages are the names before a dot in the code: orbel in orbel.Router. A blank import is used by itself.
func (s *goSource) usedPackages() map[string]bool {
	used := map[string]bool{"_": true}

	ast.Inspect(s.file, func(node ast.Node) bool {
		used[qualifier(node)] = true

		return true
	})

	return used
}

// qualifier is the name before the dot of a selector, empty for any other node.
func qualifier(node ast.Node) string {
	selector, _ := node.(*ast.SelectorExpr)
	if selector == nil {
		return ""
	}

	if name, ok := selector.X.(*ast.Ident); ok {
		return name.Name
	}

	return ""
}

// importName is the name that the code gives to the import: its own, or the last element of its path.
func importName(spec *ast.ImportSpec) string {
	if spec.Name != nil {
		return spec.Name.Name
	}

	return path.Base(majorVersion.ReplaceAllString(strings.Trim(spec.Path.Value, "`\""), ""))
}

// importNode is the node to remove with the import: its declaration when it stands alone, without parentheses.
func (s *goSource) importNode(spec *ast.ImportSpec) ast.Node {
	alone := findDecl(s.file.Decls, func(decl *ast.GenDecl) bool {
		return !decl.Lparen.IsValid() && decl.Specs[0] == ast.Spec(spec)
	})

	if alone == nil {
		return spec
	}

	return alone
}

// renameAll renames every identifier name of the file.
func (s *goSource) renameAll(name, next string) {
	ast.Inspect(s.file, func(node ast.Node) bool { return s.rename(node, name, next) })
}

// rename renames the node when it is the identifier name; ast.Inspect goes on in every case.
func (s *goSource) rename(node ast.Node, name, next string) bool {
	if identifier, ok := node.(*ast.Ident); ok && identifier.Name == name {
		s.replace(identifier, next)
	}

	return true
}

// renameDoc moves the version of the documentation from last to the next: V1, v1, /v1, version 1 and v1Routes.
func (s *goSource) renameDoc(doc *ast.CommentGroup, last int) {
	if doc == nil {
		return
	}

	words := regexp.MustCompile(fmt.Sprintf(`(\bV|\bv|\bversion |/v)%d\b(\.\d)?|\b%s\b`, last, domainList(last)))
	rename := func(word string) string { return renamedWord(word, last) }

	for _, comment := range doc.List {
		s.replace(comment, words.ReplaceAllStringFunc(comment.Text, rename))
	}
}

// renamedWord is the word with the next version, or as it is when it names a release, V1.2 or version 1.4.
func renamedWord(word string, last int) string {
	if strings.Contains(word, ".") {
		return word
	}

	return strings.Replace(word, strconv.Itoa(last), strconv.Itoa(last+1), 1)
}
