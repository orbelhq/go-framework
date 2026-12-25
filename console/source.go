package console

import (
	"cmp"
	"go/ast"
	"go/parser"
	"go/token"
	"slices"
	"strconv"
	"strings"
)

// goSource is a Go file of the project, parsed so that each change lands at a node of its syntax tree, never at a match
// of its text. The changes are spliced at the offsets of the nodes, which keeps every comment where it was, then the
// code is formatted.
type goSource struct {
	name  string
	code  []byte
	files *token.FileSet
	file  *ast.File
	edits []edit
}

// edit replaces the bytes from start to end with text.
type edit struct {
	start, end int
	text       string
}

func parseGo(name string, code []byte) (*goSource, error) {
	files := token.NewFileSet()

	file, err := parser.ParseFile(files, name, code, parser.ParseComments)
	if err != nil {
		return nil, err
	}

	return &goSource{name: name, code: code, files: files, file: file}, nil
}

func (s *goSource) offset(pos token.Pos) int {
	return s.files.Position(pos).Offset
}

// insert adds the text at the position.
func (s *goSource) insert(pos token.Pos, text string) {
	at := s.offset(pos)
	s.edits = append(s.edits, edit{start: at, end: at, text: text})
}

// replace replaces the code of the node with the text.
func (s *goSource) replace(node ast.Node, text string) {
	s.edits = append(s.edits, edit{start: s.offset(node.Pos()), end: s.offset(node.End()), text: text})
}

// change is the file with its edits, formatted.
func (s *goSource) change() (change, error) {
	code := slices.Clone(s.code)
	edits := slices.SortedStableFunc(slices.Values(s.edits), func(a, b edit) int { return cmp.Compare(b.start, a.start) })

	for _, edit := range edits {
		code = slices.Concat(code[:edit.start], []byte(edit.text), code[edit.end:])
	}

	return change{file: s.name, code: code}.formatted()
}

// importPackage imports the package at the path of the module: after the last import of the module, or in a group of
// its own at the end of the import ( ... ), or in an import of its own after the package clause. A file that imports it
// already stays as it is.
func (s *goSource) importPackage(module, path string) {
	spec := strconv.Quote(module + "/" + path)
	block := s.importBlock()

	switch {
	case s.imports(spec):
	case block == nil:
		s.insert(s.file.Name.End(), "\n\nimport "+spec)
	default:
		s.addToBlock(block, module, spec)
	}
}

// addToBlock adds an import of the module to import ( ... ).
func (s *goSource) addToBlock(block *ast.GenDecl, module, spec string) {
	own := slices.DeleteFunc(slices.Clone(block.Specs), func(spec ast.Spec) bool { return !isImportOf(spec, module) })
	if len(own) == 0 {
		s.insert(block.Rparen, "\n"+spec+"\n")

		return
	}

	s.insert(own[len(own)-1].End(), "\n"+spec)
}

// isImportOf tells whether the spec imports a package of the module.
func isImportOf(spec ast.Spec, module string) bool {
	imported, ok := spec.(*ast.ImportSpec)

	return ok && strings.HasPrefix(imported.Path.Value, `"`+module+"/")
}

// importStandard imports a package of the standard library, unless the file does: first in the import ( ... ), or in an
// import of its own after the package clause.
func (s *goSource) importStandard(path string) {
	spec := strconv.Quote(path)
	block := s.importBlock()

	switch {
	case s.imports(spec):
	case block == nil:
		s.insert(s.file.Name.End(), "\n\nimport "+spec)
	default:
		s.insert(block.Lparen+1, "\n"+spec+"\n")
	}
}

// imports tells whether the file imports the package of this quoted path.
func (s *goSource) imports(spec string) bool {
	return slices.ContainsFunc(s.file.Imports, func(known *ast.ImportSpec) bool { return known.Path.Value == spec })
}

// function is the declaration of a function of the file, with a body, or nil.
func (s *goSource) function(name string) *ast.FuncDecl {
	for _, decl := range s.file.Decls {
		if found, ok := decl.(*ast.FuncDecl); ok && found.Name.Name == name && found.Body != nil {
			return found
		}
	}

	return nil
}

// importBlock is the first import ( ... ) of the file, or nil.
func (s *goSource) importBlock() *ast.GenDecl {
	for _, decl := range s.file.Decls {
		if block, ok := decl.(*ast.GenDecl); ok && block.Tok == token.IMPORT && block.Lparen.IsValid() {
			return block
		}
	}

	return nil
}
