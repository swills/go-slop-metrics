package verbosity

import (
	"regexp"
	"strings"

	"github.com/swills/go-slop-metrics/internal/source"
)

var ignorePattern = regexp.MustCompile(`slopmetrics:ignore\[([^]]+)]`)

type ignoreDirective struct {
	rules map[string]struct{}
	line  int
}

func filterIgnored(files []source.File, findings []Finding) []Finding {
	directives := make(map[string][]ignoreDirective)
	for _, file := range files {
		directives[file.Path] = fileIgnoreDirectives(file)
	}

	filtered := make([]Finding, 0, len(findings))
	for _, finding := range findings {
		if !isIgnored(&finding, directives[finding.Path]) {
			filtered = append(filtered, finding)
		}
	}

	return filtered
}

func fileIgnoreDirectives(file source.File) []ignoreDirective {
	directives := make([]ignoreDirective, 0)

	for _, group := range file.AST.Comments {
		for _, comment := range group.List {
			matches := ignorePattern.FindStringSubmatch(comment.Text)
			if len(matches) != 2 {
				continue
			}

			rules := make(map[string]struct{})
			for rule := range strings.SplitSeq(matches[1], ",") {
				rules[strings.TrimSpace(rule)] = struct{}{}
			}

			directives = append(directives, ignoreDirective{
				rules: rules,
				line:  file.FileSet.Position(comment.Pos()).Line,
			})
		}
	}

	return directives
}

func isIgnored(finding *Finding, directives []ignoreDirective) bool {
	for _, directive := range directives {
		if directive.line != finding.Line-1 &&
			(directive.line < finding.Line || directive.line > finding.EndLine) {
			continue
		}

		if _, all := directive.rules["all"]; all {
			return true
		}

		if _, matched := directive.rules[finding.Rule]; matched {
			return true
		}
	}

	return false
}
