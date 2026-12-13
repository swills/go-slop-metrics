package verbosity

import (
	"slices"
	"testing"

	"github.com/swills/go-slop-metrics/internal/source"
)

func TestAnalyzeDetectsNormalizedClones(t *testing.T) {
	t.Parallel()

	file := parseFile(t, `package sample
func first(items []int) int {
	total := 0
	for _, item := range items {
		total += item
	}
	return total
}
func second(numbers []int) int {
	sum := 1
	for _, number := range numbers {
		sum += number
	}
	return sum
}
`)

	report := Analyze([]source.File{file}, Config{CloneMinLines: 3})

	if report.CloneLOC == 0 {
		t.Fatal("CloneLOC = 0, want duplicated source lines")
	}

	if report.FlaggedLOC > report.TotalLOC {
		t.Errorf("FlaggedLOC = %d exceeds TotalLOC = %d", report.FlaggedLOC, report.TotalLOC)
	}

	if !hasRule(report.Findings, cloneRule) {
		t.Errorf("findings do not contain %q: %#v", cloneRule, report.Findings)
	}
}

func TestAnalyzeDoesNotNormalizeOperators(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		source string
	}{
		{
			name: "binary",
			source: `func first(value int) int {
	result := value + 1
	return result
}
func second(value int) int {
	result := value - 1
	return result
}`,
		},
		{
			name: "unary",
			source: `func first(value int) int {
	result := +value
	return result
}
func second(value int) int {
	result := -value
	return result
}`,
		},
		{
			name: "increment and decrement",
			source: `func first(value int) int {
	value++
	return value
}
func second(value int) int {
	value--
	return value
}`,
		},
		{
			name: "branch",
			source: `func first() {
	for {
		break
		println("first")
	}
}
func second() {
	for {
		continue
		println("second")
	}
}`,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			file := parseFile(t, "package sample\n"+test.source+"\n")

			report := Analyze([]source.File{file}, Config{CloneMinLines: 1})
			if hasRule(report.Findings, cloneRule) {
				t.Errorf("findings contain false-positive %q: %#v", cloneRule, report.Findings)
			}
		})
	}
}

func TestAnalyzeDetectsConservativeRules(t *testing.T) {
	t.Parallel()

	file := parseFile(t, `package sample
func booleanReturn(value bool) bool {
	if value == true {
		return true
	} else {
		return false
	}
}
func sameBranches(value bool) int {
	if value {
		return 1
	} else {
		return 1
	}
}
func loop(values []int) {
	for range values {
		println("value")
		continue
	}
}
func target(value int) int { return value }
func wrapper(value int) int { return target(value) }
`)

	report := Analyze([]source.File{file}, Config{CloneMinLines: 100})

	gotRules := make([]string, 0, len(report.Findings))
	for _, finding := range report.Findings {
		gotRules = append(gotRules, finding.Rule)
	}

	slices.Sort(gotRules)

	wantRules := []string{
		ruleBooleanComparison,
		ruleBooleanReturn,
		ruleIdenticalBranches,
		ruleRedundantContinue,
		ruleTrivialWrapper,
	}
	slices.Sort(wantRules)

	if !slices.Equal(gotRules, wantRules) {
		t.Errorf("rules = %v, want %v", gotRules, wantRules)
	}

	if report.Verbosity <= 0 || report.Verbosity > 1 {
		t.Errorf("Verbosity = %f, want within (0, 1]", report.Verbosity)
	}
}

func TestAnalyzeDetectsImmediateReturnTemporary(t *testing.T) {
	t.Parallel()

	file := parseFile(t, `package sample
func calculate() int { return 1 }
func measured() int {
	result := calculate()
	return result
}
`)
	report := Analyze([]source.File{file}, Config{CloneMinLines: 100})

	for _, finding := range report.Findings {
		if finding.Rule != ruleImmediateReturnTemporary {
			continue
		}

		if finding.Line != 4 || finding.EndLine != 5 {
			t.Errorf("finding line range = %d-%d, want 4-5", finding.Line, finding.EndLine)
		}

		if !slices.Equal(finding.Lines, []int{5}) {
			t.Errorf("finding lines = %v, want [5]", finding.Lines)
		}

		return
	}

	t.Errorf("findings do not contain %q: %#v", ruleImmediateReturnTemporary, report.Findings)
}

