// Package source discovers and parses Go source files for metric analysis.
package source

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Options controls source-file discovery.
type Options struct {
	IncludeTests bool
}

// File is one parsed Go source file and its source-line metadata.
type File struct {
	AST       *ast.File
	FileSet   *token.FileSet
	SLOCLines map[int]struct{}
	Path      string
	Source    []byte
}

// Scan discovers and parses Go source files under paths.
func Scan(paths []string, options Options) ([]File, error) {
	state := scanState{
		files:   nil,
		options: options,
		seen:    make(map[string]struct{}),
	}

	for _, root := range paths {
		err := filepath.WalkDir(root, state.walk(root))
		if err != nil {
			return nil, fmt.Errorf("scan %q: %w", root, err)
		}
	}

	slices.SortFunc(state.files, func(left File, right File) int {
		return strings.Compare(left.Path, right.Path)
	})

	return state.files, nil
}

// Parse parses one source file and calculates its SLOC line set.
func Parse(path string, contents []byte) (File, error) {
	fileSet := token.NewFileSet()

	parsed, err := parser.ParseFile(fileSet, path, contents, parser.ParseComments)
	if err != nil {
		return File{}, fmt.Errorf("parse %q: %w", path, err)
	}

	return FromAST(fileSet, parsed, path, contents), nil
}

// FromAST constructs source metadata for an already parsed file.
func FromAST(fileSet *token.FileSet, parsed *ast.File, path string, contents []byte) File {
	return File{
		AST:       parsed,
		FileSet:   fileSet,
		Path:      path,
		Source:    contents,
		SLOCLines: sourceLines(fileSet, parsed, contents),
	}
}

// Lines returns SLOC line numbers covered by node.
func (file File) Lines(node ast.Node) []int {
	start := file.FileSet.Position(node.Pos()).Line
	end := file.FileSet.Position(node.End()).Line
	lines := make([]int, 0, end-start+1)

	for line := start; line <= end; line++ {
		if _, ok := file.SLOCLines[line]; ok {
			lines = append(lines, line)
		}
	}

	return lines
}

type scanState struct {
	seen    map[string]struct{}
	files   []File
	options Options
}

func (state *scanState) walk(root string) fs.WalkDirFunc {
	return func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() {
			return skipDirectory(root, path, entry)
		}

		if !state.isSource(path) {
			return nil
		}

		return state.scanFile(path)
	}
}

func (state *scanState) isSource(path string) bool {
	if !strings.HasSuffix(path, ".go") {
		return false
	}

	return state.options.IncludeTests || !strings.HasSuffix(path, "_test.go")
}

func (state *scanState) scanFile(path string) error {
	canonical, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve source path %q: %w", path, err)
	}

	if _, ok := state.seen[canonical]; ok {
		return nil
	}

	state.seen[canonical] = struct{}{}

	// The path comes directly from the caller-selected WalkDir root.
	contents, readErr := os.ReadFile(path) //nolint:gosec // scanning caller-selected source paths is the tool's purpose
	if readErr != nil {
		return fmt.Errorf("read source %q: %w", path, readErr)
	}

	file, err := Parse(path, contents)
	if err != nil {
		return err
	}

	state.files = append(state.files, file)

	return nil
}

func skipDirectory(root, path string, entry fs.DirEntry) error {
	if path == root {
		return nil
	}

	name := entry.Name()
	if name == "vendor" || name == "testdata" || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
		return filepath.SkipDir
	}

	return nil
}

func sourceLines(fileSet *token.FileSet, parsed *ast.File, contents []byte) map[int]struct{} {
	code := bytes.Clone(contents)

	tokenFile := fileSet.File(parsed.Pos())
	if tokenFile == nil {
		return make(map[int]struct{})
	}

	for _, group := range parsed.Comments {
		start := tokenFile.Offset(group.Pos())
		end := tokenFile.Offset(group.End())

		for index := start; index < end && index < len(code); index++ {
			if code[index] != '\n' && code[index] != '\r' {
				code[index] = ' '
			}
		}
	}

	lines := make(map[int]struct{})

	for index, line := range bytes.Split(code, []byte{'\n'}) {
		if len(bytes.TrimSpace(line)) > 0 {
			lines[index+1] = struct{}{}
		}
	}

	return lines
}
