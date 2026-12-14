package main

import (
	"fmt"
	"os"

	"github.com/relspeek-com/granitedb/indexedStore"
	"github.com/relspeek-com/granitedb/query"
	"github.com/relspeek-com/granitedb/store"
)

func main() {
	if err := indexedStoreSmokeTest(); err != nil {
		fmt.Println("smoke test failed:", err)
		os.Exit(1)
	}
}

func indexedStoreSmokeTest() error {
	dir, err := os.MkdirTemp("", "granitedb-indexedstore-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)

	graphStore, err := indexedStore.New(dir)
	if err != nil {
		return fmt.Errorf("NewStorage: %w", err)
	}
	w, _ := graphStore.Write()
	fmt.Println("NewStorage succeeded")

	if err := w.RegisterNodeLabel("Person", query.TypeString); err != nil {
		return fmt.Errorf("RegisterNodeLabel Person: %w", err)
	}
	if err := w.RegisterNodeLabel("Age", query.TypeInt64); err != nil {
		return fmt.Errorf("RegisterNodeLabel Age: %w", err)
	}
	if err := w.RegisterEdgeLabel("KNOWS"); err != nil {
		return fmt.Errorf("RegisterEdgeLabel KNOWS: %w", err)
	}

	nodeIDs, inserted, err := w.AddNodes(
		store.NodeInput{Label: "Person", Value: query.Val("Alice")},
		store.NodeInput{Label: "Person", Value: query.Val("Bob")},
		store.NodeInput{Label: "Age", Value: query.Val(int64(30))},
		store.NodeInput{Label: "Age", Value: query.Val(int64(40))},
	)
	if err != nil {
		return fmt.Errorf("AddNodes: %w", err)
	}
	fmt.Printf("AddNodes inserted=%d ids=%v\n", inserted, nodeIDs)

	edgeIDs, insertedEdges, err := w.AddEdges(
		store.EdgeInput{Label: "KNOWS", From: nodeIDs[0], To: nodeIDs[1]},
		store.EdgeInput{Label: "KNOWS", From: nodeIDs[1], To: nodeIDs[0]},
	)
	if err != nil {
		return fmt.Errorf("AddEdges: %w", err)
	}
	fmt.Printf("AddEdges inserted=%d ids=%v\n", insertedEdges, edgeIDs)

	alice, ok, err := w.LookupNode("Person", query.Val("Alice"))
	if err != nil {
		return fmt.Errorf("LookupNode: %w", err)
	}
	if !ok {
		return fmt.Errorf("LookupNode: alice not found")
	}
	fmt.Printf("LookupNode Alice: %+v\n", alice)

	allNodes, err := w.AllNodes()
	if err != nil {
		return fmt.Errorf("AllNodes: %w", err)
	}
	nodes, err := collectStream(allNodes)
	if err != nil {
		return fmt.Errorf("AllNodes: %w", err)
	}
	fmt.Printf("AllNodes: %+v\n", nodes)

	personScan, err := w.ScanNodes("Person")
	if err != nil {
		return fmt.Errorf("ScanNodes: %w", err)
	}
	persons, err := collectStream(personScan)
	if err != nil {
		return fmt.Errorf("ScanNodes: %w", err)
	}
	fmt.Printf("ScanNodes(Person): %+v\n", persons)

	olderScan, err := w.RangeNodes("Age", query.ValueComparisonGt, query.Val(int64(35)))
	if err != nil {
		return fmt.Errorf("RangeNodes: %w", err)
	}
	older, err := collectStream(olderScan)
	if err != nil {
		return fmt.Errorf("RangeNodes: %w", err)
	}
	fmt.Printf("RangeNodes(Age > 35): %+v\n", older)

	allEdges, err := w.AllEdges()
	if err != nil {
		return fmt.Errorf("AllEdges: %w", err)
	}
	edges, err := collectStream(allEdges)
	if err != nil {
		return fmt.Errorf("AllEdges: %w", err)
	}
	fmt.Printf("AllEdges: %+v\n", edges)

	scannedEdgesStream, err := w.ScanEdges("KNOWS")
	if err != nil {
		return fmt.Errorf("ScanEdges: %w", err)
	}
	scannedEdges, err := collectStream(scannedEdgesStream)
	if err != nil {
		return fmt.Errorf("ScanEdges: %w", err)
	}
	fmt.Printf("ScanEdges(KNOWS): %+v\n", scannedEdges)

	edge, ok, err := w.LookupEdge("KNOWS", nodeIDs[0], nodeIDs[1])
	if err != nil {
		return fmt.Errorf("LookupEdge: %w", err)
	}
	if !ok {
		return fmt.Errorf("LookupEdge: edge not found")
	}
	fmt.Printf("LookupEdge Alice->Bob: %+v\n", edge)

	outAllStream, err := w.ExpandOut("Person", alice.ID)
	if err != nil {
		return fmt.Errorf("ExpandOutAll: %w", err)
	}
	outAll, err := collectStream(outAllStream)
	if err != nil {
		return fmt.Errorf("ExpandOutAll: %w", err)
	}
	fmt.Printf("ExpandOutAll(Alice): %+v\n", outAll)

	outTypedStream, err := w.ExpandOut("KNOWS", alice.ID)
	if err != nil {
		return fmt.Errorf("ExpandOut: %w", err)
	}
	outTyped, err := collectStream(outTypedStream)
	if err != nil {
		return fmt.Errorf("ExpandOut: %w", err)
	}
	fmt.Printf("ExpandOut(KNOWS, Alice): %+v\n", outTyped)

	inTypedStream, err := w.ExpandIn("KNOWS", nodeIDs[1])
	if err != nil {
		return fmt.Errorf("ExpandIn: %w", err)
	}
	inTyped, err := collectStream(inTypedStream)
	if err != nil {
		return fmt.Errorf("ExpandIn: %w", err)
	}
	fmt.Printf("ExpandIn(KNOWS, Bob): %+v\n", inTyped)

	if _, err := w.DeleteEdges(edgeIDs[0]); err != nil {
		return fmt.Errorf("DeleteEdges: %w", err)
	}
	fmt.Println("DeleteEdges succeeded")

	if _, err := w.DeleteNodes(nodeIDs[2]); err != nil {
		return fmt.Errorf("DeleteNodes: %w", err)
	}
	fmt.Println("DeleteNodes succeeded")

	remainingNodesStream, err := w.AllNodes()
	if err != nil {
		return fmt.Errorf("AllNodes after delete: %w", err)
	}
	remainingNodes, err := collectStream(remainingNodesStream)
	if err != nil {
		return fmt.Errorf("AllNodes after delete: %w", err)
	}
	fmt.Printf("Remaining nodes: %+v\n", remainingNodes)

	remainingEdgesStream, err := w.AllEdges()
	if err != nil {
		return fmt.Errorf("AllEdges after delete: %w", err)
	}
	remainingEdges, err := collectStream(remainingEdgesStream)
	if err != nil {
		return fmt.Errorf("AllEdges after delete: %w", err)
	}
	fmt.Printf("Remaining edges: %+v\n", remainingEdges)

	return nil
}

func collectStream[T any](p streamProducer[T]) ([]T, error) {
	if p == nil {
		return nil, nil
	}
	return p.Collect()
}

type streamProducer[T any] interface {
	Collect() ([]T, error)
}
