package gojq

import (
	"fmt"
	"strings"
	"sync"
	"testing"
)

// setMaxAlloc sets the limit for the duration of the test.
func setMaxAlloc(t *testing.T, n int64) {
	t.Helper()
	old := MaxAlloc
	t.Cleanup(func() { MaxAlloc = old })
	MaxAlloc = n
}

// firstResult returns the first result of src.
func firstResult(t *testing.T, src string, in any, options ...CompilerOption) any {
	t.Helper()
	query, err := Parse(src)
	if err != nil {
		t.Fatalf("Parse(%q): %s", src, err)
	}
	code, err := Compile(query, options...)
	if err != nil {
		t.Fatalf("Compile(%q): %s", src, err)
	}
	v, ok := code.Run(in).Next()
	if !ok {
		t.Errorf("%.80q: no result", src)
	}
	return v
}

// checkLimit checks for the limit error, which setpath and others wrap.
func checkLimit(t *testing.T, src string, v any) {
	t.Helper()
	if err, ok := v.(error); !ok || !strings.Contains(err.Error(), "allocation exceeds") {
		t.Errorf("%.80q: expected an allocation error, got %T", src, v)
	}
}

func repeatValue(n int, f func(i int) any) []any {
	xs := make([]any, n)
	for i := range xs {
		xs[i] = f(i)
	}
	return xs
}

func nestValue(n int, f func(v any) any) any {
	var v any = 0.0
	for range n {
		v = f(v)
	}
	return v
}

