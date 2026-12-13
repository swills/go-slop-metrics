// Package verbosity measures duplicated and unnecessarily verbose Go source lines.
package verbosity

import (
	"go/token"

	"github.com/swills/go-slop-metrics/internal/source"
)

// DefaultCloneMinLines sets the minimum source lines in a clone candidate.
const (
	DefaultCloneMinLines = 5
	RulesetVersion       = "1"
)

// KindClone identifies findings from duplicate syntax.
const (
	KindClone   = "clone"
	KindRule    = "rule"
	KindWrapper = "wrapper"
)

// Config controls verbosity analysis.
type Config struct {
	CloneMinLines int
}

// Finding identifies source lines contributing to verbosity.
type Finding struct {
	Rule     string    `json:"rule"`
	Kind     string    `json:"kind"`
	Message  string    `json:"message"`
	Path     string    `json:"path"`
	Lines    []int     `json:"lines"`
	Line     int       `json:"line"`
	EndLine  int       `json:"end_line"`
	Position token.Pos `json:"-"`
}

// Report contains aggregate verbosity measurements.
type Report struct {
	RulesetVersion    string    `json:"ruleset_version"`
	Findings          []Finding `json:"findings,omitempty"`
	Verbosity         float64   `json:"verbosity"`
	TotalLOC          int       `json:"total_loc"`
	FlaggedLOC        int       `json:"verbosity_flagged_loc"`
	CloneLOC          int       `json:"clone_loc"`
	RuleLOC           int       `json:"rule_loc"`
	TrivialWrapperLOC int       `json:"trivial_wrapper_loc"`
	FilesScanned      int       `json:"files_scanned"`
}

// Analyze runs clone and AST-rule analysis and computes a verbosity report.
func Analyze(files []source.File, cfg Config) Report {
	findings := append(detectClones(files, cfg.CloneMinLines), detectRules(files)...)
	findings = filterIgnored(files, findings)
	sortFindings(findings)

	return summarize(files, findings)
}

func summarize(files []source.File, findings []Finding) Report {
	allLines := make(map[string]map[int]struct{})
	cloneLines := make(map[string]map[int]struct{})
	ruleLines := make(map[string]map[int]struct{})
	wrapperLines := make(map[string]map[int]struct{})

	for index := range findings {
		finding := &findings[index]
		addLines(allLines, finding)

		switch finding.Kind {
		case KindClone:
			addLines(cloneLines, finding)
		case KindWrapper:
			addLines(wrapperLines, finding)
		default:
			addLines(ruleLines, finding)
		}
	}

	report := Report{
		Verbosity:         0,
		Findings:          findings,
		RulesetVersion:    RulesetVersion,
		TotalLOC:          totalLOC(files),
		FlaggedLOC:        lineCount(allLines),
		CloneLOC:          lineCount(cloneLines),
		RuleLOC:           lineCount(ruleLines),
		TrivialWrapperLOC: lineCount(wrapperLines),
		FilesScanned:      len(files),
	}
	if report.TotalLOC > 0 {
		report.Verbosity = float64(report.FlaggedLOC) / float64(report.TotalLOC)
	}

	return report
}

func totalLOC(files []source.File) int {
	total := 0
	for _, file := range files {
		total += len(file.SLOCLines)
	}

	return total
}

func addLines(target map[string]map[int]struct{}, finding *Finding) {
	lines, ok := target[finding.Path]
	if !ok {
		lines = make(map[int]struct{})
		target[finding.Path] = lines
	}

	for _, line := range finding.Lines {
		lines[line] = struct{}{}
	}
}

func lineCount(linesByPath map[string]map[int]struct{}) int {
	count := 0
	for _, lines := range linesByPath {
		count += len(lines)
	}

	return count
}

func sortFindings(findings []Finding) {
	for index := 1; index < len(findings); index++ {
		for current := index; current > 0 && findingLess(&findings[current], &findings[current-1]); current-- {
			findings[current], findings[current-1] = findings[current-1], findings[current]
		}
	}
}

func findingLess(left, right *Finding) bool {
	if left.Path != right.Path {
		return left.Path < right.Path
	}

	if left.Line != right.Line {
		return left.Line < right.Line
	}

	return left.Rule < right.Rule
}
