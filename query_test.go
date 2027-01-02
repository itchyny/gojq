package gojq_test

import (
	"context"
	"fmt"
	"log"
	"os"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/itchyny/gojq"
)

func ExampleQuery_Run() {
	query, err := gojq.Parse(".foo | ..")
	if err != nil {
		log.Fatalln(err)
	}
	input := map[string]any{"foo": []any{1, 2, 3}}
	iter := query.Run(input)
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if err, ok := v.(error); ok {
			log.Fatalln(err)
		}
		fmt.Printf("%#v\n", v)
	}

	// Output:
	// []interface {}{1, 2, 3}
	// 1
	// 2
	// 3
}

func ExampleQuery_RunWithContext() {
	query, err := gojq.Parse("def f: f; f, f")
	if err != nil {
		log.Fatalln(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	iter := query.RunWithContext(ctx, nil)
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if err, ok := v.(error); ok {
			fmt.Println(err)
			continue
		}
		_ = v
	}

	// Output:
	// context deadline exceeded
}

func TestQueryRun_Concurrently(t *testing.T) {
	query, err := gojq.Parse(".foo")
	if err != nil {
		t.Fatal(err)
	}
	v := map[string]any{"foo": 1}
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			iter := query.Run(v)
			for {
				_, ok := iter.Next()
				if !ok {
					break
				}
			}
		}()
	}
	wg.Wait()
}

func TestQueryRun_Errors(t *testing.T) {
	query, err := gojq.Parse(".[] | error")
	if err != nil {
		t.Fatal(err)
	}
	iter := query.Run([]any{0, 1, 2, 3, 4})
	n := 0
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if err, ok := v.(error); ok {
			if expected := "error: " + strconv.Itoa(n); err.Error() != expected {
				t.Errorf("expected: %v, got: %v", expected, err)
			}
		} else {
			t.Errorf("should emit an error but got: %v", v)
		}
		n++
	}
	if expected := 5; n != expected {
		t.Errorf("expected: %v, got: %v", expected, n)
	}
}

func TestQueryRun_Halt(t *testing.T) {
	query, err := gojq.Parse("0, halt, 1")
	if err != nil {
		t.Fatal(err)
	}
	iter := query.Run(nil)
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if err, ok := v.(error); ok {
			if _, ok := err.(*gojq.HaltError); ok {
				break
			}
			t.Errorf("should emit a halt error but got: %v", err)
		} else if expected := 0; v != expected {
			t.Errorf("expected: %#v, got: %#v", expected, v)
		}
	}
}

func TestQueryRun_HaltError(t *testing.T) {
	query, err := gojq.Parse(".[] | halt_error")
	if err != nil {
		t.Fatal(err)
	}
	iter := query.Run([]any{"foo", "bar", "baz"})
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if err, ok := v.(error); ok {
			if _, ok := err.(*gojq.HaltError); ok {
				if expected := "halt error: foo"; err.Error() != expected {
					t.Errorf("expected: %v, got: %v", expected, err)
				}
				break
			}
			t.Errorf("should emit a halt error but got: %v", err)
		} else {
			t.Errorf("should emit an error but got: %v", v)
		}
	}
}

func TestQueryRun_ObjectError(t *testing.T) {
	query, err := gojq.Parse(".[] | {(.): 1}")
	if err != nil {
		t.Fatal(err)
	}
	iter := query.Run([]any{0, "x", []any{}})
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if err, ok := v.(error); ok {
			expected := "expected a string for object key but got"
			if !strings.Contains(err.Error(), expected) {
				t.Errorf("expected: %v, got: %v", expected, err)
			}
		} else if expected := map[string]any{"x": 1}; !reflect.DeepEqual(v, expected) {
			t.Errorf("expected: %v, got: %v", expected, v)
		}
	}
}

func TestQueryRun_IndexError(t *testing.T) {
	query, err := gojq.Parse(".foo")
	if err != nil {
		t.Fatal(err)
	}
	iter := query.Run([]any{0})
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if err, ok := v.(error); ok {
			expected := "expected an object but got: array ([0])"
			if !strings.Contains(err.Error(), expected) {
				t.Errorf("expected: %v, got: %v", expected, err)
			}
		} else {
			t.Errorf("should emit an error but got: %v", v)
		}
	}
}

