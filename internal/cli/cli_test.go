package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/swills/go-slop-metrics/internal/erosion"
	"github.com/swills/go-slop-metrics/internal/verbosity"
)

var errWrite = errors.New("write failed")

func TestRunWritesTextReport(t *testing.T) {
	t.Parallel()

	path := writeSource(t, `package sample
func branch(value bool) {
	if value {}
}
`)

	var output bytes.Buffer

	err := Run([]string{"--complexity-threshold=1", "--show-functions", path}, &output)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	got := output.String()
	for _, want := range []string{
		"Verbosity:",
		"Erosion:",
		"1.0000",
		"High-complexity functions:",
		"branch: CC=2",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Run() output does not contain %q:\n%s", want, got)
		}
	}
}

func TestRunWritesFindings(t *testing.T) {
	t.Parallel()

	path := writeSource(t, `package sample
func verbose(value bool) bool {
	if value == true {
		return true
	} else {
		return false
	}
}
`)

	var output bytes.Buffer

	err := Run([]string{"--show-findings", path}, &output)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	got := output.String()
	for _, want := range []string{"Verbosity findings:", "boolean-comparison", "boolean-return"} {
		if !strings.Contains(got, want) {
			t.Errorf("Run() output does not contain %q:\n%s", want, got)
		}
	}
}

func TestWriteHelpersHandleEmptyResults(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	err := writeFindings(&output, nil)
	if err != nil {
		t.Fatalf("writeFindings() error = %v", err)
	}

	err = writeFunctions(&output, erosion.Report{})
	if err != nil {
		t.Fatalf("writeFunctions() error = %v", err)
	}

	if output.Len() != 0 {
		t.Errorf("helper output = %q, want empty", output.String())
	}
}

