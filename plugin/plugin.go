// Command plugin exposes the erosion and verbosity analyzers to golangci-lint.
package main

import (
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"

	erosionplugin "github.com/swills/go-slop-metrics/internal/plugin"
)

var (
	errUnsupportedConfig = errors.New("unsupported plugin configuration")
	errUnknownSetting    = errors.New("unknown plugin setting")
	errExpectedNumber    = errors.New("expected numeric plugin setting")
	errExpectedBoolean   = errors.New("expected boolean plugin setting")
)

//nolint:find-any // golangci-lint requires any for plugin configuration
func New(conf any) ([]*analysis.Analyzer, error) {
	cfg, err := parseConfig(reflect.ValueOf(conf))
	if err != nil {
		return nil, err
	}

	return erosionplugin.NewAnalyzers(cfg), nil
}

func parseConfig(value reflect.Value) (erosionplugin.Config, error) {
	cfg := erosionplugin.DefaultConfig()
	if !value.IsValid() {
		return cfg, nil
	}

	if value.Kind() != reflect.Map {
		return cfg, fmt.Errorf("parse plugin settings: %w: %s", errUnsupportedConfig, value.Kind())
	}

	for _, key := range value.MapKeys() {
		if key.Kind() != reflect.String {
			return cfg, fmt.Errorf("parse plugin settings: %w: key type %s", errUnsupportedConfig, key.Kind())
		}

		err := parseSetting(&cfg, key.String(), value.MapIndex(key))
		if err != nil {
			return cfg, err
		}
	}

	return cfg, nil
}

func parseSetting(cfg *erosionplugin.Config, name string, setting reflect.Value) error {
	switch strings.ToLower(name) {
	case "erosion-include-tests", "verbosity-include-tests":
		enabled, err := parseBoolean(name, setting)
		if err != nil {
			return err
		}

		if strings.EqualFold(name, "erosion-include-tests") {
			cfg.ErosionIncludeTests = enabled
		} else {
			cfg.VerbosityIncludeTests = enabled
		}

		return nil
	default:
		number, err := parseNumber(name, setting)
		if err != nil {
			return err
		}

		return applySetting(cfg, name, number)
	}
}

func applySetting(cfg *erosionplugin.Config, name string, number float64) error {
	switch strings.ToLower(name) {
	case "complexity-threshold":
		integer := int(number)
		if number != float64(integer) || integer < 0 {
			return fmt.Errorf("parse plugin setting %q: %w", name, errExpectedNumber)
		}

		cfg.ComplexityThreshold = integer
	case "mass-threshold":
		if number < 0 {
			return fmt.Errorf("parse plugin setting %q: %w", name, errExpectedNumber)
		}

		cfg.MassThreshold = number
	case "clone-min-lines":
		integer := int(number)
		if number != float64(integer) || integer < 1 {
			return fmt.Errorf("parse plugin setting %q: %w", name, errExpectedNumber)
		}

		cfg.CloneMinLines = integer
	default:
		return fmt.Errorf("parse plugin setting %q: %w", name, errUnknownSetting)
	}

	return nil
}

func parseBoolean(name string, value reflect.Value) (bool, error) {
	for value.IsValid() && value.Kind() == reflect.Interface {
		value = value.Elem()
	}

	if !value.IsValid() {
		return false, fmt.Errorf("parse plugin setting %q: %w, got nil", name, errExpectedBoolean)
	}

	if value.Kind() == reflect.Bool {
		return value.Bool(), nil
	}

	if value.Kind() == reflect.String {
		parsed, err := strconv.ParseBool(value.String())
		if err == nil {
			return parsed, nil
		}
	}

	return false, fmt.Errorf("parse plugin setting %q: %w, got %s", name, errExpectedBoolean, value.Kind())
}

func parseNumber(name string, value reflect.Value) (float64, error) {
	for value.IsValid() && value.Kind() == reflect.Interface {
		value = value.Elem()
	}

	if !value.IsValid() {
		return 0, fmt.Errorf("parse plugin setting %q: %w, got nil", name, errExpectedNumber)
	}

	if value.Kind() == reflect.String {
		parsed, err := strconv.ParseFloat(value.String(), 64)
		if err == nil {
			return parsed, nil
		}
	}

	// Unsupported kinds are rejected by the default branch.
	//nolint:exhaustive // only numeric reflect kinds are valid here
	switch value.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(value.Int()), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(value.Uint()), nil
	case reflect.Float32, reflect.Float64:
		return value.Float(), nil
	default:
		return 0, fmt.Errorf("parse plugin setting %q: %w, got %s", name, errExpectedNumber, value.Kind())
	}
}
