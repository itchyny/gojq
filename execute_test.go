package gojq_test

import (
	"reflect"
	"testing"

	"github.com/itchyny/gojq"
)

func TestPathIntactNilTypes(t *testing.T) {
	q, err := gojq.Parse("path($x)")
	if err != nil {
		t.Fatal(err)
	}
	code, err := gojq.Compile(q, gojq.WithVariables([]string{"$x"}))
	if err != nil {
		t.Fatal(err)
	}

	testCases := []struct {
		name  string
		input any
		arg   any
		err   string
	}{
		{
			name:  "nil slice input with nil map variable",
			input: []any(nil),
			arg:   map[string]any(nil),
			err:   "invalid path against: object ({})",
		},
		{
			name:  "nil map input with nil slice variable",
			input: map[string]any(nil),
			arg:   []any(nil),
			err:   "invalid path against: array ([])",
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			iter := code.Run(tc.input, tc.arg)
			v, ok := iter.Next()
			if !ok {
				t.Fatal("expected error, got no value")
			}
			err, ok := v.(error)
			if !ok {
				t.Fatalf("expected error, got %#v", v)
			}
			if err.Error() != tc.err {
				t.Errorf("got error %q, expected %q", err.Error(), tc.err)
			}
			if v, ok := iter.Next(); ok {
				t.Errorf("unexpected extra value: %#v", v)
			}
		})
	}

	qIdentity, err := gojq.Parse("path(.)")
	if err != nil {
		t.Fatal(err)
	}
	codeIdentity, err := gojq.Compile(qIdentity)
	if err != nil {
		t.Fatal(err)
	}
	for _, input := range []any{[]any(nil), map[string]any(nil)} {
		iter := codeIdentity.Run(input)
		v, ok := iter.Next()
		if !ok {
			t.Fatalf("expected path for %#v, got no value", input)
		}
		if !reflect.DeepEqual(v, []any{}) {
			t.Errorf("for %#v: got %#v, expected []any{}", input, v)
		}
	}
}