func TestAnalyzeDetectsRepeatedNilGuards(t *testing.T) {
	t.Parallel()

	file := parseFile(t, `package sample
func measured(first *int, dependencies *dependencySet) error {
	if first == nil {
		return errMissing
	}
	if nil == dependencies.second {
		return errMissing
	}
	if dependencies.third == nil {
		return errMissing
	}
	return nil
}
`)
	report := Analyze([]source.File{file}, Config{CloneMinLines: 100})

	for _, finding := range report.Findings {
		if finding.Rule != ruleRepeatedNilGuards {
			continue
		}

		if finding.Line != 3 || finding.EndLine != 11 {
			t.Errorf("finding line range = %d-%d, want 3-11", finding.Line, finding.EndLine)
		}

		if !slices.Equal(finding.Lines, []int{6, 7, 8, 9, 10, 11}) {
			t.Errorf("finding lines = %v, want [6 7 8 9 10 11]", finding.Lines)
		}

		return
	}

	t.Errorf("findings do not contain %q: %#v", ruleRepeatedNilGuards, report.Findings)
}

func TestAnalyzeAvoidsFalsePositives(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		rule   string
		source string
	}{
		{
			name:   "non-comparison boolean expression",
			rule:   ruleBooleanComparison,
			source: "func measured(value bool) bool { return value && true }",
		},
		{
			name: "if with initializer",
			rule: ruleBooleanReturn,
			source: `func measured(value bool) bool {
	if checked := value; checked { return true } else { return false }
}`,
		},
		{
			name: "else-if",
			rule: ruleBooleanReturn,
			source: `func measured(value bool) bool {
	if value { return true } else if !value { return false }
	return false
}`,
		},
		{
			name: "multiple statements in branch",
			rule: ruleBooleanReturn,
			source: `func measured(value bool) bool {
	if value { println(value); return true } else { return false }
}`,
		},
		{
			name: "non-boolean return",
			rule: ruleBooleanReturn,
			source: `func measured(value bool) bool {
	if value { return value } else { return false }
}`,
		},
		{
			name: "multiple return values",
			rule: ruleBooleanReturn,
			source: `func measured(value bool) (bool, bool) {
	if value { return true, false } else { return false, true }
}`,
		},
		{
			name: "same boolean return",
			rule: ruleBooleanReturn,
			source: `func measured(value bool) bool {
	if value { return true } else { return true }
}`,
		},
		{
			name: "commented immediate return",
			rule: ruleImmediateReturnTemporary,
			source: `func measured() int {
	result := calculate()
	// Keep the intermediate name for clarity.
	return result
}`,
		},
		{
			name: "temporary with multiple return values",
			rule: ruleImmediateReturnTemporary,
			source: `func measured() (int, error) {
	result, err := calculate()
	return result, err
}`,
		},
		{
			name: "non-adjacent return",
			rule: ruleImmediateReturnTemporary,
			source: `func measured() int {
	result := calculate()
	println(result)
	return result
}`,
		},
		{
			name: "assignment to existing variable",
			rule: ruleImmediateReturnTemporary,
			source: `func measured() int {
	var result int
	result = calculate()
	return result
}`,
		},
		{
			name: "different returned identifier",
			rule: ruleImmediateReturnTemporary,
			source: `func measured() int {
	result := calculate()
	return other
}`,
		},
		{
			name: "only two nil guards",
			rule: ruleRepeatedNilGuards,
			source: `func measured(first, second *int) error {
	if first == nil { return errMissing }
	if second == nil { return errMissing }
	return nil
}`,
		},
		{
			name: "nil guards with different returns",
			rule: ruleRepeatedNilGuards,
			source: `func measured(first, second, third *int) error {
	if first == nil { return errFirst }
	if second == nil { return errSecond }
	if third == nil { return errThird }
	return nil
}`,
		},
		{
			name: "commented nil guards",
			rule: ruleRepeatedNilGuards,
			source: `func measured(first, second, third *int) error {
	if first == nil { return errMissing }
	// Check the optional second dependency separately.
	if second == nil { return errMissing }
	if third == nil { return errMissing }
	return nil
}`,
		},
		{
			name: "nil guards with calls",
			rule: ruleRepeatedNilGuards,
			source: `func measured() error {
	if first() == nil { return errMissing }
	if second() == nil { return errMissing }
	if third() == nil { return errMissing }
	return nil
}`,
		},
		{
			name: "non-nil guards",
			rule: ruleRepeatedNilGuards,
			source: `func measured(first, second, third *int) error {
	if first == second { return errSame }
	if second == third { return errSame }
	if third == first { return errSame }
	return nil
}`,
		},
		{
			name:   "empty loop",
			rule:   ruleRedundantContinue,
			source: "func measured() { for {} }",
		},
		{
			name:   "labeled continue",
			rule:   ruleRedundantContinue,
			source: "func measured() { outer: for { continue outer } }",
		},
		{
			name:   "non-trailing continue",
			rule:   ruleRedundantContinue,
			source: "func measured() { for { continue; println() } }",
		},
		{
			name:   "exported wrapper",
			rule:   ruleTrivialWrapper,
			source: "func Wrapper(value int) int { return target(value) }",
		},
		{
			name:   "method wrapper",
			rule:   ruleTrivialWrapper,
			source: "type service struct{}; func (service) wrapper(value int) int { return target(value) }",
		},
		{
			name:   "recursive call",
			rule:   ruleTrivialWrapper,
			source: "func wrapper(value int) int { return wrapper(value) }",
		},
		{
			name:   "variadic forwarding",
			rule:   ruleTrivialWrapper,
			source: "func wrapper(values ...int) { target(values...) }",
		},
		{
			name:   "argument count mismatch",
			rule:   ruleTrivialWrapper,
			source: "func wrapper(value int) int { return target() }",
		},
		{
			name:   "argument expression",
			rule:   ruleTrivialWrapper,
			source: "func wrapper(value int) int { return target(value + 1) }",
		},
		{
			name:   "multiple return expressions",
			rule:   ruleTrivialWrapper,
			source: "func wrapper(value int) (int, int) { return target(value), value }",
		},
		{
			name:   "non-call return",
			rule:   ruleTrivialWrapper,
			source: "func wrapper(value int) int { return value }",
		},
		{
			name:   "anonymous function invocation",
			rule:   ruleTrivialWrapper,
			source: "func wrapper() { func() {}() }",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			file := parseFile(t, "package sample\n"+test.source+"\n")

			report := Analyze([]source.File{file}, Config{CloneMinLines: 100})
			if hasRule(report.Findings, test.rule) {
				t.Errorf("findings contain false-positive %q: %#v", test.rule, report.Findings)
			}
		})
	}
}