func TestQueryRun_InvalidPathError(t *testing.T) {
	query, err := gojq.Parse(". + 1, path(. + 1)")
	if err != nil {
		t.Fatal(err)
	}
	iter := query.Run(0)
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if err, ok := v.(error); ok {
			if expected := "invalid path against: number (1)"; err.Error() != expected {
				t.Errorf("expected: %v, got: %v", expected, err)
			}
		} else if expected := 1; !reflect.DeepEqual(v, expected) {
			t.Errorf("expected: %v, got: %v", expected, v)
		}
	}
}

func TestQueryRun_InvalidPathIterError(t *testing.T) {
	for _, tc := range []struct {
		query    string
		expected string
	}{
		{"path([][])", "invalid path on iterating against: array ([])"},
		{"path([1][])", "invalid path on iterating against: array ([1])"},
		{"path({}[])", "invalid path on iterating against: object ({})"},
		{`path({"a":1}[])`, `invalid path on iterating against: object ({"a":1})`},
	} {
		query, err := gojq.Parse(tc.query)
		if err != nil {
			t.Fatal(err)
		}
		iter := query.Run(0)
		n := 0
		for {
			v, ok := iter.Next()
			if !ok {
				break
			}
			if err, ok := v.(error); ok {
				if err.Error() != tc.expected {
					t.Errorf("expected: %v, got: %v", tc.expected, err)
				}
			} else {
				t.Errorf("should emit an error but got: %v", v)
			}
			n++
		}
		if expected := 1; n != expected {
			t.Errorf("expected: %v, got: %v", expected, n)
		}
	}
}

func TestQueryRun_IteratorError(t *testing.T) {
	query, err := gojq.Parse(".[]")
	if err != nil {
		t.Fatal(err)
	}
	iter := query.Run(nil)
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if err, ok := v.(error); ok {
			if expected := "cannot iterate over: null"; err.Error() != expected {
				t.Errorf("expected: %v, got: %v", expected, err)
			}
		} else {
			t.Errorf("should emit an error but got: %v", v)
		}
	}
}

func TestQueryRun_Strings(t *testing.T) {
	query, err := gojq.Parse(
		"[\"\x00\\\\\", \"\x1f\\\"\", \"\n\\n\n\\(\"\\n\")\n\\n\", " +
			"\"\\/\", \"\x7f\", \"\x80\", \"\\ud83d\\ude04\" | explode[]]",
	)
	if err != nil {
		t.Fatal(err)
	}
	iter := query.Run(nil)
	for {
		v, ok := iter.Next()
		if !ok {
			break
		}
		if err, ok := v.(error); ok {
			t.Fatal(err)
		}
		if expected := []any{
			0x00, int('\\'), 0x1f, int('"'), int('\n'), int('\n'), int('\n'),
			int('\n'), int('\n'), int('\n'), int('/'), 0x7f, 0xfffd, 128516,
		}; !reflect.DeepEqual(v, expected) {
			t.Errorf("expected: %v, got: %v", expected, v)
		}
	}
}

func TestQueryRun_Input(t *testing.T) {
	query, err := gojq.Parse("input")
	if err != nil {
		t.Fatal(err)
	}
	iter := query.Run(nil)
	v, ok := iter.Next()
	if !ok {
		t.Fatal("should emit an error but got no output")
	}
	if err, ok := v.(error); ok {
		if expected := "input(s)/0 is not allowed"; err.Error() != expected {
			t.Errorf("expected: %v, got: %v", expected, err)
		}
	} else {
		t.Errorf("should emit an error but got: %v", v)
	}
}

func TestQueryRun_AddNilMap(t *testing.T) {
	for _, src := range []string{"add", "add(.[])"} {
		t.Run(src, func(t *testing.T) {
			query, err := gojq.Parse(src)
			if err != nil {
				t.Fatal(err)
			}
			input := []any{map[string]any(nil), map[string]any{"x": 1}}
			v, ok := query.Run(input).Next()
			if expected := map[string]any{"x": 1}; !ok || !reflect.DeepEqual(v, expected) {
				t.Errorf("expected: %#v, got: %#v", expected, v)
			}
		})
	}
}