func TestMaxAllocExceeded(t *testing.T) {
	// All inputs are owned by the caller and not charged.
	number := func(i int) any { return float64(i) }
	array := repeatValue(1000000, number)
	object := make(map[string]any, 400000)
	for i := range 400000 {
		object[fmt.Sprint(i)] = float64(i)
	}
	deepArray := nestValue(500000, func(v any) any { return []any{v} })
	deepObject := nestValue(500000, func(v any) any { return map[string]any{"a": v} })
	sharedString, sharedArray := strings.Repeat("a", 200000), array[:50000]
	invalid := "\xff" + strings.Repeat("hello world ", 400000)
	control := strings.Repeat("\x01", 2<<20)
	date := strings.Repeat("2024", 2000000)

	var binds strings.Builder
	for i := range 40 {
		fmt.Fprintf(&binds, ". as $a%d | ", i)
	}
	objectDAG := `reduce range(35) as $_ (1; {a: ., b: .})`
	arrayDAG := `reduce range(35) as $_ ([1]; [., .])`
	bigint := `(reduce range(22) as $x (2; . * .))`

	type testCase struct {
		src string
		in  any
	}
	for _, group := range []struct {
		name  string
		limit int64
		cases []testCase
	}{
		{"growing values", 4 << 20, []testCase{
			{`"xx"` + strings.Repeat(" | . + .", 30), nil},
			{`reduce range(60) as $i ("xx"; . + .)`, nil},
			{"." + strings.Repeat(" | (. * .)", 30), 3},                  // big integer
			{`reduce range(30000) as $i (0; {($i | tostring): .})`, nil}, // fixed cost of a map
		}},
		{"array slots", 4 << 20, []testCase{
			{`[range(100000000)]`, nil},
			{`[range(1000000)]`, nil},
			{`[range(2000000)] | length`, nil},
			{`[range(1000000) | tostring]`, nil},
			{`[range(1000000) | tostring] | add`, nil},
		}},
		{"interpreter stacks", 4 << 20, []testCase{
			{`def f: [f]; f`, nil},
			{"def f: " + binds.String() + "[f]; f", "x"},
			{"def f($a;$b;$c;$d;$e;$f;$g;$h): f(.;.;.;.;.;.;.;.); f(.;.;.;.;.;.;.;.)", "x"},
		}},
		{"error is caught", 4 << 20, []testCase{ // the budget is not reset
			{`try [range(1000000)] catch "caught" | [range(1000000)] | length`, nil},
			{`(([range(1000000)] | length) // 999) | . + ([range(1000000)] | length)`, nil},
			{`reduce range(1000) as $_ (0; . + (([range(1000000)] | length)? // 0))`, nil},
		}},
		{"result as large as the input", 1 << 20, []testCase{
			{`explode`, strings.Repeat("a", 1<<20)},
			{`. / ""`, strings.Repeat("a", 1<<20)},
			{`split("")`, strings.Repeat("a", 1<<20)},
			{`reverse`, array},
			{`sort`, array},
			{`unique`, array},
		}},
		{"arrays", 4 << 20, []testCase{
			{`.[] | select(false)`, array},
			{`transpose`, []any{array, array}},
			{`. - [1]`, array},
			{`.[0:1] = [9]`, array},
			{`indices(1)`, repeatValue(1000000, func(int) any { return 1.0 })},
			{`implode`, repeatValue(2000000, func(int) any { return float64(0x10000) })},
			{`flatten`, repeatValue(20, func(int) any { return array[:20000] })},
		}},
		{"objects", 4 << 20, []testCase{
			{`keys`, object},
			{`to_entries`, object},
			{`add`, object},
			{`flatten`, object},
			{`.[] | select(false)`, object},
			{`. + .`, object},
			{`. * .`, object},
			{`. * {"new": 1}`, object},
			{`tojson`, object},
			{`.new = 1`, object},
			{`del(.["300000"])`, object},
			{`add`, []any{object, map[string]any{"z": 1.0}}},
		}},
		{"add shared elements", 4 << 20, []testCase{
			{`add | length`, repeatValue(2000, func(int) any { return sharedString })},
			{`add | length`, repeatValue(2000, func(int) any { return sharedArray })},
		}},
		{"strings", 4 << 20, []testCase{
			{`index("world")`, invalid}, // invalid bytes need an array of code points
			{`indices("o")`, invalid},
			{`rindex("d")`, invalid},
			{`[match("(a)(b)"; "g")] | length`, strings.Repeat("ab", 500000)},
			{`. as $f | 1700000000 | gmtime | strftime($f)`, strings.Repeat("%A", 2<<20)},
			{`. as $f | 1700000000 | gmtime | strflocaltime($f)`, strings.Repeat("%A", 2<<20)},
			{`strptime("%Y")`, date},
			{`. as $f | "2024" | strptime($f)`, date},
		}},
		{"fromjson", 4 << 20, []testCase{
			{`fromjson`, "[" + strings.Repeat("1,", 999999) + "1]"},
			{`fromjson | add | tostring`, "[" + strings.Repeat(strings.Repeat("9", 500000)+",", 29) + "1]"},
		}},
		{"escaping", 4 << 20, []testCase{
			{`tojson`, control},
			{`@json`, control},
			{`@csv`, array},
			{`@tsv`, array},
			{`@sh`, array},
			{`@csv`, []any{strings.Repeat(`"`, 3<<20)}},
			{`@sh`, []any{strings.Repeat("'", 3<<20)}},
			{`@html`, strings.Repeat("'", 3<<20)},
			{`@uri`, strings.Repeat(`"`, 3<<20)},
			{`@base64`, strings.Repeat("A", 4<<20)},
		}},
		{"big integer to decimal", 4 << 20, []testCase{
			{bigint + ` | tojson`, nil},
			{bigint + ` | tostring`, nil},
			{bigint + ` | @json`, nil},
		}},
		{"paths", 4 << 20, []testCase{
			{`setpath([range(8000)]; 1)`, nil},    // many small arrays
			{`setpath([200000, 200000]; 1)`, nil}, // each below the limit
			{`. as $p | null | setpath($p; 1)`, repeatValue(300000, func(int) any { return 0.0 })},
			{`. as $p | null | setpath($p; 1)`, repeatValue(300000, func(int) any { return "a" })},
			{`. as $p | {a: {a: 1}} | delpaths([$p])`, repeatValue(300000, func(int) any { return "a" })},
		}},
		{"deep nesting", 4 << 20, []testCase{ // would overflow the goroutine stack
			{`tojson`, deepArray},
			{`tostring`, deepArray},
			{`@json`, deepArray},
			{`tojson`, deepObject},
			{`. * .`, deepObject},
			{`[., .] | sort`, deepArray},
			{`[., .] | unique`, deepArray},
			{`[., .] | group_by(.)`, deepArray},
			{`[., .] | min`, deepArray},
			{`. < .`, deepArray},
			{`. == .`, deepArray},
			{`contains(.)`, deepArray},
			{`inside(.)`, deepArray},
			{`flatten`, deepArray},
		}},
		{"shared references", 4 << 20, []testCase{ // small, but expand exponentially
			{`reduce range(30) as $i (0; [., .]) | tojson`, nil},
			{`reduce range(30) as $i (0; [., .]) | tostring`, nil},
			{`reduce range(25) as $i ({}; {a: ., b: .}) | tojson`, nil},
			{objectDAG + ` | walk(.)`, nil},
			{objectDAG + ` | [tostream]`, nil},
			{objectDAG + ` | [..]`, nil},
			{arrayDAG + ` | flatten`, nil},
			{arrayDAG + ` | walk(.)`, nil},
			{`reduce range(25) as $_ (1; {a: ., b: .}) | (.. | numbers) |= . + 1`, nil},
			{`reduce range(25) as $_ ([0]; [., .]) | (.. | numbers) |= . + 1`, nil},
		}},
		{"collected nested results", 4 << 20, []testCase{ // charged beyond the top level
			{`("(.)" * 50) as $re | ("a" * 50) as $s | [range(10000) | ($s | match($re))] | length`, nil},
			{`("[" * 5000 + "0" + "]" * 5000) as $j | [range(1000000) | ($j | fromjson)] | length`, nil},
			{`([range(2000)] | map([., .])) as $m | [range(1000000) | ($m | transpose)] | length`, nil},
			{`[range(1000) | 0] as $p | [range(1000000) | (null | setpath($p; 1))] | length`, nil},
			{`[range(1000) | 0] as $p | [range(1000000) | (null | setpath($p; 1) | getpath($p) |= . + 1)] | length`, nil},
			{`(reduce range(1000) as $i (0; {a: .})) as $x | ([range(1000) | "a"]) as $p | [range(1000000) | ($x | delpaths([$p]))] | length`, nil},
			{`(reduce range(1500) as $i (0; {a: .})) as $x | [range(1000000) | ($x | del(.a.a.a.a.a))] | length`, nil},
			{`(reduce range(1000) as $i (0; {a: .})) as $x | [range(1000000) | ($x | (getpath([range(999) | "a"])) |= empty)] | length`, nil},
			{`reduce range(1000) as $i ({}; {a: .}) as $d | [range(1000000) | ($d * $d)] | length`, nil},
			{"[range(50000)] as $a | [limit(1; $a[] as $x0 | $a[] as $x1 | $a[] as $x2 | $a[] as $x3 | $a[] as $x4 | 1)] | length", nil},
		}},
	} {
		t.Run(group.name, func(t *testing.T) {
			setMaxAlloc(t, group.limit)
			for _, tc := range group.cases {
				checkLimit(t, tc.src, firstResult(t, tc.src, tc.in))
			}
		})
	}

	// These report errors of their own.
	setMaxAlloc(t, 4<<20)
	for _, src := range []string{
		`"x" * 2000000000`,
		`null | setpath([50000000]; 1)`,
		`"[" * 530000 + "0" + "]" * 530000 | fromjson`, // too deep for the decoder
	} {
		if v, ok := firstResult(t, src, nil).(error); !ok {
			t.Errorf("%q: expected an error, got %T", src, v)
		}
	}
}

