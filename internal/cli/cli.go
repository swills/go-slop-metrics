// Package cli implements the go-slop-metrics command-line interface.
package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strconv"

	"github.com/swills/go-slop-metrics/internal/erosion"
	"github.com/swills/go-slop-metrics/internal/source"
	"github.com/swills/go-slop-metrics/internal/verbosity"
)

// ErrInvalidCloneMinimum indicates that the clone size is less than one line.
var (
	ErrInvalidCloneMinimum = errors.New("clone minimum lines must be positive")
	ErrNegativeThreshold   = errors.New("complexity threshold must not be negative")
	ErrUnsupportedFormat   = errors.New("unsupported output format")
)

type config struct {
	format        string
	cloneMinLines int
	threshold     int
	includeTests  bool
	showFindings  bool
	showFunctions bool
}

type report struct {
	Erosion   erosion.Report   `json:"erosion"`
	Verbosity verbosity.Report `json:"verbosity"`
}

// Run parses arguments, analyzes source paths, and writes a report.
func Run(arguments []string, output io.Writer) error {
	cfg, paths, err := parseArguments(arguments, output)
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}

	if err != nil {
		return err
	}

	files, scanErr := source.Scan(paths, source.Options{IncludeTests: cfg.includeTests})
	if scanErr != nil {
		return fmt.Errorf("scan source: %w", scanErr)
	}

	result := report{
		Verbosity: verbosity.Analyze(files, verbosity.Config{CloneMinLines: cfg.cloneMinLines}),
		Erosion:   erosion.Summarize(erosion.AnalyzeFiles(files), cfg.threshold),
	}

	switch cfg.format {
	case "text":
		return writeText(output, &result, cfg)
	case "json":
		return writeJSON(output, &result)
	default:
		return fmt.Errorf("output format %q: %w", cfg.format, ErrUnsupportedFormat)
	}
}

func parseArguments(arguments []string, output io.Writer) (config, []string, error) {
	cfg := config{}
	flags := flag.NewFlagSet("go-slop-metrics", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&cfg.format, "format", "text", "output format: text or json")
	flags.BoolVar(&cfg.includeTests, "include-tests", false, "include _test.go files")
	flags.BoolVar(&cfg.showFindings, "show-findings", false, "list findings contributing to verbosity")
	flags.BoolVar(&cfg.showFunctions, "show-functions", false, "list functions above the complexity threshold")
	flags.IntVar(
		&cfg.cloneMinLines,
		"clone-min-lines",
		verbosity.DefaultCloneMinLines,
		"minimum SLOC in a duplicated syntax block",
	)
	flags.IntVar(
		&cfg.threshold,
		"complexity-threshold",
		erosion.DefaultComplexityThreshold,
		"complexity above which function mass is considered eroded",
	)

	err := flags.Parse(arguments)
	if errors.Is(err, flag.ErrHelp) {
		flags.SetOutput(output)
		flags.Usage()
	}

	if err != nil {
		return config{}, nil, fmt.Errorf("parse arguments: %w", err)
	}

	if cfg.threshold < 0 {
		return config{}, nil, fmt.Errorf("complexity threshold %d: %w", cfg.threshold, ErrNegativeThreshold)
	}

	if cfg.cloneMinLines < 1 {
		return config{}, nil, fmt.Errorf("clone minimum lines %d: %w", cfg.cloneMinLines, ErrInvalidCloneMinimum)
	}

	paths := flags.Args()
	if len(paths) == 0 {
		paths = []string{"."}
	}

	return cfg, paths, nil
}

