# go-slop-metrics

`go-slop-metrics` applies the verbosity and structural erosion metrics described by [SlopCodeBench](https://arxiv.org/abs/2603.24755) to Go source code.

It works as:

- a standalone repository-level measurement tool
- a `golangci-lint` plugin that reports code contributing to either metric

## Metrics

### Verbosity

```text
verbosity = union(clone SLOC, AST-rule SLOC, trivial-wrapper SLOC) / total SLOC
```

Clone detection hashes normalized Go syntax, so structurally equivalent code is detected when identifier names and literal values differ. The default minimum clone size is five SLOC. Nested clone findings are collapsed into their largest matching region.

Ruleset version 1 contains deliberately conservative Go checks:

- `boolean-comparison`
- `boolean-return-if-else`
- `identical-branches`
- `immediate-return-temporary`
- `redundant-continue`
- `repeated-nil-guards`
- `trivial-wrapper`
- `duplicate-structure`

Suppress a finding with a directive on its preceding line or within its source span:

```go
// slopmetrics:ignore[boolean-comparison] clearer in this context
if enabled == true {
	start()
}
```

Use comma-separated rule names to suppress multiple rules, or `slopmetrics:ignore[all]` to suppress every finding at that location.

Test files are excluded by default. Hidden, underscore-prefixed, `vendor`, and `testdata` directories are skipped unless one is supplied as the scan root.

### Erosion

For each function declaration, method declaration, or function literal `f`:

```text
mass(f) = cyclomatic complexity(f) × sqrt(SLOC(f))
```

The repository score is:

```text
erosion = mass of functions with CC > threshold / total function mass
```

The default threshold is 10. Cyclomatic complexity starts at one and increments for `if`, `for`, `range`, non-default `case` and communication clauses, and `&&` or `||` expressions.

SLOC means nonblank, non-comment physical source lines.

## Build

To build the plugin for your installed `golangci-lint`, run this on first setup and after upgrades:

```sh
task plugin-sync
# or: sh ./sync-plugin.sh
```

The script checks the exact Go compiler version, matches `golang.org/x/tools`, `golang.org/x/mod`, `golang.org/x/sync`, and `-trimpath` to the linter on `PATH`, then runs `go mod tidy` and builds the plugin. It updates `go.mod`, `go.sum`, and `go-slop-metrics.so` only after the linter loads the staged plugin using a temporary config.

`task lint` builds the plugin with `task plugin-only` (also called `task plugin-sync`), then runs the `erosion` and `verbosity` analyzers alongside the other linters on this repository. This can update `go.mod` and `go.sum`. Both build targets run lint and tests:

```sh
task build
task plugin
```

To build directly with the current module versions (omit `-trimpath` if the linter was built without it):

```sh
go build -o go-slop-metrics ./cmd/go-slop-metrics
CGO_ENABLED=1 go build -trimpath -buildmode=plugin -o go-slop-metrics.so ./plugin
```

## Standalone usage

Measure production Go code under the current directory:

```sh
./go-slop-metrics .
```

Example output:

```text
Verbosity:                  0.0000
Ruleset version:            1
Total SLOC:                 1227
Flagged SLOC:               0
Clone SLOC:                 0
AST-rule SLOC:              0
Trivial-wrapper SLOC:       0

Erosion:                    0.0000
Functions:                  71
Total mass:                 1133.8298
High-complexity functions:  0
High-complexity mass:       0.0000
Complexity threshold:       > 10
```

Show actionable details:

```sh
./go-slop-metrics --show-findings --show-functions .
```

Include tests, adjust clone sensitivity, or produce JSON:

```sh
./go-slop-metrics --include-tests .
./go-slop-metrics --clone-min-lines=8 .
./go-slop-metrics --format=json .
```

Multiple files and directories may be supplied. JSON contains separate `verbosity` and `erosion` objects with all findings and function measurements.

## golangci-lint plugin

The plugin exposes `erosion` and `verbosity` analyzers. Repository-wide ratios remain exclusive to the standalone command because Go analyzers run package-by-package.

```yaml
version: "2"

linters:
  enable:
    - slopmetrics
  settings:
    custom:
      slopmetrics:
        path: ./go-slop-metrics.so
        description: Reports structural verbosity and erosion findings
        original-url: github.com/swills/go-slop-metrics
        settings:
          complexity-threshold: 10
          mass-threshold: 0
          clone-min-lines: 5
          erosion-include-tests: false
          verbosity-include-tests: false
```

Both analyzers exclude `_test.go` files by default. Set `erosion-include-tests` or `verbosity-include-tests` to `true` to include tests in the corresponding analysis.

Example diagnostics:

```text
decode.go:47:1: (*Encoding).decodeTo has cyclomatic complexity 15 (> 10), SLOC 45, and erosion mass 100.6231
sample.go:20:1: duplicate-structure: syntax structure is duplicated in 2 locations
```

The Go compiler used to build the plugin must exactly match the version used to build `golangci-lint`.

## Development

```sh
task fmt
task lint
task test
task cover
task build
task plugin
```

The default task runs strict linting, race-enabled shuffled tests, and both builds.

## Scope

The official `scb-check` release used by SlopCodeBench supports Python rather than Go. This project applies the published formulas using Go AST and SLOC semantics. Its scores are useful for trends and comparisons between similarly configured Go repositories, but are not byte-for-byte comparable with `scb-check` results.

Verbosity rules are handcrafted and therefore encode human judgment. Ruleset versions are reported so results remain interpretable when the rules change.
