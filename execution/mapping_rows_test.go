package execution

import (
	"testing"

	"github.com/DanielSvub/stream"
)

func TestMappedBindingRowsMapLazily(t *testing.T) {
	input := stream.NewChanneledInput[Binding](2)
	if _, err := input.Write(emptyBinding(), emptyBinding()); err != nil {
		t.Fatal(err)
	}
	input.Close()

	mapped := 0
	rows := newMappedBindingRows(input, func(row Binding) (Binding, error) {
		mapped++
		return row, nil
	})
	if mapped != 0 {
		t.Fatalf("mapped %d rows before consumption", mapped)
	}
	if _, found, err := rows.Get(); err != nil || !found {
		t.Fatalf("first row: found=%v, err=%v", found, err)
	}
	if mapped != 1 {
		t.Fatalf("mapped %d rows after one read", mapped)
	}
	if _, found, err := rows.Get(); err != nil || !found {
		t.Fatalf("second row: found=%v, err=%v", found, err)
	}
	if mapped != 2 {
		t.Fatalf("mapped %d rows after two reads", mapped)
	}
}
