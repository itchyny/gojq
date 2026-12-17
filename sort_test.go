package gojq_test

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"

	"github.com/itchyny/gojq"
)

func TestSortKeepsInputAndStableOrder(t *testing.T) {
	q, err := gojq.Parse("sort")
	if err != nil {
		t.Fatal(err)
	}
	// The integer and floating-point representations compare equal in jq.
	input := []any{3, float64(2), 1, 2}
	original := slices.Clone(input)
	got, ok := q.Run(input).Next()
	if !ok || !reflect.DeepEqual(got, []any{1, float64(2), 2, 3}) {
		t.Fatalf("sort result: %#v", got)
	}
	if !reflect.DeepEqual(input, original) {
		t.Errorf("sort mutated input: %#v", input)
	}
}

func BenchmarkSortNumbers(b *testing.B) {
	q, err := gojq.Parse("sort")
	if err != nil {
		b.Fatal(err)
	}
	code, err := gojq.Compile(q)
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		n    int
	}{{"small", 32}, {"large", 4096}} {
		b.Run(tc.name, func(b *testing.B) {
			input := make([]any, tc.n)
			r := rand.New(rand.NewPCG(1, 2))
			for i := range input {
				input[i] = r.IntN(tc.n)
			}
			b.ReportAllocs()
			for b.Loop() {
				code.Run(input).Next()
			}
		})
	}
}