func writeText(output io.Writer, result *report, cfg config) error {
	rows := []summaryRow{
		{label: "Verbosity", value: fmt.Sprintf("%.4f", result.Verbosity.Verbosity)},
		{label: "Ruleset version", value: result.Verbosity.RulesetVersion},
		{label: "Total SLOC", value: strconv.Itoa(result.Verbosity.TotalLOC)},
		{label: "Flagged SLOC", value: strconv.Itoa(result.Verbosity.FlaggedLOC)},
		{label: "Clone SLOC", value: strconv.Itoa(result.Verbosity.CloneLOC)},
		{label: "AST-rule SLOC", value: strconv.Itoa(result.Verbosity.RuleLOC)},
		{label: "Trivial-wrapper SLOC", value: strconv.Itoa(result.Verbosity.TrivialWrapperLOC)},
	}

	err := writeSummary(output, rows)
	if err != nil {
		return err
	}

	if cfg.showFindings {
		err = writeFindings(output, result.Verbosity.Findings)
		if err != nil {
			return err
		}
	}

	_, err = fmt.Fprintln(output)
	if err != nil {
		return fmt.Errorf("separate metric summaries: %w", err)
	}

	rows = []summaryRow{
		{label: "Erosion", value: fmt.Sprintf("%.4f", result.Erosion.Erosion)},
		{label: "Functions", value: strconv.Itoa(result.Erosion.FunctionCount)},
		{label: "Total mass", value: fmt.Sprintf("%.4f", result.Erosion.TotalMass)},
		{label: "High-complexity functions", value: strconv.Itoa(result.Erosion.HighComplexityCount)},
		{label: "High-complexity mass", value: fmt.Sprintf("%.4f", result.Erosion.HighComplexityMass)},
		{label: "Complexity threshold", value: fmt.Sprintf("> %d", result.Erosion.ComplexityThreshold)},
	}

	err = writeSummary(output, rows)
	if err != nil {
		return err
	}

	if cfg.showFunctions {
		return writeFunctions(output, result.Erosion)
	}

	return nil
}

type summaryRow struct {
	label string
	value string
}

func writeSummary(output io.Writer, rows []summaryRow) error {
	for _, row := range rows {
		_, err := fmt.Fprintf(output, "%-28s%s\n", row.label+":", row.value)
		if err != nil {
			return fmt.Errorf("write metric summary: %w", err)
		}
	}

	return nil
}

func writeFindings(output io.Writer, findings []verbosity.Finding) error {
	if len(findings) == 0 {
		return nil
	}

	_, err := fmt.Fprintln(output, "\nVerbosity findings:")
	if err != nil {
		return fmt.Errorf("write findings heading: %w", err)
	}

	for _, finding := range findings {
		_, err = fmt.Fprintf(
			output,
			"%s:%d: %s: %s (%d SLOC)\n",
			finding.Path,
			finding.Line,
			finding.Rule,
			finding.Message,
			len(finding.Lines),
		)
		if err != nil {
			return fmt.Errorf("write verbosity finding: %w", err)
		}
	}

	return nil
}

func writeFunctions(output io.Writer, report erosion.Report) error {
	if report.HighComplexityCount == 0 {
		return nil
	}

	functions := slices.Clone(report.Functions)
	slices.SortFunc(functions, compareFunctionMass)

	_, err := fmt.Fprintln(output, "\nHigh-complexity functions:")
	if err != nil {
		return fmt.Errorf("write function heading: %w", err)
	}

	for _, function := range functions {
		if function.Complexity <= report.ComplexityThreshold {
			continue
		}

		_, err = fmt.Fprintf(
			output,
			"%s:%d: %s: CC=%d SLOC=%d mass=%.4f\n",
			function.Path,
			function.Line,
			function.Name,
			function.Complexity,
			function.SLOC,
			function.Mass,
		)
		if err != nil {
			return fmt.Errorf("write function measurement: %w", err)
		}
	}

	return nil
}

func compareFunctionMass(left, right erosion.Function) int {
	if left.Mass < right.Mass {
		return 1
	}

	if left.Mass > right.Mass {
		return -1
	}

	return 0
}

func writeJSON(output io.Writer, result *report) error {
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")

	err := encoder.Encode(result)
	if err != nil {
		return fmt.Errorf("encode report: %w", err)
	}

	return nil
}