func TestMaxAllocNotExceeded(t *testing.T) {
	setMaxAlloc(t, 4<<20)

	object := make(map[string]any, 55000)
	for i := range 55000 {
		object[fmt.Sprint(i)] = i
	}
	sibling := map[string]any{
		"deep": nestValue(500000, func(v any) any { return []any{v} }), "x": 1.0,
	}

	for _, tc := range []struct {
		src  string
		in   any
		want string
	}{
		{`"ab" * 3`, nil, "ababab"},
		{`6 * 7`, nil, "42"},
		{`. + 1`, 3, "4"},
		{`{a: 1, b: 2}`, nil, "map[a:1 b:2]"},
		{`{a: .x, b: .y, c: .z}`, map[string]any{"x": 1.0, "y": 2.0, "z": 3.0}, "map[a:1 b:2 c:3]"},
		{`[range(100)] | add`, nil, "4950"},
		{`[range(100000)] | length`, nil, "100000"},
		{`[.[]]`, map[string]any{"b": 2.0, "a": 1.0}, "[1 2]"},
		{`[[1, 2], [3, 4]] | [.[] | .[]] | add`, nil, "10"},
		{`[range(1000)] | any(. > 998)`, nil, "true"},
		{"[range(1000)] as $a | [limit(1; $a[] as $y0 | $a[] as $y1 | $a[] as $y2 | 1)] | length", nil, "1"},

		// scalars are not retained, and recursion is limited by memory only
		{`reduce range(2000000) as $x (0; . + 1)`, nil, "2000000"},
		{`def f: if . < 10000 then . + 1 | f else . end; f`, 0, "10000"},
		{`def f($n): if $n == 0 then 0 else 1 + f($n - 1) end; f(5000)`, nil, "5000"},

		{`add`, []any{1, 2, 3, 4}, "10"},
		{`add`, []any{"a", "b", "c"}, "abc"},
		{`add`, map[string]any{"a": 1.0, "b": 2.0}, "3"},
		{`add`, []any{map[string]any{"a": 1.0}, map[string]any{"b": 2.0}}, "map[a:1 b:2]"},
		{`try add catch (contains("limit") | not)`, "x", "true"}, // still a type error
		{`. + {"b": 2}`, map[string]any{"a": 1}, "map[a:1 b:2]"},
		{`. * {"a": {"y": 2}}`, map[string]any{"a": map[string]any{"x": 1}}, "map[a:map[x:1 y:2]]"},
		{`{a: {b: 1}, c: 2} * {a: {d: 3}, e: 4}`, nil, "map[a:map[b:1 d:3] c:2 e:4]"},
		{`. as $o | $o * $o | length`, object, "55000"}, // overlapping keys count once
		{`. - [2, 3]`, []any{1.0, 2.0, 3.0, 4.0}, "[1 4]"},
		{`flatten`, []any{[]any{1.0, 2.0}, []any{3.0}}, "[1 2 3]"},
		{`[[1, [2, [3]]]] | flatten | tojson`, nil, `[1,2,3]`},
		{`transpose`, []any{[]any{1.0, 2.0}, []any{3.0, 4.0}}, "[[1 3] [2 4]]"},
		{`[[1, 2, 3], [4, 5, 6]] | transpose`, nil, "[[1 4] [2 5] [3 6]]"},
		{`[[3], [1], [2]] | sort | tojson`, nil, `[[1],[2],[3]]`},
		{`{"a": {"b": 1}} | contains({"a": {"b": 1}})`, nil, "true"},
		{`([1] < [2])`, nil, "true"},
		{`walk(if type == "number" then . + 1 else . end)`, []any{1.0, 2.0}, "[2 3]"},

		{`index("world")`, "hello world", "6"},
		{`indices(2) | tojson`, []any{1.0, 2.0, 3.0, 2.0, 2.0}, `[1,3,4]`},
		{`index(2) | tojson`, []any{1.0, 2.0, 3.0}, `1`},
		{`rindex(2) | tojson`, []any{1.0, 2.0, 3.0, 2.0}, `3`},
		{`indices([1, 2]) | tojson`, []any{0.0, 1.0, 2.0, 1.0, 2.0}, `[1,3]`},
		{`indices("a") | tojson`, "banana", `[1,3,5]`},
		{`[match("a"; "g") | .offset]`, "banana", "[1 3 5]"},
		{`"2024-01-15" | [match("([0-9]+)-([0-9]+)-([0-9]+)").captures[].string]`, nil, "[2024 01 15]"},
		{`implode`, []any{float64(104), float64(105)}, "hi"},
		{`1700000000 | gmtime | strftime("%Y-%m-%dT%H:%M:%SZ")`, nil, "2023-11-14T22:13:20Z"},
		{`"2024-01-15" | strptime("%Y-%m-%d") | .[0]`, nil, "2024"},
		{`"2024-01-15T10:30:00Z" | strptime("%Y-%m-%dT%H:%M:%SZ") | .[2]`, nil, "15"},

		{`fromjson | add`, "[1,2,3,4]", "10"},
		{`"[1,2,3]" | fromjson | add`, nil, "6"},
		{`fromjson`, `[[1,[2,[3]]]]`, "[[1 [2 [3]]]]"},
		{`tojson`, []any{1.0, "x", nil}, `[1,"x",null]`},
		{`tojson`, map[string]any{"b": 2.0, "a": 1.0}, `{"a":1,"b":2}`},
		{`tojson`, []any{[]any{1.0, []any{2.0}}, map[string]any{"a": 3.0}}, `[[1,[2]],{"a":3}]`},
		{`tojson | length`, strings.Repeat("x", 1<<20), "1048578"},
		{`@csv`, []any{1.0, "a,b", true, nil}, `1,"a,b",true,`},
		{`@csv | length`, []any{strings.Repeat("x", 2<<20)}, "2097154"},
		{`@html`, "a<b>&'x", "a&lt;b&gt;&amp;&apos;x"},
		{`@html | length`, strings.Repeat("x", 3<<20), "3145728"},
		{`@uri`, "a b/c", "a%20b%2Fc"},
		{`@base64`, "hello", "aGVsbG8="},

		{`12345 | tojson`, nil, "12345"},
		{`(2 | . * . * .) | tojson`, nil, "8"},
		{`(reduce range(10) as $x (2; . * .)) | tojson | length > 0`, nil, "true"},
		{`(reduce range(23) as $x (2; . * .)) / 7 | type`, nil, "number"},
		{`(reduce range(6) as $x (2; . * .)) / 4`, nil, "4611686018427387904"},
		{`(reduce range(6) as $x (2; . * .)) < 1e20`, nil, "true"},
		{`(reduce range(6) as $x (2; . * .)) > 1e19`, nil, "true"},

		{`setpath(["a", "b"]; 5) | tojson`, nil, `{"a":{"b":5}}`},
		{`[1, 2, 3, 4] | setpath([2]; 9) | tojson`, nil, `[1,2,9,4]`},
		{`setpath([0, 0, 0]; 5)`, nil, "[[[5]]]"},
		{`{} | .a.b.c = 7 | tojson`, nil, `{"a":{"b":{"c":7}}}`},
		{`.a.b.c = 7`, map[string]any{"a": map[string]any{"b": map[string]any{"c": 1.0}}}, "map[a:map[b:map[c:7]]]"},
		{`.a.b |= . + 1`, map[string]any{"a": map[string]any{"b": 1.0}}, "map[a:map[b:2]]"},
		{`.c = 3`, map[string]any{"a": 1.0, "b": 2.0}, "map[a:1 b:2 c:3]"},
		{`.[1:3] = [9, 9]`, []any{0.0, 1.0, 2.0, 3.0, 4.0}, "[0 9 9 3 4]"},
		{`[1, 2, 3] | del(.[1]) | tojson`, nil, `[1,3]`},
		{`del(.b) | tojson`, map[string]any{"a": 1.0, "b": 2.0}, `{"a":1}`},
		{`del(.a.b)`, map[string]any{"a": map[string]any{"b": 1.0, "c": 2.0}}, "map[a:map[c:2]]"},
		{`delpaths([["a", "b"], ["c"]])`, map[string]any{"a": map[string]any{"b": 1.0}, "c": 2.0, "d": 3.0}, "map[a:map[] d:3]"},
		{`del(.[])`, repeatValue(5000, func(i int) any { return i }), "[]"}, // copies the root once
		{`del(.x) | keys`, sibling, "[deep]"},                               // skips the untouched sibling
		{`delpaths([["x"]]) | keys`, sibling, "[deep]"},
	} {
		if v := firstResult(t, tc.src, tc.in); fmt.Sprint(v) != tc.want {
			t.Errorf("%q: got %v, want %s", tc.src, v, tc.want)
		}
	}
}

