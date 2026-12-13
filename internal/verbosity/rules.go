package verbosity

import (
	"go/ast"
	"go/token"

	"github.com/swills/go-slop-metrics/internal/source"
)

const (
	ruleBooleanComparison        = "boolean-comparison"
	ruleBooleanReturn            = "boolean-return-if-else"
	ruleIdenticalBranches        = "identical-branches"
	ruleImmediateReturnTemporary = "immediate-return-temporary"
	ruleRedundantContinue        = "redundant-continue"
	ruleRepeatedNilGuards        = "repeated-nil-guards"
	ruleTrivialWrapper           = "trivial-wrapper"
)

func detectRules(files []source.File) []Finding {
	const estimatedFindingsPerFile = 2

	findings := make([]Finding, 0, len(files)*estimatedFindingsPerFile)
	for _, file := range files {
		findings = append(findings, detectFileRules(file)...)
	}

	return findings
}

func detectFileRules(file source.File) []Finding {
	findings := make([]Finding, 0)

	ast.Inspect(file.AST, func(node ast.Node) bool {
		switch typed := node.(type) {
		case *ast.BinaryExpr:
			if isBooleanComparison(typed) {
				findings = append(findings, newRuleFinding(
					file,
					typed,
					ruleBooleanComparison,
					"comparison to a boolean literal is redundant",
				))
			}
		case *ast.IfStmt:
			findings = append(findings, ifFindings(file, typed)...)
		case *ast.ForStmt:
			findings = appendTrailingContinue(findings, file, typed.Body)
		case *ast.RangeStmt:
			findings = appendTrailingContinue(findings, file, typed.Body)
		case *ast.BlockStmt:
			findings = append(findings, immediateReturnFindings(file, typed)...)
			findings = append(findings, repeatedNilGuardFindings(file, typed)...)
		default:
		}

		return true
	})

	for _, declaration := range file.AST.Decls {
		function, ok := declaration.(*ast.FuncDecl)
		if ok && isTrivialWrapper(function) {
			findings = append(findings, newWrapperFinding(file, function))
		}
	}

	return findings
}

func ifFindings(file source.File, statement *ast.IfStmt) []Finding {
	const maxIfFindings = 2

	findings := make([]Finding, 0, maxIfFindings)

	booleanReturn := isBooleanReturn(statement)
	if booleanReturn {
		findings = append(findings, newRuleFinding(
			file,
			statement,
			ruleBooleanReturn,
			"return the condition directly instead of returning boolean literals",
		))
	}

	elseBlock, ok := statement.Else.(*ast.BlockStmt)
	if ok && !booleanReturn && exactHash(statement.Body) == exactHash(elseBlock) {
		findings = append(findings, newRuleFinding(
			file,
			elseBlock,
			ruleIdenticalBranches,
			"if and else branches are identical",
		))
	}

	return findings
}

func isBooleanComparison(expression *ast.BinaryExpr) bool {
	if expression.Op != token.EQL && expression.Op != token.NEQ {
		return false
	}

	return isBooleanIdentifier(expression.X) || isBooleanIdentifier(expression.Y)
}

func isBooleanIdentifier(expression ast.Expr) bool {
	identifier, ok := expression.(*ast.Ident)

	return ok && (identifier.Name == "true" || identifier.Name == "false")
}

func isBooleanReturn(statement *ast.IfStmt) bool {
	if statement.Init != nil || len(statement.Body.List) != 1 {
		return false
	}

	elseBlock, ok := statement.Else.(*ast.BlockStmt)
	if !ok || len(elseBlock.List) != 1 {
		return false
	}

	thenResult := returnedBoolean(statement.Body.List[0])
	elseResult := returnedBoolean(elseBlock.List[0])

	return thenResult.valid && elseResult.valid && thenResult.value != elseResult.value
}

type booleanResult struct {
	value bool
	valid bool
}

func returnedBoolean(statement ast.Stmt) booleanResult {
	result, isReturn := statement.(*ast.ReturnStmt)
	if !isReturn || len(result.Results) != 1 {
		return booleanResult{}
	}

	identifier, isIdentifier := result.Results[0].(*ast.Ident)
	if !isIdentifier {
		return booleanResult{}
	}

	switch identifier.Name {
	case "true":
		return booleanResult{value: true, valid: true}
	case "false":
		return booleanResult{value: false, valid: true}
	default:
		return booleanResult{}
	}
}