func TestCompareFunctionMass(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		want        int
		left, right float64
	}{
		{name: "lower", left: 1, right: 2, want: 1},
		{name: "higher", left: 2, right: 1, want: -1},
		{name: "equal", left: 1, right: 1, want: 0},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			left := erosion.Function{Mass: test.left}

			right := erosion.Function{Mass: test.right}
			if got := compareFunctionMass(left, right); got != test.want {
				t.Errorf("compareFunctionMass() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestWriteFunctionsSortsByMassAndFiltersThreshold(t *testing.T) {
	t.Parallel()

	result := erosion.Report{
		ComplexityThreshold: 1,
		HighComplexityCount: 4,
		Functions: []erosion.Function{
			{Name: "small", Complexity: 2, Mass: 1},
			{Name: "equal-first", Complexity: 2, Mass: 2},
			{Name: "largest", Complexity: 3, Mass: 3},
			{Name: "equal-second", Complexity: 2, Mass: 2},
			{Name: "excluded", Complexity: 1, Mass: 10},
		},
	}

	var output bytes.Buffer

	err := writeFunctions(&output, result)
	if err != nil {
		t.Fatalf("writeFunctions() error = %v", err)
	}

	got := output.String()
	if strings.Contains(got, "excluded") {
		t.Errorf("writeFunctions() output contains below-threshold function:\n%s", got)
	}

	largest := strings.Index(got, "largest")
	equal := strings.Index(got, "equal-first")

	small := strings.Index(got, "small")
	if largest == -1 || equal == -1 || small == -1 || largest >= equal || equal >= small {
		t.Errorf("writeFunctions() output is not ordered by descending mass:\n%s", got)
	}
}

func TestWriteHelpersReportOutputFailures(t *testing.T) {
	t.Parallel()

	finding := verbosity.Finding{Path: "sample.go", Rule: "rule", Message: "message"}
	functionReport := erosion.Report{
		ComplexityThreshold: 1,
		HighComplexityCount: 1,
		Functions:           []erosion.Function{{Name: "measured", Complexity: 2}},
	}

	t.Run("findings heading", func(t *testing.T) {
		t.Parallel()

		err := writeFindings(&failAfterWriter{}, []verbosity.Finding{finding})
		if err == nil || !strings.Contains(err.Error(), "write findings heading") {
			t.Errorf("writeFindings() error = %v, want heading error", err)
		}
	})

	t.Run("finding", func(t *testing.T) {
		t.Parallel()

		err := writeFindings(&failAfterWriter{remaining: 1}, []verbosity.Finding{finding})
		if err == nil || !strings.Contains(err.Error(), "write verbosity finding") {
			t.Errorf("writeFindings() error = %v, want finding error", err)
		}
	})

	t.Run("functions heading", func(t *testing.T) {
		t.Parallel()

		err := writeFunctions(&failAfterWriter{}, functionReport)
		if err == nil || !strings.Contains(err.Error(), "write function heading") {
			t.Errorf("writeFunctions() error = %v, want heading error", err)
		}
	})

	t.Run("function", func(t *testing.T) {
		t.Parallel()

		err := writeFunctions(&failAfterWriter{remaining: 1}, functionReport)
		if err == nil || !strings.Contains(err.Error(), "write function measurement") {
			t.Errorf("writeFunctions() error = %v, want function error", err)
		}
	})
}

func TestWriteTextPropagatesSectionFailures(t *testing.T) {
	t.Parallel()

	result := report{
		Verbosity: verbosity.Report{
			Findings: []verbosity.Finding{{Path: "sample.go", Rule: "rule", Message: "message"}},
		},
	}

	t.Run("findings", func(t *testing.T) {
		t.Parallel()

		err := writeText(
			&rejectingWriter{fragment: "Verbosity findings:"},
			&result,
			config{showFindings: true},
		)
		if err == nil || !strings.Contains(err.Error(), "write findings heading") {
			t.Errorf("writeText() error = %v, want findings error", err)
		}
	})

	t.Run("separator", func(t *testing.T) {
		t.Parallel()

		err := writeText(&rejectingWriter{fragment: "\n", exact: true}, &result, config{})
		if err == nil || !strings.Contains(err.Error(), "separate metric summaries") {
			t.Errorf("writeText() error = %v, want separator error", err)
		}
	})

	t.Run("erosion summary", func(t *testing.T) {
		t.Parallel()

		err := writeText(&rejectingWriter{fragment: "Erosion:"}, &result, config{})
		if err == nil || !strings.Contains(err.Error(), "write metric summary") {
			t.Errorf("writeText() error = %v, want erosion summary error", err)
		}
	})
}

func TestRunWritesJSONReport(t *testing.T) {
	t.Parallel()

	path := writeSource(t, "package sample\nfunc measured() {}\n")

	var output bytes.Buffer

	err := Run([]string{"--format=json", path}, &output)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	var result report

	err = json.Unmarshal(output.Bytes(), &result)
	if err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}

	if result.Erosion.FunctionCount != 1 {
		t.Errorf("result.Erosion.FunctionCount = %d, want 1", result.Erosion.FunctionCount)
	}

	if result.Verbosity.TotalLOC == 0 {
		t.Error("result.Verbosity.TotalLOC = 0, want source lines")
	}
}

func TestRunReportsOutputFailure(t *testing.T) {
	t.Parallel()

	path := writeSource(t, "package sample\n")
	tests := []struct {
		name      string
		want      string
		arguments []string
	}{
		{name: "text", arguments: []string{path}, want: "write metric summary"},
		{name: "JSON", arguments: []string{"--format=json", path}, want: "encode report"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			err := Run(test.arguments, errorWriter{})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("Run() error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestRunWritesHelp(t *testing.T) {
	t.Parallel()

	var output bytes.Buffer

	err := Run([]string{"--help"}, &output)
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	got := output.String()
	for _, want := range []string{"Usage of go-slop-metrics:", "-format string", "-include-tests"} {
		if !strings.Contains(got, want) {
			t.Errorf("Run() output does not contain %q:\n%s", want, got)
		}
	}
}

func TestRunRejectsUnsupportedFormat(t *testing.T) {
	t.Parallel()

	err := Run([]string{"--format=xml"}, &bytes.Buffer{})
	if !errors.Is(err, ErrUnsupportedFormat) {
		t.Errorf("Run() error = %v, want %v", err, ErrUnsupportedFormat)
	}
}

func TestRunRejectsNegativeThreshold(t *testing.T) {
	t.Parallel()

	err := Run([]string{"--complexity-threshold=-1"}, &bytes.Buffer{})
	if !errors.Is(err, ErrNegativeThreshold) {
		t.Errorf("Run() error = %v, want %v", err, ErrNegativeThreshold)
	}
}

func TestRunRejectsInvalidCloneMinimum(t *testing.T) {
	t.Parallel()

	err := Run([]string{"--clone-min-lines=0"}, &bytes.Buffer{})
	if !errors.Is(err, ErrInvalidCloneMinimum) {
		t.Errorf("Run() error = %v, want %v", err, ErrInvalidCloneMinimum)
	}
}

func TestRunRejectsInvalidFlag(t *testing.T) {
	t.Parallel()

	err := Run([]string{"--unknown"}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "parse arguments") {
		t.Errorf("Run() error = %v, want argument parsing error", err)
	}
}

func TestRunRejectsMissingPath(t *testing.T) {
	t.Parallel()

	err := Run([]string{filepath.Join(t.TempDir(), "missing")}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "scan source") {
		t.Errorf("Run() error = %v, want source scanning error", err)
	}
}

type errorWriter struct{}

func (errorWriter) Write([]byte) (int, error) {
	return 0, errWrite
}

type rejectingWriter struct {
	fragment string
	exact    bool
}

func (writer *rejectingWriter) Write(contents []byte) (int, error) {
	matched := strings.Contains(string(contents), writer.fragment)
	if writer.exact {
		matched = string(contents) == writer.fragment
	}

	if matched {
		return 0, errWrite
	}

	return len(contents), nil
}

type failAfterWriter struct {
	remaining int
}

func (writer *failAfterWriter) Write(contents []byte) (int, error) {
	if writer.remaining == 0 {
		return 0, errWrite
	}

	writer.remaining--

	return len(contents), nil
}

func writeSource(t *testing.T, source string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "sample.go")

	err := os.WriteFile(path, []byte(source), 0o600)
	if err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	return path
}
