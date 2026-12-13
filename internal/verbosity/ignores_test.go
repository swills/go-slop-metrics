package verbosity

import (
	"testing"

	"github.com/swills/go-slop-metrics/internal/source"
)

func TestAnalyzeHonorsIgnoreDirectives(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		comment  string
		wantRule bool
	}{
		{
			name:     "specific rule on preceding line",
			comment:  "// slopmetrics:ignore[boolean-comparison] comparison is clearer here\n",
			wantRule: false,
		},
		{
			name:     "all on preceding line",
			comment:  "// slopmetrics:ignore[all] generated code\n",
			wantRule: false,
		},
		{
			name:     "comma-separated rules",
			comment:  "// slopmetrics:ignore[trivial-wrapper, boolean-comparison]\n",
			wantRule: false,
		},
		{
			name:     "unrelated rule",
			comment:  "// slopmetrics:ignore[redundant-continue]\n",
			wantRule: true,
		},
		{
			name:     "ordinary comment",
			comment:  "// explain the function\n",
			wantRule: true,
		},
		{
			name:     "distant directive",
			comment:  "// slopmetrics:ignore[boolean-comparison]\n\n",
			wantRule: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			snippet := "package sample\n" + test.comment + "func measured(value bool) bool { return value == true }\n"
			file := parseFile(t, snippet)
			report := Analyze([]source.File{file}, Config{CloneMinLines: 100})

			if got := hasRule(report.Findings, ruleBooleanComparison); got != test.wantRule {
				t.Errorf("boolean-comparison finding = %t, want %t", got, test.wantRule)
			}
		})
	}
}

func TestAnalyzeHonorsImmediateReturnIgnoreDirective(t *testing.T) {
	t.Parallel()

	file := parseFile(t, `package sample
func measured() int {
	// slopmetrics:ignore[immediate-return-temporary] name aids debugging
	result := calculate()
	return result
}
`)
	report := Analyze([]source.File{file}, Config{CloneMinLines: 100})

	if hasRule(report.Findings, ruleImmediateReturnTemporary) {
		t.Errorf("findings contain ignored %q: %#v", ruleImmediateReturnTemporary, report.Findings)
	}
}

func TestAnalyzeHonorsRepeatedNilGuardsIgnoreDirective(t *testing.T) {
	t.Parallel()

	file := parseFile(t, `package sample
func measured(first, second, third *int) error {
	// slopmetrics:ignore[repeated-nil-guards] separate checks aid debugging
	if first == nil { return errMissing }
	if second == nil { return errMissing }
	if third == nil { return errMissing }
	return nil
}
`)
	report := Analyze([]source.File{file}, Config{CloneMinLines: 100})

	if hasRule(report.Findings, ruleRepeatedNilGuards) {
		t.Errorf("findings contain ignored %q: %#v", ruleRepeatedNilGuards, report.Findings)
	}
}

func TestAnalyzeHonorsInlineIgnoreDirective(t *testing.T) {
	t.Parallel()

	file := parseFile(t, `package sample
func measured(value bool) bool {
	return value == true // slopmetrics:ignore[boolean-comparison] clearer here
}
`)
	report := Analyze([]source.File{file}, Config{CloneMinLines: 100})

	if hasRule(report.Findings, ruleBooleanComparison) {
		t.Errorf("findings contain ignored %q: %#v", ruleBooleanComparison, report.Findings)
	}
}
