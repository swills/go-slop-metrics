// Package erosion measures the concentration of complexity in Go functions.
package erosion

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"math"

	sourcemetadata "github.com/swills/go-slop-metrics/internal/source"
)

// DefaultComplexityThreshold is the highest complexity excluded from the erosion numerator.
const DefaultComplexityThreshold = 10

// Function contains the measurements for one function or method.
type Function struct {
	Name       string    `json:"name"`
	Path       string    `json:"path"`
	Line       int       `json:"line"`
	Complexity int       `json:"complexity"`
	SLOC       int       `json:"sloc"`
	Mass       float64   `json:"mass"`
	Position   token.Pos `json:"-"`
}

// Report contains aggregate erosion measurements.
type Report struct {
	Functions           []Function `json:"functions,omitempty"`
	Erosion             float64    `json:"erosion"`
	TotalMass           float64    `json:"total_mass"`
	HighComplexityMass  float64    `json:"high_complexity_mass"`
	FunctionCount       int        `json:"function_count"`
	HighComplexityCount int        `json:"high_complexity_function_count"`
	ComplexityThreshold int        `json:"complexity_threshold"`
}

// AnalyzeSource parses and measures the functions in one Go source file.
func AnalyzeSource(path string, source []byte) ([]Function, error) {
	fset := token.NewFileSet()

	file, err := parser.ParseFile(fset, path, source, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("parse %q: %w", path, err)
	}

	return AnalyzeFile(fset, file, source), nil
}

// AnalyzeFile measures all function and method declarations and literals in an AST file.
func AnalyzeFile(fset *token.FileSet, file *ast.File, contents []byte) []Function {
	metadata := sourcemetadata.FromAST(fset, file, fset.Position(file.Pos()).Filename, contents)
	functions := make([]Function, 0)

	ast.Inspect(file, func(node ast.Node) bool {
		var name string

		switch function := node.(type) {
		case *ast.FuncDecl:
			name = declaredFunctionName(fset, function)
		case *ast.FuncLit:
			position := fset.Position(function.Pos())
			name = fmt.Sprintf("func literal@%d:%d", position.Line, position.Column)
		default:
			return true
		}

		position := fset.Position(node.Pos())
		sloc := len(metadata.Lines(node))
		complexity := Complexity(node)

		functions = append(functions, Function{
			Name:       name,
			Path:       position.Filename,
			Line:       position.Line,
			Complexity: complexity,
			SLOC:       sloc,
			Mass:       float64(complexity) * math.Sqrt(float64(sloc)),
			Position:   node.Pos(),
		})

		return true
	})

	return functions
}

// Complexity calculates cyclomatic complexity using the conventional Go rules.
func Complexity(function ast.Node) int {
	visitor := complexityVisitor{complexity: 1, root: function}
	ast.Walk(&visitor, function)

	return visitor.complexity
}

// Summarize calculates erosion for a collection of measured functions.
func Summarize(functions []Function, threshold int) Report {
	report := Report{
		Erosion:             0,
		TotalMass:           0,
		HighComplexityMass:  0,
		HighComplexityCount: 0,
		FunctionCount:       len(functions),
		ComplexityThreshold: threshold,
		Functions:           functions,
	}

	for _, function := range functions {
		report.TotalMass += function.Mass
		if function.Complexity <= threshold {
			continue
		}

		report.HighComplexityCount++
		report.HighComplexityMass += function.Mass
	}

	if report.TotalMass > 0 {
		report.Erosion = report.HighComplexityMass / report.TotalMass
	}

	return report
}

type complexityVisitor struct {
	root       ast.Node
	complexity int
}

// Visit counts decision points while walking a function body.
func (visitor *complexityVisitor) Visit(node ast.Node) ast.Visitor {
	if visitor.isNestedFunction(node) {
		return nil
	}

	switch typed := node.(type) {
	case *ast.IfStmt, *ast.ForStmt, *ast.RangeStmt:
		visitor.complexity++
	case *ast.CaseClause:
		if typed.List != nil {
			visitor.complexity++
		}
	case *ast.CommClause:
		if typed.Comm != nil {
			visitor.complexity++
		}
	case *ast.BinaryExpr:
		if typed.Op == token.LAND || typed.Op == token.LOR {
			visitor.complexity++
		}
	default:
	}

	return visitor
}

func (visitor *complexityVisitor) isNestedFunction(node ast.Node) bool {
	function, ok := node.(*ast.FuncLit)

	return ok && function != visitor.root
}

func declaredFunctionName(fset *token.FileSet, function *ast.FuncDecl) string {
	if function.Recv == nil || len(function.Recv.List) == 0 {
		return function.Name.Name
	}

	var receiver bytes.Buffer

	err := format.Node(&receiver, fset, function.Recv.List[0].Type)
	if err != nil {
		return function.Name.Name
	}

	return "(" + receiver.String() + ")." + function.Name.Name
}
