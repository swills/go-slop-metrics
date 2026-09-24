package erosion

import (
	"math"
	"strings"
	"testing"
)

func TestAnalyzeSource(t *testing.T) {
	t.Parallel()

	source := []byte(`package sample

// worker comment
func worker(value int) int {
	if value > 0 && value < 10 {
		for value > 0 {
			switch value {
			case 1:
				value--
			default:
				return value
			}
		}
	}
	return value
}

type service struct{}
func (*service) run() {}
`)

	functions, err := AnalyzeSource("sample.go", source)
	if err != nil {
		t.Fatalf("AnalyzeSource() error = %v", err)
	}

	if len(functions) != 2 {
		t.Fatalf("len(functions) = %d, want 2", len(functions))
	}

	worker := functions[0]
	if worker.Name != "worker" {
		t.Errorf("worker.Name = %q, want worker", worker.Name)
	}

	if worker.Complexity != 5 {
		t.Errorf("worker.Complexity = %d, want 5", worker.Complexity)
	}

	if worker.SLOC != 13 {
		t.Errorf("worker.SLOC = %d, want 13", worker.SLOC)
	}

	method := functions[1]
	if method.Name != "(*service).run" {
		t.Errorf("method.Name = %q, want (*service).run", method.Name)
	}
}

func TestAnalyzeSourceMeasuresFunctionLiteralsSeparately(t *testing.T) {
	t.Parallel()

	functions, err := AnalyzeSource("sample.go", []byte(`package sample
func outer() {
callback := func(value bool) {
	if value {}
}
_ = callback
}
`))
	if err != nil {
		t.Fatalf("AnalyzeSource() error = %v", err)
	}

	if len(functions) != 2 {
		t.Fatalf("len(functions) = %d, want 2", len(functions))
	}

	outer := functions[0]
	if outer.Name != "outer" || outer.Complexity != 1 {
		t.Errorf("outer = %#v, want name outer and complexity 1", outer)
	}

	literal := functions[1]
	if !strings.HasPrefix(literal.Name, "func literal@3:") {
		t.Errorf("literal.Name = %q, want location-based name", literal.Name)
	}

	if literal.Line != 3 || literal.Complexity != 2 {
		t.Errorf("literal line, complexity = %d, %d, want 3, 2", literal.Line, literal.Complexity)
	}
}

func TestAnalyzeSourceRejectsInvalidSource(t *testing.T) {
	t.Parallel()

	_, err := AnalyzeSource("invalid.go", []byte("not Go source"))
	if err == nil {
		t.Fatal("AnalyzeSource() error = nil, want a syntax error")
	}
}

func TestComplexityCountsNonDefaultSelectClauses(t *testing.T) {
	t.Parallel()

	functions, err := AnalyzeSource("sample.go", []byte(`package sample
func choose(channel chan int) {
	select {
	case <-channel:
	case channel <- 1:
	default:
	}
}
`))
	if err != nil {
		t.Fatalf("AnalyzeSource() error = %v", err)
	}

	if got := functions[0].Complexity; got != 3 {
		t.Errorf("Complexity = %d, want 3", got)
	}
}

func TestSummarize(t *testing.T) {
	t.Parallel()

	functions := []Function{
		{Name: "small", Complexity: 2, SLOC: 9, Mass: 6},
		{Name: "large", Complexity: 12, SLOC: 25, Mass: 60},
	}

	report := Summarize(functions, 10)

	if report.FunctionCount != 2 {
		t.Errorf("report.FunctionCount = %d, want 2", report.FunctionCount)
	}

	if report.HighComplexityCount != 1 {
		t.Errorf("report.HighComplexityCount = %d, want 1", report.HighComplexityCount)
	}

	if report.TotalMass != 66 {
		t.Errorf("report.TotalMass = %f, want 66", report.TotalMass)
	}

	if math.Abs(report.Erosion-60.0/66.0) > 1e-12 {
		t.Errorf("report.Erosion = %f, want %f", report.Erosion, 60.0/66.0)
	}
}

func TestComplexityIgnoresDefaultClauses(t *testing.T) {
	t.Parallel()

	source := []byte(`package sample
func choose(value int) {
	switch value {
	default:
	}
	select {
	default:
	}
}
`)

	functions, err := AnalyzeSource("sample.go", source)
	if err != nil {
		t.Fatalf("AnalyzeSource() error = %v", err)
	}

	if functions[0].Complexity != 1 {
		t.Errorf("Complexity = %d, want 1", functions[0].Complexity)
	}
}
