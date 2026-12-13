package main

import (
	"reflect"
	"slices"
	"testing"
)

const (
	erosionIncludeTestsKey   = "erosion-include-tests"
	verbosityIncludeTestsKey = "verbosity-include-tests"
	complexityThresholdKey   = "complexity-threshold"
	cloneMinLinesKey         = "clone-min-lines"
	massThresholdKey         = "mass-threshold"
)

func TestParseConfigIncludesTests(t *testing.T) {
	t.Parallel()

	settings := map[string]any{
		erosionIncludeTestsKey:   true,
		verbosityIncludeTestsKey: true,
	}

	cfg, err := parseConfig(reflect.ValueOf(settings))
	if err != nil {
		t.Fatalf("parseConfig() error = %v", err)
	}

	if !cfg.ErosionIncludeTests {
		t.Error("ErosionIncludeTests = false, want true")
	}

	if !cfg.VerbosityIncludeTests {
		t.Error("VerbosityIncludeTests = false, want true")
	}
}

func TestParseConfigAcceptsUnsignedNumbers(t *testing.T) {
	t.Parallel()

	settings := map[string]any{
		complexityThresholdKey: uint(12),
		cloneMinLinesKey:       uint16(6),
		massThresholdKey:       uint32(30),
	}

	cfg, err := parseConfig(reflect.ValueOf(settings))
	if err != nil {
		t.Fatalf("parseConfig() error = %v", err)
	}

	if cfg.ComplexityThreshold != 12 {
		t.Errorf("ComplexityThreshold = %d, want 12", cfg.ComplexityThreshold)
	}

	if cfg.CloneMinLines != 6 {
		t.Errorf("CloneMinLines = %d, want 6", cfg.CloneMinLines)
	}

	if cfg.MassThreshold != 30 {
		t.Errorf("MassThreshold = %f, want 30", cfg.MassThreshold)
	}
}

func TestNew(t *testing.T) {
	t.Parallel()

	tests := []struct {
		conf    any
		name    string
		wantErr bool
	}{
		{name: "defaults"},
		{
			name: "numeric settings",
			conf: map[string]any{
				complexityThresholdKey:   12,
				cloneMinLinesKey:         6,
				massThresholdKey:         30.5,
				erosionIncludeTestsKey:   true,
				verbosityIncludeTestsKey: true,
			},
		},
		{
			name: "string settings",
			conf: map[string]any{
				complexityThresholdKey:   "12",
				cloneMinLinesKey:         "6",
				massThresholdKey:         "30.5",
				erosionIncludeTestsKey:   "true",
				verbosityIncludeTestsKey: "true",
			},
		},
		{name: "unknown setting", conf: map[string]any{"unknown": 1}, wantErr: true},
		{name: "non-map config", conf: 1, wantErr: true},
		{name: "non-string key", conf: map[int]any{1: 2}, wantErr: true},
		{name: "non-numeric value", conf: map[string]any{massThresholdKey: true}, wantErr: true},
		{name: "nil numeric value", conf: map[string]any{massThresholdKey: nil}, wantErr: true},
		{name: "non-boolean value", conf: map[string]any{verbosityIncludeTestsKey: 1}, wantErr: true},
		{name: "nil boolean value", conf: map[string]any{verbosityIncludeTestsKey: nil}, wantErr: true},
		{name: "fractional complexity", conf: map[string]any{complexityThresholdKey: 1.5}, wantErr: true},
		{name: "negative mass", conf: map[string]any{massThresholdKey: -1}, wantErr: true},
		{name: "zero clone lines", conf: map[string]any{cloneMinLinesKey: 0}, wantErr: true},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			analyzers, err := New(testCase.conf)
			if (err != nil) != testCase.wantErr {
				t.Fatalf("New(%#v) error = %v, wantErr %v", testCase.conf, err, testCase.wantErr)
			}

			if testCase.wantErr {
				return
			}

			names := make([]string, 0, len(analyzers))
			for _, analyzer := range analyzers {
				names = append(names, analyzer.Name)
			}

			slices.Sort(names)

			if !slices.Equal(names, []string{"erosion", "verbosity"}) {
				t.Errorf("New(%#v) analyzer names = %v, want erosion and verbosity", testCase.conf, names)
			}
		})
	}
}