type nestedIter int

func (iter *nestedIter) Next() (any, bool) {
	*iter--
	return []any{make([]any, 2000)}, *iter >= 0
}

// Results of custom functions are charged including their nested values.
func TestMaxAllocCustomFunction(t *testing.T) {
	setMaxAlloc(t, 1<<20)

	src := `[range(1000) | f] | length`
	checkLimit(t, src, firstResult(t, src, nil, WithFunction("f", 0, 0, func(any, []any) any {
		return []any{make([]any, 2000)}
	})))
	src = `[f] | length`
	checkLimit(t, src, firstResult(t, src, nil, WithIterFunction("f", 0, 0, func(any, []any) Iter {
		iter := nestedIter(1000)
		return &iter
	})))
}

// Values read by input belong to the caller, like the input of the run.
func TestMaxAllocInputNotCharged(t *testing.T) {
	setMaxAlloc(t, 1<<20)

	v := firstResult(t, `input`, nil, WithInputIter(NewIter(make([]any, 100000))))
	if xs, ok := v.([]any); !ok || len(xs) != 100000 {
		t.Errorf("unexpected input: %T", v)
	}
}

func TestMaxAllocErrorMessage(t *testing.T) {
	setMaxAlloc(t, 4<<20)

	array := repeatValue(1000000, func(i int) any { return float64(i) })
	for _, src := range []string{`error`, `halt_error`, `halt_error(1)`} {
		err, ok := firstResult(t, src, array).(error)
		if !ok {
			t.Fatalf("%q: expected an error", src)
		}
		if n := int64(len(err.Error())); n > MaxAlloc+64 {
			t.Errorf("%q: message of %d bytes exceeds the limit", src, n)
		}
	}
}

