package integration_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/relspeek-com/granitedb"
	"github.com/relspeek-com/granitedb/query"
)

const mermaidExportEnvVar = "GRANITEDB_WRITE_MERMAID"

func TestMermaidExport_Example_Cycle(t *testing.T) {
	if os.Getenv(mermaidExportEnvVar) != "1" {
		t.Skip("set GRANITEDB_WRITE_MERMAID=1 to generate Mermaid artifacts")
	}

	store := newCountingStore()
	ids := mustAddNodes(t, store,
		personNode("a"),
		personNode("b"),
		personNode("c"),
		personNode("d"),
		personNode("e"),
		personNode("f"),
	)
	mustAddEdges(t, store,
		knowsEdge(ids[0], ids[1]),
		knowsEdge(ids[1], ids[2]),
		knowsEdge(ids[2], ids[3]),
		knowsEdge(ids[3], ids[0]),
		knowsEdge(ids[4], ids[5]),
		knowsEdge(ids[5], ids[2]),
		knowsEdge(ids[3], ids[4]),
	)

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)

	cycle := query.Merge(
		query.Edge().From(query.Node().Label("Person").Bind("d")).Label("KNOWS").To(query.Node().Label("Person").Bind("a")).Bind("da"),
		query.Edge().From(query.Node().Label("Person").Bind("a")).Label("KNOWS").To(query.Node().Label("Person").Bind("b")).Bind("ab"),
		query.Edge().From(query.Node().Label("Person").Bind("b")).Label("KNOWS").To(query.Node().Label("Person").Value(query.Val("c"))).Bind("bc"),
		query.Edge().From(query.Node().Label("Person").Value(query.Val("c"))).Label("KNOWS").To(query.Node().Label("Person").Bind("d")).Bind("cd"),
	)
	relation, err := session.Query(query.Match(cycle))
	if err != nil {
		t.Fatalf("expected cycle query to succeed, got %v", err)
	}

	storeDiagram, err := granitedb.RenderStoreMermaid(store)
	if err != nil {
		t.Fatalf("expected store Mermaid export to succeed, got %v", err)
	}
	resultDiagrams, err := granitedb.RenderStoreOverlayRowsMermaid(store, relation)
	if err != nil {
		t.Fatalf("expected per-result store Mermaid export to succeed, got %v", err)
	}

	outDir := filepath.Join("testdata", "mermaid")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("expected Mermaid output directory creation to succeed, got %v", err)
	}
	staleRows, err := filepath.Glob(filepath.Join(outDir, "cycle-*.mmd"))
	if err != nil {
		t.Fatalf("expected Mermaid output glob to succeed, got %v", err)
	}
	for _, filePath := range staleRows {
		if err := os.Remove(filePath); err != nil && !os.IsNotExist(err) {
			t.Fatalf("expected stale Mermaid cleanup to succeed, got %v", err)
		}
	}
	if err := os.WriteFile(filepath.Join(outDir, "cycle-store.mmd"), []byte(storeDiagram), 0o644); err != nil {
		t.Fatalf("expected store Mermaid write to succeed, got %v", err)
	}
	for i, diagram := range resultDiagrams {
		filePath := filepath.Join(outDir, mermaidResultFileName(i))
		if err := os.WriteFile(filePath, []byte(diagram), 0o644); err != nil {
			t.Fatalf("expected result Mermaid write to succeed, got %v", err)
		}
	}

	t.Logf("wrote Mermaid graphs to %s", outDir)
}

func mermaidResultFileName(index int) string {
	return fmt.Sprintf("cycle-result-%02d.mmd", index+1)
}

func TestMermaidExport_PathOverlay_HighlightsBoundPathEdges(t *testing.T) {
	store := newCountingStore()
	ids := mustAddNodes(t, store, personNode("alice"), personNode("bob"), personNode("carol"))
	mustAddEdges(t, store, knowsEdge(ids[0], ids[1]), knowsEdge(ids[1], ids[2]))

	session := granitedb.NewSession(store)
	session.RegisterLabel("Person", query.TypeString)
	if err := session.RegisterEdgeLabel("KNOWS"); err != nil {
		t.Fatalf("RegisterEdgeLabel(KNOWS): %v", err)
	}

	pattern := query.Merge(
		query.Path().From(query.Node().Label("Person").Value(query.Val("alice"))).To(query.Node().Label("Person").Bind("friend")).Via(query.Times(query.Step("KNOWS"), 2, 2)).Bind("path"),
	)
	relation, err := session.Query(query.Match(pattern))
	if err != nil {
		t.Fatalf("expected path query to succeed, got %v", err)
	}
	diagrams, err := granitedb.RenderStoreOverlayRowsMermaid(store, relation)
	if err != nil {
		t.Fatalf("expected path overlay rendering to succeed, got %v", err)
	}
	if len(diagrams) != 1 {
		t.Fatalf("expected one path overlay diagram, got %d", len(diagrams))
	}
	if !strings.Contains(diagrams[0], "$path") {
		t.Fatalf("expected path variable annotation in overlay, got %q", diagrams[0])
	}
	if !strings.Contains(diagrams[0], "Person: carol") || !strings.Contains(diagrams[0], "$friend") {
		t.Fatalf("expected destination node annotation in overlay, got %q", diagrams[0])
	}
}
