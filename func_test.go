package gojq_test

import (
	"math"
	"testing"

	"github.com/itchyny/gojq"
)

func TestRangeNaN(t *testing.T) {
	for _, src := range []string{
		"range(nan; 5)",
		"range(0; nan)",
		"range(0; nan; -1)",
		"range(5; 0; nan)",
		"range(0; 5; nan)",
	} {
		t.Run(src, func(t *testing.T) {
			q, err := gojq.Parse(src)
			if err != nil {
				t.Fatal(err)
			}
			iter := q.Run(nil)
			if v, ok := iter.Next(); ok {
				t.Fatalf("%s yielded %v, expected empty", src, v)
			}
		})
	}

	t.Run("range(-infinite; 0; infinite)", func(t *testing.T) {
		q, err := gojq.Parse("range(-infinite; 0; infinite)")
		if err != nil {
			t.Fatal(err)
		}
		iter := q.Run(nil)
		v, ok := iter.Next()
		if !ok {
			t.Fatal("expected first value -Inf")
		}
		if f, ok := v.(float64); !ok || !math.IsInf(f, -1) {
			t.Fatalf("first value = %v, expected -Inf", v)
		}
		if v, ok := iter.Next(); ok {
			t.Fatalf("expected termination after -Inf + Inf = NaN, got %v", v)
		}
	})

	t.Run("type check preserved with NaN", func(t *testing.T) {
		q, err := gojq.Parse(`range(nan; 1; "bad")`)
		if err != nil {
			t.Fatal(err)
		}
		iter := q.Run(nil)
		v, ok := iter.Next()
		if !ok {
			t.Fatal("expected type error")
		}
		if _, ok := v.(error); !ok {
			t.Fatalf("got %v, expected error", v)
		}
	})
}
