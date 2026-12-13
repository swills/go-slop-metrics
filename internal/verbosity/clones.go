package verbosity

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/token"
	"reflect"

	"github.com/swills/go-slop-metrics/internal/source"
)

const cloneRule = "duplicate-structure"

type cloneCandidate struct {
	path     string
	hash     string
	lines    []int
	position token.Pos
	line     int
	endLine  int
}

func detectClones(files []source.File, minLines int) []Finding {
	groups := make(map[string][]cloneCandidate)

	for _, file := range files {
		for _, candidate := range cloneCandidates(file, minLines) {
			groups[candidate.hash] = append(groups[candidate.hash], candidate)
		}
	}

	findings := make([]Finding, 0)

	for _, candidates := range groups {
		const minOccurrences = 2

		if len(candidates) < minOccurrences {
			continue
		}

		for _, candidate := range candidates {
			findings = append(findings, Finding{
				Rule:     cloneRule,
				Kind:     KindClone,
				Message:  fmt.Sprintf("syntax structure is duplicated in %d locations", len(candidates)),
				Path:     candidate.path,
				Line:     candidate.line,
				EndLine:  candidate.endLine,
				Lines:    candidate.lines,
				Position: candidate.position,
			})
		}
	}

	return removeNestedCloneFindings(findings)
}

func removeNestedCloneFindings(findings []Finding) []Finding {
	filtered := make([]Finding, 0, len(findings))
	for index, finding := range findings {
		nested := false

		for otherIndex, other := range findings {
			if index == otherIndex || finding.Path != other.Path {
				continue
			}

			if other.Line <= finding.Line && other.EndLine >= finding.EndLine &&
				(other.Line < finding.Line || other.EndLine > finding.EndLine) {
				nested = true

				break
			}
		}

		if !nested {
			filtered = append(filtered, finding)
		}
	}

	return filtered
}

func cloneCandidates(file source.File, minLines int) []cloneCandidate {
	candidates := make([]cloneCandidate, 0)

	ast.Inspect(file.AST, func(node ast.Node) bool {
		if !isCloneNode(node) || statementCount(node) < 2 {
			return true
		}

		lines := file.Lines(node)
		if len(lines) < minLines {
			return true
		}

		position := file.FileSet.Position(node.Pos())
		candidates = append(candidates, cloneCandidate{
			position: node.Pos(),
			path:     file.Path,
			hash:     normalizedHash(node),
			lines:    lines,
			line:     position.Line,
			endLine:  file.FileSet.Position(node.End()).Line,
		})

		return true
	})

	return candidates
}

func isCloneNode(node ast.Node) bool {
	switch node.(type) {
	case *ast.FuncDecl,
		*ast.IfStmt,
		*ast.ForStmt,
		*ast.RangeStmt,
		*ast.SwitchStmt,
		*ast.TypeSwitchStmt,
		*ast.SelectStmt:
		return true
	default:
		return false
	}
}

func statementCount(node ast.Node) int {
	count := 0

	ast.Inspect(node, func(nested ast.Node) bool {
		if nested != node {
			if _, ok := nested.(ast.Stmt); ok {
				count++
			}
		}

		return true
	})

	return count
}

func normalizedHash(node ast.Node) string {
	return syntaxHash(node, true)
}

func exactHash(node ast.Node) string {
	return syntaxHash(node, false)
}

func syntaxHash(node ast.Node, normalizeValues bool) string {
	normalizer := astNormalizer{
		output:          "",
		identifiers:     make(map[string]int),
		normalizeValues: normalizeValues,
	}
	ast.Walk(&normalizer, node)
	sum := sha256.Sum256([]byte(normalizer.output))

	return hex.EncodeToString(sum[:6])
}

type astNormalizer struct {
	identifiers     map[string]int
	output          string
	normalizeValues bool
}

// Visit serializes a node into the fingerprint used for clone detection.
func (normalizer *astNormalizer) Visit(node ast.Node) ast.Visitor {
	if node == nil {
		normalizer.output += "}"

		return normalizer
	}

	normalizer.output += "{" + reflect.TypeOf(node).String() + normalizer.nodeValue(node)

	return normalizer
}

func (normalizer *astNormalizer) nodeValue(node ast.Node) string {
	switch typed := node.(type) {
	case *ast.Ident:
		return normalizer.identifierValue(typed)
	case *ast.BasicLit:
		value := ":" + typed.Kind.String()
		if !normalizer.normalizeValues {
			value += ":" + typed.Value
		}

		return value
	default:
		return operatorValue(node)
	}
}

func (normalizer *astNormalizer) identifierValue(identifier *ast.Ident) string {
	if !normalizer.normalizeValues {
		return ":" + identifier.Name
	}

	number, ok := normalizer.identifiers[identifier.Name]
	if !ok {
		number = len(normalizer.identifiers) + 1
		normalizer.identifiers[identifier.Name] = number
	}

	return fmt.Sprintf(":id%d", number)
}

func operatorValue(node ast.Node) string {
	switch typed := node.(type) {
	case *ast.BinaryExpr:
		return ":" + typed.Op.String()
	case *ast.UnaryExpr:
		return ":" + typed.Op.String()
	case *ast.AssignStmt:
		return ":" + typed.Tok.String()
	case *ast.IncDecStmt:
		return ":" + typed.Tok.String()
	case *ast.BranchStmt:
		return ":" + typed.Tok.String()
	case *ast.RangeStmt:
		return ":" + typed.Tok.String()
	default:
		return ""
	}
}