func TestQueryRun_AddNilSlice(t *testing.T) {
	for _, src := range []string{"add", "add(.[])"} {
		t.Run(src, func(t *testing.T) {
			query, err := gojq.Parse(src)
			if err != nil {
				t.Fatal(err)
			}
			input := []any{[]any(nil)}
			v, ok := query.Run(input).Next()
			if expected := []any{}; !ok || !reflect.DeepEqual(v, expected) {
				t.Errorf("expected: %#v, got: %#v", expected, v)
			}
		})
	}
}

func TestQueryRun_NonNilSlice(t *testing.T) {
	for _, f := range []string{"keys", "map(.)", "to_entries", "arrays",
		"reverse", "flatten", "sort", "sort_by(.)", "group_by(.)", "unique",
		"unique_by(.)", "transpose", "nth(.)", "indices([])", "path(.)"} {
		t.Run(f, func(t *testing.T) {
			query, err := gojq.Parse("[] | " + f)
			if err != nil {
				t.Fatal(err)
			}
			iter := query.Run(nil)
			for {
				v, ok := iter.Next()
				if !ok {
					break
				}
				if err, ok := v.(error); ok {
					t.Fatal(err)
				}
				if expected := []any{}; !reflect.DeepEqual(v, expected) {
					t.Errorf("expected: %#v, got: %#v", expected, v)
				}
			}
		})
	}
}

func TestQueryRun_PathNilSliceMap(t *testing.T) {
	query, err := gojq.Parse("path(., $x)")
	if err != nil {
		t.Fatal(err)
	}
	code, err := gojq.Compile(query, gojq.WithVariables([]string{"$x"}))
	if err != nil {
		t.Fatal(err)
	}
	testCases := []struct {
		input, x any
		expected []any
	}{
		{[]any(nil), map[string]any(nil), []any{[]any{}, "invalid path against: object ({})"}},
		{map[string]any(nil), []any(nil), []any{[]any{}, "invalid path against: array ([])"}},
	}
	for _, tc := range testCases {
		t.Run(fmt.Sprintf("%#v", tc.input), func(t *testing.T) {
			var got []any
			iter := code.Run(tc.input, tc.x)
			for {
				v, ok := iter.Next()
				if !ok {
					break
				}
				if err, ok := v.(error); ok {
					v = err.Error()
				}
				got = append(got, v)
			}
			if !reflect.DeepEqual(got, tc.expected) {
				t.Errorf("expected: %#v, got: %#v", tc.expected, got)
			}
		})
	}
}

func TestQueryRun_DeleteNilSliceMap(t *testing.T) {
	testCases := []struct {
		input    any
		src      string
		expected string
	}{
		{[]any(nil), "del(.[0])", "[]"},
		{[]any(nil), "del(.[-1])", "[]"},
		{[]any(nil), "del(.[0:2])", "[]"},
		{[]any(nil), "delpaths([[0], [1, 2]])", "[]"},
		{map[string]any(nil), "del(.x)", "{}"},
		{map[string]any(nil), "del(.x.y)", "{}"},
		{map[string]any{"x": []any(nil)}, "del(.x[0])", `{"x":[]}`},
		{map[string]any{"x": map[string]any(nil)}, ".x.y |= empty", `{"x":{}}`},
	}
	for _, tc := range testCases {
		t.Run(fmt.Sprintf("%#v | %s", tc.input, tc.src), func(t *testing.T) {
			query, err := gojq.Parse(tc.src + " | tojson")
			if err != nil {
				t.Fatal(err)
			}
			v, ok := query.Run(tc.input).Next()
			if !ok || v != tc.expected {
				t.Errorf("expected: %#v, got: %#v", tc.expected, v)
			}
		})
	}
}

func TestQueryRun_Race(t *testing.T) {
	query, err := gojq.Parse("range(10)")
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			iter := query.Run(nil)
			n := 0
			for {
				got, ok := iter.Next()
				if !ok {
					break
				}
				if got != n {
					t.Errorf("expected: %v, got: %v", n, got)
				}
				n++
			}
			if expected := 10; n != expected {
				t.Errorf("expected: %v, got: %v", expected, n)
			}
		}()
	}
	wg.Wait()
}

