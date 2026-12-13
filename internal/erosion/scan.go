package erosion

import (
	"fmt"
	"slices"
	"strings"

	"github.com/swills/go-slop-metrics/internal/source"
)

// ScanOptions controls source-file discovery.
type ScanOptions struct {
	IncludeTests bool
}

// Scan measures Go source files under the supplied paths.
func Scan(paths []string, options ScanOptions) ([]Function, error) {
	files, err := source.Scan(paths, source.Options{IncludeTests: options.IncludeTests})
	if err != nil {
		return nil, fmt.Errorf("discover source files: %w", err)
	}

	return AnalyzeFiles(files), nil
}

// AnalyzeFiles measures functions in parsed source files.
func AnalyzeFiles(files []source.File) []Function {
	const estimatedFunctionsPerFile = 4

	functions := make([]Function, 0, len(files)*estimatedFunctionsPerFile)
	for _, file := range files {
		functions = append(functions, AnalyzeFile(file.FileSet, file.AST, file.Source)...)
	}

	slices.SortFunc(functions, func(left Function, right Function) int {
		if order := strings.Compare(left.Path, right.Path); order != 0 {
			return order
		}

		return left.Line - right.Line
	})

	return functions
}
