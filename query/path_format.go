package query

import (
	"fmt"
	"strings"
)

// FormatPathExpr renders a path expression for query and plan diagnostics.
func FormatPathExpr(path PathExpr) string {
	switch typed := path.(type) {
	case EdgeStep:
		return string(typed.Label)
	case Through:
		return fmt.Sprintf("%s through %s", typed.EdgeLabel, typed.NodeLabel)
	case PathSeq:
		parts := make([]string, 0, len(typed.Steps))
		for _, step := range typed.Steps {
			parts = append(parts, FormatPathExpr(step))
		}
		return strings.Join(parts, " then ")
	case PathAlt:
		parts := make([]string, 0, len(typed.Options))
		for _, option := range typed.Options {
			parts = append(parts, FormatPathExpr(option))
		}
		return "(" + strings.Join(parts, " | ") + ")"
	case PathRepeat:
		inner := parenthesizedPathExpr(typed.Inner)
		switch {
		case typed.Min == 0 && typed.Max == -1:
			return inner + "*"
		case typed.Min == 1 && typed.Max == -1:
			return inner + "+"
		case typed.Min == typed.Max:
			return fmt.Sprintf("%s{%d}", inner, typed.Min)
		case typed.Max == -1:
			return fmt.Sprintf("%s{%d,}", inner, typed.Min)
		default:
			return fmt.Sprintf("%s{%d,%d}", inner, typed.Min, typed.Max)
		}
	default:
		panic("query path formatting: unsupported path expression")
	}
}

func parenthesizedPathExpr(path PathExpr) string {
	formatted := FormatPathExpr(path)
	switch path.(type) {
	case EdgeStep:
		return formatted
	default:
		return "(" + formatted + ")"
	}
}
