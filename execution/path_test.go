package execution

import (
	"strings"
	"testing"

	"github.com/relspeek-com/granitedb/query"
)

func TestPathSeqIndexesRejectsUnsupportedDirection(t *testing.T) {
	_, err := pathSeqIndexes([]query.PathExpr{query.Step("KNOWS")}, edgeExpandDirection(99))
	if err == nil {
		t.Fatal("expected unsupported direction error")
	}
	if !strings.Contains(err.Error(), "unsupported edge expand direction 99") {
		t.Fatalf("expected unsupported direction error, got %q", err)
	}
}

func TestPopPathRepeatFrameRejectsUnsupportedTraversal(t *testing.T) {
	frames := []pathRepeatFrame{{Count: 1}}
	_, err := popPathRepeatFrame(&frames, query.PathTraversalType(99))
	if err == nil {
		t.Fatal("expected unsupported traversal error")
	}
	if !strings.Contains(err.Error(), "unsupported path traversal type 99") {
		t.Fatalf("expected unsupported traversal error, got %q", err)
	}
}
