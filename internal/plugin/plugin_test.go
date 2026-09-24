package plugin

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"testing"

	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

var errRead = errors.New("read failed")

func TestErosionAnalyzer(t *testing.T) {
	t.Parallel()

	analyzer := NewAnalyzers(Config{ComplexityThreshold: 1, CloneMinLines: 5})[0]
	analysistest.Run(t, analysistest.TestData(), analyzer, "erosiontest", "erosiontestdefault")
}

func TestErosionAnalyzerIncludesTestsWhenConfigured(t *testing.T) {
	t.Parallel()

	cfg := Config{ComplexityThreshold: 1, CloneMinLines: 5, ErosionIncludeTests: true}
	analyzer := NewAnalyzers(cfg)[0]
	analysistest.Run(t, analysistest.TestData(), analyzer, "erosiontestincluded")
}

func TestVerbosityAnalyzer(t *testing.T) {
	t.Parallel()

	analyzer := NewAnalyzers(Config{ComplexityThreshold: 10, CloneMinLines: 5})[1]
	analysistest.Run(t, analysistest.TestData(), analyzer, "verbositytest", "verbositytestdefault")
}

func TestVerbosityAnalyzerIncludesTestsWhenConfigured(t *testing.T) {
	t.Parallel()

	cfg := Config{ComplexityThreshold: 10, CloneMinLines: 5, VerbosityIncludeTests: true}
	analyzer := NewAnalyzers(cfg)[1]
	analysistest.Run(t, analysistest.TestData(), analyzer, "verbositytestincluded")
}

func TestAnalyzersReportReadFailures(t *testing.T) {
	t.Parallel()

	fileSet := token.NewFileSet()

	parsed, err := parser.ParseFile(fileSet, "sample.go", "package sample", 0)
	if err != nil {
		t.Fatalf("parser.ParseFile() error = %v", err)
	}

	runs := map[string]func(*analysis.Pass) (any, error){
		"erosion":   runErosionAnalyzer(DefaultConfig()),
		"verbosity": runVerbosityAnalyzer(DefaultConfig()),
	}

	for name, run := range runs {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			pass := &analysis.Pass{
				Fset:  fileSet,
				Files: []*ast.File{parsed},
				ReadFile: func(string) ([]byte, error) {
					return nil, errRead
				},
			}

			_, runErr := run(pass)
			if !errors.Is(runErr, errRead) {
				t.Errorf("analyzer error = %v, want %v", runErr, errRead)
			}
		})
	}
}

func TestDefaultConfig(t *testing.T) {
	t.Parallel()

	cfg := DefaultConfig()
	if cfg.ComplexityThreshold != 10 {
		t.Errorf("ComplexityThreshold = %d, want 10", cfg.ComplexityThreshold)
	}

	if cfg.CloneMinLines != 5 {
		t.Errorf("CloneMinLines = %d, want 5", cfg.CloneMinLines)
	}

	if cfg.MassThreshold != 0 {
		t.Errorf("MassThreshold = %f, want 0", cfg.MassThreshold)
	}

	if cfg.ErosionIncludeTests {
		t.Error("ErosionIncludeTests = true, want false")
	}

	if cfg.VerbosityIncludeTests {
		t.Error("VerbosityIncludeTests = true, want false")
	}
}