func appendTrailingContinue(findings []Finding, file source.File, body *ast.BlockStmt) []Finding {
	endContinue := trailingContinue(body)
	if endContinue == nil {
		return findings
	}

	return append(findings, newRuleFinding(
		file,
		endContinue,
		ruleRedundantContinue,
		"continue at the end of a loop is redundant",
	))
}

func trailingContinue(body *ast.BlockStmt) *ast.BranchStmt {
	if body == nil || len(body.List) == 0 {
		return nil
	}

	branch, ok := body.List[len(body.List)-1].(*ast.BranchStmt)
	if !ok || branch.Tok != token.CONTINUE || branch.Label != nil {
		return nil
	}

	return branch
}

func immediateReturnFindings(file source.File, block *ast.BlockStmt) []Finding {
	findings := make([]Finding, 0)

	for index := 0; index+1 < len(block.List); index++ {
		assignment, returned, ok := immediateReturnPair(block.List[index], block.List[index+1])
		if !ok || hasCommentBetween(file, assignment.End(), returned.Pos()) {
			continue
		}

		finding := newRuleFinding(
			file,
			assignment,
			ruleImmediateReturnTemporary,
			"return the expression directly instead of assigning a temporary",
		)
		finding.EndLine = file.FileSet.Position(returned.End()).Line
		finding.Lines = file.Lines(returned)
		findings = append(findings, finding)
	}

	return findings
}

func immediateReturnPair(first, second ast.Stmt) (*ast.AssignStmt, *ast.ReturnStmt, bool) {
	assignment, name, valid := singleTemporaryAssignment(first)
	if !valid {
		return nil, nil, false
	}

	returned, identifier, valid := singleIdentifierReturn(second)
	if !valid || identifier.Name != name.Name {
		return nil, nil, false
	}

	return assignment, returned, true
}

func singleTemporaryAssignment(statement ast.Stmt) (*ast.AssignStmt, *ast.Ident, bool) {
	assignment, valid := statement.(*ast.AssignStmt)
	if !valid || assignment.Tok != token.DEFINE || len(assignment.Lhs) != 1 || len(assignment.Rhs) != 1 {
		return nil, nil, false
	}

	name, valid := assignment.Lhs[0].(*ast.Ident)
	if !valid || name.Name == "_" {
		return nil, nil, false
	}

	return assignment, name, true
}

func singleIdentifierReturn(statement ast.Stmt) (*ast.ReturnStmt, *ast.Ident, bool) {
	returned, valid := statement.(*ast.ReturnStmt)
	if !valid || len(returned.Results) != 1 {
		return nil, nil, false
	}

	identifier, valid := returned.Results[0].(*ast.Ident)
	if !valid {
		return nil, nil, false
	}

	return returned, identifier, true
}

func repeatedNilGuardFindings(file source.File, block *ast.BlockStmt) []Finding {
	const minRepeatedGuards = 3

	findings := make([]Finding, 0)

	for start := 0; start < len(block.List); {
		end := repeatedNilGuardRun(block.List, start)

		if end-start < minRepeatedGuards {
			start++

			continue
		}

		first := block.List[start]
		last := block.List[end-1]

		if !hasCommentBetween(file, first.Pos(), last.End()) {
			finding := newRuleFinding(
				file,
				first,
				ruleRepeatedNilGuards,
				"combine adjacent nil guards that return the same result",
			)
			finding.EndLine = file.FileSet.Position(last.End()).Line
			finding.Lines = repeatedGuardLines(file, block.List[start+1:end])
			findings = append(findings, finding)
		}

		start = end
	}

	return findings
}

func repeatedNilGuardRun(statements []ast.Stmt, start int) int {
	returned, valid := repeatedNilGuard(statements[start])
	if !valid {
		return start
	}

	outcome := exactHash(returned)
	end := start + 1

	for end < len(statements) {
		candidate, matches := repeatedNilGuard(statements[end])
		if !matches || exactHash(candidate) != outcome {
			break
		}

		end++
	}

	return end
}

