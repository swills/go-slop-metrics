package source

import (
	"errors"
	"go/ast"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParseCalculatesSLOC(t *testing.T) {
	t.Parallel()

	file, err := Parse("sample.go", []byte(`package sample

// comment
func measured() { // trailing comment
	/* block
	comment */
	println("value")
}
`))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if len(file.SLOCLines) != 4 {
		t.Errorf("SLOC = %d, want 4", len(file.SLOCLines))
	}
}

func TestParseRejectsInvalidSource(t *testing.T) {
	t.Parallel()

	_, err := Parse("invalid.go", []byte("not Go source"))
	if err == nil {
		t.Fatal("Parse() error = nil, want a syntax error")
	}
}

func TestFileLinesReturnsSLOCWithinNode(t *testing.T) {
	t.Parallel()

	file, err := Parse("sample.go", []byte(`package sample

func measured() {
	// comment
	println("value")
}
`))
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	function, ok := file.AST.Decls[0].(*ast.FuncDecl)
	if !ok {
		t.Fatalf("declaration type = %T, want *ast.FuncDecl", file.AST.Decls[0])
	}

	if got, want := file.Lines(function), []int{3, 5, 6}; !slices.Equal(got, want) {
		t.Errorf("Lines() = %v, want %v", got, want)
	}
}

func TestWalkPropagatesEntryError(t *testing.T) {
	t.Parallel()

	state := scanState{}

	err := state.walk(".")("unreadable", nil, fs.ErrPermission)
	if !errors.Is(err, fs.ErrPermission) {
		t.Errorf("walk() error = %v, want %v", err, fs.ErrPermission)
	}
}

func TestScanExcludesTestsAndVendor(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	mainPath := filepath.Join(root, "main.go")
	writeFile(t, mainPath, "package sample\n")
	writeFile(t, filepath.Join(root, "main_test.go"), "package sample\n")
	writeFile(t, filepath.Join(root, "notes.txt"), "not source\n")
	writeFile(t, filepath.Join(root, "nested", "extra.go"), "package nested\n")
	writeFile(t, filepath.Join(root, "vendor", "dependency.go"), "package dependency\n")
	writeFile(t, filepath.Join(root, "testdata", "fixture.go"), "package fixture\n")
	writeFile(t, filepath.Join(root, ".hidden", "hidden.go"), "package hidden\n")
	writeFile(t, filepath.Join(root, "_ignored", "ignored.go"), "package ignored\n")

	files, err := Scan([]string{root}, Options{})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}

	if len(files) != 2 {
		t.Errorf("len(files) = %d, want 2", len(files))
	}

	files, err = Scan([]string{root, mainPath}, Options{IncludeTests: true})
	if err != nil {
		t.Fatalf("Scan(include tests) error = %v", err)
	}

	if len(files) != 3 {
		t.Fatalf("len(files) = %d, want 3", len(files))
	}

	gotPaths := []string{filepath.Base(files[0].Path), filepath.Base(files[1].Path), filepath.Base(files[2].Path)}

	wantPaths := []string{"main.go", "main_test.go", "extra.go"}
	if !slices.Equal(gotPaths, wantPaths) {
		t.Errorf("paths = %v, want %v", gotPaths, wantPaths)
	}
}

func TestScanRejectsInvalidSource(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "invalid.go")
	writeFile(t, path, "not Go source")

	_, err := Scan([]string{path}, Options{})
	if err == nil {
		t.Fatal("Scan() error = nil, want a syntax error")
	}
}

func writeFile(t *testing.T, path string, contents string) {
	t.Helper()

	err := os.MkdirAll(filepath.Dir(path), 0o750)
	if err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	err = os.WriteFile(path, []byte(contents), 0o600)
	if err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
}
