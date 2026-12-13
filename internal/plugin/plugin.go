// Package plugin exposes slop metrics as Go analysis analyzers.
package plugin

import (
	"fmt"
	"reflect"
	"strings"

	"golang.org/x/tools/go/analysis"

	"github.com/swills/go-slop-metrics/internal/erosion"
	"github.com/swills/go-slop-metrics/internal/source"
	"github.com/swills/go-slop-metrics/internal/verbosity"
)

// Config controls analyzer findings.
type Config struct {
	ComplexityThreshold   int
	CloneMinLines         int
	MassThreshold         float64
	ErosionIncludeTests   bool
	VerbosityIncludeTests bool
}

// DefaultConfig returns the default analyzer configuration.
func DefaultConfig() Config {
	return Config{
		ErosionIncludeTests:   false,
		VerbosityIncludeTests: false,
		ComplexityThreshold:   erosion.DefaultComplexityThreshold,
		CloneMinLines:         verbosity.DefaultCloneMinLines,
		MassThreshold:         0,
	}
}

// NewAnalyzers constructs the erosion and verbosity analyzers.
func NewAnalyzers(cfg Config) []*analysis.Analyzer {
	return []*analysis.Analyzer{
		newAnalyzer(
			"erosion",
			"report functions whose complexity contributes to code erosion",
			runErosionAnalyzer(cfg),
		),
		newAnalyzer(
			"verbosity",
			"report duplicated and unnecessarily verbose Go source",
			runVerbosityAnalyzer(cfg),
		),
	}
}

//nolint:find-any // analysis.Analyzer requires an any result in its Run contract
func newAnalyzer(name, doc string, run func(*analysis.Pass) (any, error)) *analysis.Analyzer {
	//nolint:exhaustruct_v5 // These analyzers use no flags, prerequisites or facts.
	return &analysis.Analyzer{
		Name:       name,
		Doc:        doc,
		Run:        run,
		ResultType: reflect.TypeOf(struct{}{}),
	}
}

//nolint:find-any // analysis.Analyzer requires an any result in its Run contract
func runErosionAnalyzer(cfg Config) func(*analysis.Pass) (any, error) {
	return func(pass *analysis.Pass) (any, error) {
		for _, file := range pass.Files {
			path := pass.Fset.Position(file.Pos()).Filename
			if !cfg.ErosionIncludeTests && strings.HasSuffix(path, "_test.go") {
				continue
			}

			contents, err := pass.ReadFile(path)
			if err != nil {
				return nil, fmt.Errorf("read source %q: %w", path, err)
			}

			reportErosion(pass, cfg, erosion.AnalyzeFile(pass.Fset, file, contents))
		}

		return struct{}{}, nil
	}
}

func reportErosion(pass *analysis.Pass, cfg Config, functions []erosion.Function) {
	for _, function := range functions {
		if function.Complexity <= cfg.ComplexityThreshold || function.Mass < cfg.MassThreshold {
			continue
		}

		pass.Reportf(
			function.Position,
			"%s has cyclomatic complexity %d (> %d), SLOC %d, and erosion mass %.4f",
			function.Name,
			function.Complexity,
			cfg.ComplexityThreshold,
			function.SLOC,
			function.Mass,
		)
	}
}

//nolint:find-any // analysis.Analyzer requires an any result in its Run contract
func runVerbosityAnalyzer(cfg Config) func(*analysis.Pass) (any, error) {
	return func(pass *analysis.Pass) (any, error) {
		files := make([]source.File, 0, len(pass.Files))
		for _, parsed := range pass.Files {
			path := pass.Fset.Position(parsed.Pos()).Filename
			if !cfg.VerbosityIncludeTests && strings.HasSuffix(path, "_test.go") {
				continue
			}

			contents, err := pass.ReadFile(path)
			if err != nil {
				return nil, fmt.Errorf("read source %q: %w", path, err)
			}

			files = append(files, source.FromAST(pass.Fset, parsed, path, contents))
		}

		report := verbosity.Analyze(files, verbosity.Config{CloneMinLines: cfg.CloneMinLines})
		for _, finding := range report.Findings {
			pass.Reportf(finding.Position, "%s: %s", finding.Rule, finding.Message)
		}

		return struct{}{}, nil
	}
}
