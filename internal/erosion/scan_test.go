package erosion

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestScanExcludesTestsAndVendorByDefault(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeSource(t, filepath.Join(root, "main.go"), "package sample\nfunc production() {}\n")
	writeSource(t, filepath.Join(root, "main_test.go"), "package sample\nfunc testFunction() {}\n")
	writeSource(t, filepath.Join(root, "vendor", "dependency.go"), "package dependency\nfunc vendored() {}\n")

	functions, err := Scan([]string{root}, ScanOptions{})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}

	if len(functions) != 1 || functions[0].Name != "production" {
		t.Fatalf("Scan() functions = %#v, want production only", functions)
	}

	functions, err = Scan([]string{root}, ScanOptions{IncludeTests: true})
	if err != nil {
		t.Fatalf("Scan(include tests) error = %v", err)
	}

	if len(functions) != 2 {
		t.Fatalf("Scan(include tests) function count = %d, want 2", len(functions))
	}
}

func TestScanOrdersFunctionsByPathAndLine(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	writeSource(t, filepath.Join(root, "z.go"), `package sample
func second() {}
func third() {}
`)
	writeSource(t, filepath.Join(root, "a.go"), "package sample\nfunc first() {}\n")

	functions, err := Scan([]string{root}, ScanOptions{})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}

	names := make([]string, 0, len(functions))
	for _, function := range functions {
		names = append(names, function.Name)
	}

	if want := []string{"first", "second", "third"}; !slices.Equal(names, want) {
		t.Errorf("Scan() function names = %v, want %v", names, want)
	}
}

func TestScanRejectsInvalidSource(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "invalid.go")
	writeSource(t, path, "not Go source")

	_, err := Scan([]string{path}, ScanOptions{})
	if err == nil {
		t.Fatal("Scan() error = nil, want a syntax error")
	}
}

func TestScanDeduplicatesInputFiles(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	path := filepath.Join(root, "sample.go")
	writeSource(t, path, "package sample\nfunc measured() {}\n")

	functions, err := Scan([]string{root, path}, ScanOptions{})
	if err != nil {
		t.Fatalf("Scan() error = %v", err)
	}

	if len(functions) != 1 {
		t.Errorf("Scan() function count = %d, want 1", len(functions))
	}
}

func writeSource(t *testing.T, path string, source string) {
	t.Helper()

	err := os.MkdirAll(filepath.Dir(path), 0o750)
	if err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}

	err = os.WriteFile(path, []byte(source), 0o600)
	if err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}
}