func repeatedNilGuard(statement ast.Stmt) (*ast.ReturnStmt, bool) {
	guard, valid := statement.(*ast.IfStmt)
	if !valid || guard.Init != nil || guard.Else != nil || len(guard.Body.List) != 1 ||
		!isSimpleNilComparison(guard.Cond) {
		return nil, false
	}

	returned, valid := guard.Body.List[0].(*ast.ReturnStmt)
	if !valid {
		return nil, false
	}

	return returned, true
}

func isSimpleNilComparison(expression ast.Expr) bool {
	comparison, valid := expression.(*ast.BinaryExpr)
	if !valid || comparison.Op != token.EQL {
		return false
	}

	return isNilIdentifier(comparison.X) && isSimpleNilOperand(comparison.Y) ||
		isNilIdentifier(comparison.Y) && isSimpleNilOperand(comparison.X)
}

func isNilIdentifier(expression ast.Expr) bool {
	identifier, valid := expression.(*ast.Ident)

	return valid && identifier.Name == "nil"
}

func isSimpleNilOperand(expression ast.Expr) bool {
	switch typed := expression.(type) {
	case *ast.Ident:
		return typed.Name != "nil"
	case *ast.SelectorExpr:
		return isSimpleNilOperand(typed.X)
	case *ast.ParenExpr:
		return isSimpleNilOperand(typed.X)
	default:
		return false
	}
}

func repeatedGuardLines(file source.File, statements []ast.Stmt) []int {
	const estimatedLinesPerGuard = 2

	lines := make([]int, 0, len(statements)*estimatedLinesPerGuard)
	for _, statement := range statements {
		lines = append(lines, file.Lines(statement)...)
	}

	return lines
}

func hasCommentBetween(file source.File, start, end token.Pos) bool {
	for _, group := range file.AST.Comments {
		if group.Pos() >= start && group.End() <= end {
			return true
		}
	}

	return false
}

func isTrivialWrapper(function *ast.FuncDecl) bool {
	if !isWrapperCandidate(function) {
		return false
	}

	call := wrapperCall(function.Body.List[0])
	if call == nil || call.Ellipsis.IsValid() {
		return false
	}

	callee := calledName(call.Fun)
	if callee == "" || callee == function.Name.Name {
		return false
	}

	return argumentsForwarded(parameterNames(function.Type.Params), call.Args)
}

func isWrapperCandidate(function *ast.FuncDecl) bool {
	return function.Recv == nil &&
		!function.Name.IsExported() &&
		function.Body != nil &&
		len(function.Body.List) == 1
}

func argumentsForwarded(parameters []string, arguments []ast.Expr) bool {
	if len(parameters) != len(arguments) {
		return false
	}

	for index, argument := range arguments {
		identifier, ok := argument.(*ast.Ident)
		if !ok || identifier.Name != parameters[index] {
			return false
		}
	}

	return true
}

func wrapperCall(statement ast.Stmt) *ast.CallExpr {
	switch typed := statement.(type) {
	case *ast.ReturnStmt:
		if len(typed.Results) != 1 {
			return nil
		}

		call, isCall := typed.Results[0].(*ast.CallExpr)
		if isCall {
			return call
		}
	case *ast.ExprStmt:
		call, isCall := typed.X.(*ast.CallExpr)
		if isCall {
			return call
		}
	default:
	}

	return nil
}

func parameterNames(fields *ast.FieldList) []string {
	if fields == nil {
		return nil
	}

	names := make([]string, 0)

	for _, field := range fields.List {
		for _, name := range field.Names {
			names = append(names, name.Name)
		}
	}

	return names
}

func calledName(expression ast.Expr) string {
	switch typed := expression.(type) {
	case *ast.Ident:
		return typed.Name
	case *ast.SelectorExpr:
		return typed.Sel.Name
	default:
		return ""
	}
}

func newRuleFinding(file source.File, node ast.Node, rule, message string) Finding {
	position := file.FileSet.Position(node.Pos())

	return Finding{
		Rule:     rule,
		Kind:     KindRule,
		Message:  message,
		Path:     file.Path,
		Line:     position.Line,
		EndLine:  file.FileSet.Position(node.End()).Line,
		Lines:    file.Lines(node),
		Position: node.Pos(),
	}
}

func newWrapperFinding(file source.File, function *ast.FuncDecl) Finding {
	finding := newRuleFinding(
		file,
		function,
		ruleTrivialWrapper,
		function.Name.Name+" only forwards its arguments to another function",
	)
	finding.Kind = KindWrapper

	return finding
}