func TestQueryString(t *testing.T) {
	cnt, err := os.ReadFile("builtin.jq")
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{
		string(cnt),
		`module { a: null, "b": [true, false, 1.5, "c"], c: {} };
import "a" as a { search: "./" };
import "b" as $b;
include "c" { d: [] };
.`,
		`import "" as m; m::value`,
		`import "" as $data; $data`,
		`include ""; .`,
		`. as [$a, {$b, c: $c, "d": $d, (.e): $e, $f: [$g]}] ?// $h | $a`,
		`. as {"a\(.b)c": $d} | $d`,
		`"a\(.b)c\("d\(.e)f")g", @base64 "a\(.b)c", @json`,
		`. as {@base64 "a\(.b)c": $d, @text "e": $f} | $d`,
		`.@base64 "a\(.b)c".@text "d" | .e.@json "f\(.g)"?`,
		`{@base64 "a\(.b)c": 1, @text "d", @json "e\(.f)"}`,
		`.a."b".["c"]."d\(.e)f", . .a, 0 .a, ..[]`,
		`{a: 1, "b": 2, "c\(.d)e": 3, (.f): 4, $g, h}`,
	} {
		q, err := gojq.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		r, err := gojq.Parse(q.String())
		if err != nil {
			t.Errorf("failed to parse the query string: %v\n%v", err, q)
			continue
		}
		if !reflect.DeepEqual(q, r) {
			t.Errorf("query string round trip mismatch:\noriginal:\n%v\nreparsed:\n%v", q, r)
		}
	}
}

func BenchmarkRun(b *testing.B) {
	query, err := gojq.Parse("range(1000)")
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		iter := query.Run(nil)
		for {
			_, ok := iter.Next()
			if !ok {
				break
			}
		}
	}
}

func TestArrayIndices(t *testing.T) {
	query, err := gojq.Parse("[indices([1, 1]), index([1, 1]), rindex([1, 1]), indices([[2]])]")
	if err != nil {
		t.Fatal(err)
	}
	input := []any{1, 1.0, 1, []any{2.0}}
	want := []any{[]any{0, 1}, 0, 1, []any{3}}
	if got, ok := query.Run(input).Next(); !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}

func BenchmarkArrayIndex(b *testing.B) {
	input := make([]any, 4096)
	for i := range input {
		input[i] = i
	}
	for _, src := range []string{"index(4095)", "rindex(0)", "indices([2048, 2049])"} {
		b.Run(src, func(b *testing.B) {
			query, err := gojq.Parse(src)
			if err != nil {
				b.Fatal(err)
			}
			code, err := gojq.Compile(query)
			if err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				code.Run(input).Next()
			}
		})
	}
}

func BenchmarkStringIndex(b *testing.B) {
	input := strings.Repeat("ab日😀", 4096)
	for _, src := range []string{".[0]", ".[-1]", ".[8192]"} {
		b.Run(src, func(b *testing.B) {
			query, err := gojq.Parse(src)
			if err != nil {
				b.Fatal(err)
			}
			code, err := gojq.Compile(query)
			if err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				code.Run(input).Next()
			}
		})
	}
}

func BenchmarkSplit(b *testing.B) {
	input := strings.Repeat("ab日😀,", 4096)
	for _, src := range []string{`split(",")`, `split("")`, `split(":")`} {
		b.Run(src, func(b *testing.B) {
			query, err := gojq.Parse(src)
			if err != nil {
				b.Fatal(err)
			}
			code, err := gojq.Compile(query)
			if err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				code.Run(input).Next()
			}
		})
	}
}

func BenchmarkMatch(b *testing.B) {
	query, err := gojq.Parse(`[match("<"; "g")]`)
	if err != nil {
		b.Fatal(err)
	}
	input := strings.Repeat("<a>é ", 8000)
	for b.Loop() {
		iter := query.Run(input)
		for {
			_, ok := iter.Next()
			if !ok {
				break
			}
		}
	}
}

func BenchmarkParse(b *testing.B) {
	cnt, err := os.ReadFile("builtin.jq")
	if err != nil {
		b.Fatal(err)
	}
	src := string(cnt)
	for b.Loop() {
		_, err := gojq.Parse(src)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func FuzzQueryRun(f *testing.F) {
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 16 {
			t.SkipNow()
		}
		q, err := gojq.Parse(src)
		if err != nil {
			t.SkipNow()
		}
		code, err := gojq.Compile(q)
		if err != nil {
			t.SkipNow()
		}
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		t.Cleanup(cancel)
		iter := code.RunWithContext(ctx, nil)
		for {
			if _, ok := iter.Next(); !ok {
				break
			}
		}
	})
}