func TestAnalyzeDetectsWrapperCallForms(t *testing.T) {
	t.Parallel()

	file := parseFile(t, `package sample
func returnCall(value int) int { return service.target(value) }
func expressionCall(value int) { service.target(value) }
`)
	report := Analyze([]source.File{file}, Config{CloneMinLines: 100})

	count := 0

	for _, finding := range report.Findings {
		if finding.Rule == ruleTrivialWrapper {
			count++
		}
	}

	if count != 2 {
		t.Errorf("trivial-wrapper findings = %d, want 2: %#v", count, report.Findings)
	}
}

func TestAnalyzeSortsFindingsByPath(t *testing.T) {
	t.Parallel()

	first, err := source.Parse("a.go", []byte("package sample\nfunc first(value bool) bool { return value == true }\n"))
	if err != nil {
		t.Fatalf("source.Parse(a.go) error = %v", err)
	}

	second, err := source.Parse("z.go", []byte(
		"package sample\nfunc second(value bool) bool { return value == true }\n",
	))
	if err != nil {
		t.Fatalf("source.Parse(z.go) error = %v", err)
	}

	report := Analyze([]source.File{second, first}, Config{CloneMinLines: 100})
	if len(report.Findings) != 2 {
		t.Fatalf("len(Findings) = %d, want 2: %#v", len(report.Findings), report.Findings)
	}

	if got := []string{report.Findings[0].Path, report.Findings[1].Path}; !slices.Equal(got, []string{"a.go", "z.go"}) {
		t.Errorf("finding paths = %v, want [a.go z.go]", got)
	}
}

func TestParameterNamesHandlesNilFieldList(t *testing.T) {
	t.Parallel()

	if names := parameterNames(nil); names != nil {
		t.Errorf("parameterNames(nil) = %v, want nil", names)
	}
}

func TestSummarizeCountsOverlappingLinesOnce(t *testing.T) {
	t.Parallel()

	file := parseFile(t, "package sample\nfunc measured() {}\n")
	findings := []Finding{
		{Path: file.Path, Kind: KindClone, Lines: []int{2}},
		{Path: file.Path, Kind: KindRule, Lines: []int{2}},
	}

	report := summarize([]source.File{file}, findings)

	if report.FlaggedLOC != 1 {
		t.Errorf("FlaggedLOC = %d, want 1", report.FlaggedLOC)
	}

	if report.CloneLOC != 1 || report.RuleLOC != 1 {
		t.Errorf("CloneLOC, RuleLOC = %d, %d, want 1, 1", report.CloneLOC, report.RuleLOC)
	}
}

func parseFile(t *testing.T, contents string) source.File {
	t.Helper()

	file, err := source.Parse("sample.go", []byte(contents))
	if err != nil {
		t.Fatalf("source.Parse() error = %v", err)
	}

	return file
}

func hasRule(findings []Finding, rule string) bool {
	return slices.ContainsFunc(findings, func(finding Finding) bool {
		return finding.Rule == rule
	})
}
