package main

import "testing"

func TestGenerateQueryExamples(t *testing.T) {
	if err := run(t.TempDir()); err != nil {
		t.Fatal(err)
	}
}