func TestMaxAllocRegexpCache(t *testing.T) {
	setMaxAlloc(t, 1<<20)

	var cache reCache
	for i := range 50000 {
		if _, err := compileRegexp(fmt.Sprintf("distinct-pattern-%d", i), "", &cache); err != nil {
			t.Fatal(err)
		}
	}
	if n := cache.bytes.Load(); n > MaxAlloc {
		t.Errorf("cache retains %d bytes", n)
	}
	// a full cache must not affect the result
	r, err := compileRegexp("^abc$", "", &cache)
	if err != nil || !r.MatchString("abc") || r.MatchString("xyz") {
		t.Errorf("unexpected regexp: %v, %v", r, err)
	}
}

// The budget belongs to a run, also when runs share the compiled code.
func TestMaxAllocConcurrentRuns(t *testing.T) {
	setMaxAlloc(t, 4<<20)

	compile := func(src string) *Code {
		query, err := Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		code, err := Compile(query)
		if err != nil {
			t.Fatal(err)
		}
		return code
	}
	large, small := compile(`[range(100000000)]`), compile(`.a + .b`)

	var wg sync.WaitGroup
	for i := range 32 {
		wg.Add(2)
		go func() {
			defer wg.Done()
			v, _ := large.Run(nil).Next()
			checkLimit(t, "large", v)
		}()
		go func() {
			defer wg.Done()
			if v, _ := small.Run(map[string]any{"a": i, "b": 1}).Next(); v != i+1 {
				t.Errorf("run %d: got %v", i, v)
			}
		}()
	}
	wg.Wait()
}
